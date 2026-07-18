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

	"signer/internal/config"
	signerpb "signer/internal/proto/signer"
	"signer/internal/server"

	ethcrypto "github.com/ethereum/go-ethereum/crypto"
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

	key, err := ethcrypto.HexToECDSA(strings.TrimPrefix(strings.TrimSpace(cfg.ETHPrivateKey), "0x"))
	if err != nil {
		logger.Fatal("failed to parse eth private key", zap.Error(err))
	}
	logger.Info("signer wallet loaded",
		zap.String("signerID", cfg.Signer.ID),
		zap.String("network", cfg.Signer.Network),
		zap.String("wallet", ethcrypto.PubkeyToAddress(key.PublicKey).Hex()),
	)

	signerServer, err := server.NewSignerGRPC(logger, cfg, key)
	if err != nil {
		logger.Fatal("failed to create signer server", zap.Error(err))
	}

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
		// the signer talks to the orchestrator only: even a valid CA-signed
		// cert of another service must not open this door
		grpc.UnaryInterceptor(requireClientCN(cfg.Signer.AllowedClientCN, logger)),
	)
	signerpb.RegisterSignerServiceServer(srv, signerServer)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("signer gRPC server listening", zap.Int("port", cfg.App.Port))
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

// requireClientCN rejects calls whose mTLS client certificate CN differs from
// the allowed one (normally "orchestrator")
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
