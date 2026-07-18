package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"quoter/internal/config"
	"quoter/internal/proto/quoter"
	"quoter/internal/server"
	"quoter/internal/services/chains/eth"
)

func main() {
	cfg := config.GetConfig()
	logger, _ := zap.NewDevelopment()

	serviceSepoliaEth, err := eth.NewService(eth.ServiceParams{
		Logger:         logger,
		Url:            cfg.Services.BlockChains.Eth.Api,
		Key:            cfg.Services.AlchemyKey,
		QuoterAddress:  cfg.Services.BlockChains.Eth.V3QuoterV2,
		FactoryAddress: cfg.Services.BlockChains.Eth.V3Factory,
		WethAddress:    cfg.Services.BlockChains.Eth.WethAddress,
	})
	if err != nil {
		logger.Error("Failed to create eth service", zap.Error(err))
		panic(err)
	}

	serviceSepoliaBase, err := eth.NewService(eth.ServiceParams{
		Logger:         logger,
		Url:            cfg.Services.BlockChains.Base.Api,
		Key:            cfg.Services.AlchemyKey,
		QuoterAddress:  cfg.Services.BlockChains.Base.V3QuoterV2,
		FactoryAddress: cfg.Services.BlockChains.Base.V3Factory,
		WethAddress:    cfg.Services.BlockChains.Base.WethAddress,
	})
	if err != nil {
		logger.Error("Failed to create base service", zap.Error(err))
		panic(err)
	}

	grpcServer := server.NewQuoterGRPC(logger, serviceSepoliaEth, serviceSepoliaBase)

	logger.Info("Eth service dialed and created successfully")

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.App.Port))
	if err != nil {
		logger.Error("failed to listen on port", zap.Int("port", cfg.App.Port), zap.Error(err))
		panic(err)
	}

	cert, _ := tls.LoadX509KeyPair(cfg.Certs.Crt, cfg.Certs.Key)
	caPool := x509.NewCertPool()
	caPEM, _ := os.ReadFile(cfg.Certs.Pem)
	caPool.AppendCertsFromPEM(caPEM)
	creds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    caPool,
	})

	logger.Debug("TLS credentials created successfully", zap.String("cert_crt_path", cfg.Certs.Crt), zap.String("cert_key_path", cfg.Certs.Key), zap.String("cert_pem_path", cfg.Certs.Pem))

	srv := grpc.NewServer(grpc.Creds(creds))

	quoter.RegisterQuoterServiceServer(srv, grpcServer)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("gRPC server listening", zap.Int("port", cfg.App.Port))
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
