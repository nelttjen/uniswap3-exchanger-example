package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"submitter/internal/config"
	submitterpb "submitter/internal/proto/submitter"
	submitterrepo "submitter/internal/repo/gen/submitter"
	"submitter/internal/server"
	"submitter/internal/watcher"
	"submitter/pkg/utils/postgres"

	"crypto/ecdsa"

	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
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

	// === blockchain clients, one per network ===
	clients := make(map[string]*ethclient.Client, len(cfg.Submitter.RPCURLs))
	for network, rpcURL := range cfg.Submitter.RPCURLs {
		client, err := ethclient.Dial(rpcURL)
		if err != nil {
			logger.Fatal("failed to dial rpc", zap.Error(err), zap.String("network", network))
		}
		chainCtx, chainCancel := context.WithTimeout(context.Background(), 10*time.Second)
		chainID, err := client.ChainID(chainCtx) // ping
		chainCancel()
		if err != nil {
			logger.Fatal("rpc is not reachable", zap.Error(err), zap.String("network", network))
		}
		logger.Info("rpc connected", zap.String("network", network), zap.String("chainID", chainID.String()))
		clients[network] = client
	}

	// optional executor key: relays Safe execTransaction calls and pays their gas
	var executorKey *ecdsa.PrivateKey
	if cfg.ExecutorPrivateKey != "" {
		executorKey, err = ethcrypto.HexToECDSA(strings.TrimPrefix(strings.TrimSpace(cfg.ExecutorPrivateKey), "0x"))
		if err != nil {
			logger.Fatal("failed to parse executor private key", zap.Error(err))
		}
		logger.Info("safe executor loaded", zap.String("address", ethcrypto.PubkeyToAddress(executorKey.PublicKey).Hex()))
	} else {
		logger.Warn("no executor key configured: safe submits will be refused")
	}

	repo := submitterrepo.New()
	submitterServer := server.NewSubmitterGRPC(logger, pgx, repo, clients, cfg, executorKey)
	confirmWatcher := watcher.New(logger, pgx, repo, clients, cfg.Submitter.WatchInterval)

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

	srv := grpc.NewServer(
		grpc.Creds(creds),
		// the submitter broadcasts money-moving transactions: orchestrator only
		grpc.UnaryInterceptor(requireClientCN(cfg.Submitter.AllowedClientCN, logger)),
	)
	submitterpb.RegisterSubmitterServiceServer(srv, submitterServer)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runErr := make(chan error, 2)
	go func() {
		logger.Info("submitter gRPC server listening", zap.Int("port", cfg.App.Port))
		runErr <- srv.Serve(lis)
	}()
	go func() {
		logger.Info("confirmation watcher started", zap.Duration("interval", cfg.Submitter.WatchInterval))
		runErr <- confirmWatcher.Run(ctx)
	}()

	select {
	case err := <-runErr:
		if err != nil {
			logger.Error("submitter failed", zap.Error(err))
			panic(err)
		}
	case <-ctx.Done():
		stop() // restore default signal handling: a second Ctrl+C kills immediately
		logger.Info("shutdown signal received, stopping gracefully")

		done := make(chan struct{})
		go func() {
			srv.GracefulStop()
			close(done)
		}()

		select {
		case <-done:
			logger.Info("submitter stopped gracefully")
		case <-time.After(10 * time.Second):
			logger.Warn("graceful shutdown timed out, forcing stop")
			srv.Stop()
		}
	}
}

func requireClientCN(allowedCN string, logger *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		p, ok := peer.FromContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "no peer info")
		}
		tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
		if !ok || len(tlsInfo.State.PeerCertificates) == 0 {
			return nil, status.Error(codes.Unauthenticated, "client certificate required")
		}
		cn := tlsInfo.State.PeerCertificates[0].Subject.CommonName
		if cn != allowedCN {
			logger.Warn("rejected client by CN", zap.String("cn", cn), zap.String("method", info.FullMethod))
			return nil, status.Errorf(codes.PermissionDenied, "client %q is not allowed", cn)
		}
		return handler(ctx, req)
	}
}
