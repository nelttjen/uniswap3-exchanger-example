package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"orchestrator/internal/clients"
	"orchestrator/internal/config"
	"orchestrator/internal/consumer"
	"orchestrator/internal/pipeline"
	orchrepo "orchestrator/internal/repo/gen/orchestrator"
	"orchestrator/pkg/kafkautil"
	"orchestrator/pkg/utils/postgres"

	"github.com/ethereum/go-ethereum/ethclient"
	"go.uber.org/zap"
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

	pingCtx, pingCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = kafkautil.Ping(pingCtx, cfg.Kafka.Brokers)
	pingCancel()
	if err != nil {
		logger.Fatal("kafka is not reachable", zap.Error(err), zap.Strings("brokers", cfg.Kafka.Brokers))
	}
	logger.Info("kafka ping passed", zap.Strings("brokers", cfg.Kafka.Brokers))

	// === downstream mTLS clients: CN=orchestrator opens signer and submitter ===
	clientSet, err := clients.NewSet(cfg.Certs.Crt, cfg.Certs.Key, cfg.Certs.Pem)
	if err != nil {
		logger.Fatal("failed to build mtls clients", zap.Error(err))
	}
	for _, checker := range cfg.Checkers {
		if !checker.Active {
			logger.Info("checker disabled by config", zap.String("checker", checker.Name))
			continue
		}
		if err := clientSet.AddChecker(checker.Name, checker.Address); err != nil {
			logger.Fatal("failed to dial checker", zap.Error(err), zap.String("checker", checker.Name))
		}
		logger.Info("checker connected", zap.String("checker", checker.Name), zap.String("address", checker.Address))
	}
	for network, byType := range cfg.Wallets {
		for walletType, wallet := range byType {
			for _, signerAddr := range wallet.Signers {
				if err := clientSet.AddSigner(signerAddr); err != nil {
					logger.Fatal("failed to dial signer", zap.Error(err), zap.String("signer", signerAddr))
				}
			}
			logger.Info("wallet configured",
				zap.String("network", network),
				zap.String("type", walletType),
				zap.String("wallet", wallet.Address),
				zap.Int("signers", len(wallet.Signers)),
				zap.Int("threshold", wallet.Threshold),
			)
		}
	}
	if err := clientSet.SetSubmitter(cfg.Submitter.Address); err != nil {
		logger.Fatal("failed to dial submitter", zap.Error(err))
	}

	// rpc clients per network to read the actual swap output from receipts
	rpcClients := make(map[string]*ethclient.Client, len(cfg.Chain.RPCURLs))
	for network, rpcURL := range cfg.Chain.RPCURLs {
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

	pipe := pipeline.New(logger, pgx, orchrepo.New(), clientSet, cfg, rpcClients)

	orderReadyConsumer := consumer.New(consumer.Params{
		Brokers:  cfg.Kafka.Brokers,
		Topic:    cfg.Kafka.OrderReadyTopic,
		GroupID:  cfg.Kafka.GroupID,
		Logger:   logger,
		Pipeline: pipe,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runErr := make(chan error, 2)
	go func() {
		logger.Info("order ready consumer started", zap.String("topic", cfg.Kafka.OrderReadyTopic))
		runErr <- orderReadyConsumer.Run(ctx)
	}()
	go func() {
		logger.Info("reconcile loop started", zap.Duration("interval", cfg.Pipeline.ReconcileInterval))
		runErr <- pipe.Reconcile(ctx)
	}()

	select {
	case err := <-runErr:
		if err != nil {
			logger.Error("orchestrator failed", zap.Error(err))
			panic(err)
		}
	case <-ctx.Done():
		stop() // restore default signal handling: a second Ctrl+C kills immediately
		logger.Info("shutdown signal received, stopping gracefully")

		done := make(chan struct{})
		go func() {
			if err := orderReadyConsumer.Close(); err != nil {
				logger.Error("failed to close consumer", zap.Error(err))
			}
			close(done)
		}()

		select {
		case <-done:
			logger.Info("orchestrator stopped gracefully")
		case <-time.After(10 * time.Second):
			panic("graceful shutdown timed out, forcing stop")
		}
	}
}
