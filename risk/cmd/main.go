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

	"risk/internal/config"
	"risk/internal/proto/checker"
	riskrepo "risk/internal/repo/gen/risk"
	"risk/internal/server"
	"risk/pkg/approval"
	"risk/pkg/utils/postgres"

	"github.com/ethereum/go-ethereum/ethclient"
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

	signKey, err := approval.KeyFromSeedHex(cfg.Ed25519Seed)
	if err != nil {
		logger.Fatal("failed to build ed25519 signing key", zap.Error(err))
	}
	// public key goes to the signer's config as a trusted approver key
	logger.Info("approval signing key loaded",
		zap.String("publicKey", hex.EncodeToString(signKey.Public().(ed25519.PublicKey))))

	// rpc clients per network for on-chain payment verification
	rpcClients := make(map[string]*ethclient.Client, len(cfg.RPCURLs))
	for network, rpcURL := range cfg.RPCURLs {
		client, err := ethclient.Dial(rpcURL)
		if err != nil {
			logger.Fatal("failed to dial rpc", zap.Error(err), zap.String("network", network))
		}
		chainCtx, chainCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if _, err := client.ChainID(chainCtx); err != nil {
			chainCancel()
			logger.Fatal("rpc is not reachable", zap.Error(err), zap.String("network", network))
		}
		chainCancel()
		logger.Info("rpc connected", zap.String("network", network))
		rpcClients[network] = client
	}

	riskServer := server.NewRiskGRPC(logger, pgx, riskrepo.New(), cfg, signKey, rpcClients)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.App.Port))
	if err != nil {
		logger.Fatal("failed to listen on port", zap.Int("port", cfg.App.Port), zap.Error(err))
	}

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
	creds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert, // zero trust: no client cert - no access
		ClientCAs:    caPool,
	})

	srv := grpc.NewServer(grpc.Creds(creds))
	checker.RegisterCheckServiceServer(srv, riskServer)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("risk gRPC server listening", zap.Int("port", cfg.App.Port))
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
