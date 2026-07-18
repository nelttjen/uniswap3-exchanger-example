package main

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"policy/internal/config"
	"policy/internal/proto/checker"
	quoterrpc "policy/internal/proto/quoter"
	policyrepo "policy/internal/repo/gen/policy"
	"policy/internal/server"
	"policy/pkg/approval"
	"policy/pkg/utils/postgres"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func main() {
	cfg := config.GetConfig()
	logger, _ := zap.NewDevelopment()

	pgx, err := postgres.NewPoolBackground(cfg.Postgres.DSN(false))
	if err != nil {
		logger.Fatal("failed to create postgres pool", zap.Error(err))
	}
	defer pgx.Close()

	logger.Info("postgres pool created")

	cert, err := tls.LoadX509KeyPair(cfg.Certs.Crt, cfg.Certs.Key)
	if err != nil {
		logger.Fatal("failed to load tls keypair", zap.Error(err))
	}
	caPool := x509.NewCertPool()
	caPEM, err := os.ReadFile(cfg.Certs.Pem)
	if err != nil {
		logger.Fatal("failed to read ca cert", zap.Error(err))
	}
	caPool.AppendCertsFromPEM(caPEM)

	// === quoter client (mTLS) ===
	clientCreds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      caPool,
	})
	quoterConn, err := grpc.NewClient(cfg.Quoter.Address, grpc.WithTransportCredentials(clientCreds))
	if err != nil {
		logger.Fatal("failed to create quoter grpc client", zap.Error(err))
	}
	quoterClient := quoterrpc.NewQuoterServiceClient(quoterConn)

	healthCtx, healthCancel := context.WithTimeout(context.Background(), 10*time.Second)
	_, err = quoterClient.Health(healthCtx, &quoterrpc.EmptyMessage{}, grpc.WaitForReady(true))
	healthCancel()
	if err != nil {
		// warn only: policy can still verdict on blacklist/network/limits via fallback
		logger.Warn("quoter health check failed", zap.Error(err), zap.String("address", cfg.Quoter.Address))
	} else {
		logger.Info("quoter health check passed")
	}

	signKey, err := approval.KeyFromSeedHex(cfg.Ed25519Seed)
	if err != nil {
		logger.Fatal("failed to build ed25519 signing key", zap.Error(err))
	}
	// public key goes to the signer's config as a trusted approver key
	logger.Info("approval signing key loaded",
		zap.String("publicKey", hex.EncodeToString(signKey.Public().(ed25519.PublicKey))))

	policyServer := server.NewPolicyGRPC(logger, pgx, policyrepo.New(), quoterClient, cfg, signKey)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.App.Port))
	if err != nil {
		logger.Fatal("failed to listen on port", zap.Int("port", cfg.App.Port), zap.Error(err))
	}

	serverCreds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert, // zero trust: no client cert - no access
		ClientCAs:    caPool,
	})

	srv := grpc.NewServer(grpc.Creds(serverCreds))
	checker.RegisterCheckServiceServer(srv, policyServer)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("policy gRPC server listening", zap.Int("port", cfg.App.Port))
		serveErr <- srv.Serve(lis)
	}()

	select {
	case err := <-serveErr:
		if err != nil {
			logger.Error("gRPC server failed", zap.Error(err))
			panic(err)
		}
	case <-ctx.Done():
		stop() // restore default signal handling: a second Ctrl+C kills immediately
		logger.Info("shutdown signal received, stopping gRPC server gracefully")

		done := make(chan struct{})
		go func() {
			srv.GracefulStop()
			close(done)
		}()

		select {
		case <-done:
			logger.Info("gRPC server stopped gracefully")
		case <-time.After(10 * time.Second):
			logger.Warn("graceful shutdown timed out, forcing stop")
			srv.Stop()
		}
	}
}
