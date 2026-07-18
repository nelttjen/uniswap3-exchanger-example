package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"payments/internal/config"
	"payments/internal/consumer"
	"payments/internal/events"
	paymentsrepo "payments/internal/repo/gen/payments"
	"payments/internal/scanner"
	"payments/internal/services/payment"
	"payments/pkg/kafkautil"
	"payments/pkg/utils/postgres"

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

	// === blockchain clients, one per network ===
	chains := make([]scanner.Chain, 0, len(cfg.Scanner.RPCURLs))
	for network, rpcURL := range cfg.Scanner.RPCURLs {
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
		chains = append(chains, scanner.Chain{Network: network, Client: client})
	}

	repo := paymentsrepo.New()

	producer := events.NewProducer(cfg.Kafka.Brokers, cfg.Kafka.TransactionsTopic, cfg.Kafka.OrderReadyTopic, logger)
	defer func() {
		if err := producer.Close(); err != nil {
			logger.Warn("failed to close events producer", zap.Error(err))
		}
	}()

	paymentService := payment.NewService(payment.ServiceParams{
		DB:               pgx,
		Logger:           logger,
		PaymentsRepo:     repo,
		Events:           producer,
		ReceiveAddresses: cfg.Payment.ReceiveAddresses,
	})

	chainScanner := scanner.New(scanner.Params{
		Logger:        logger,
		DB:            pgx,
		Repo:          repo,
		Chains:        chains,
		Producer:      producer,
		Interval:      cfg.Scanner.Interval,
		Confirmations: cfg.Scanner.Confirmations,
	})

	ordersConsumer := consumer.NewOrdersCreated(consumer.Params{
		Brokers:  cfg.Kafka.Brokers,
		Topic:    cfg.Kafka.OrdersTopic,
		GroupID:  cfg.Kafka.GroupID,
		Logger:   logger,
		Payments: paymentService,
	})

	txConsumer := consumer.NewChainTransactions(consumer.Params{
		Brokers:  cfg.Kafka.Brokers,
		Topic:    cfg.Kafka.TransactionsTopic,
		GroupID:  cfg.Kafka.GroupID,
		Logger:   logger,
		Payments: paymentService,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runErr := make(chan error, 3)
	go func() {
		logger.Info("orders consumer started", zap.String("topic", cfg.Kafka.OrdersTopic))
		runErr <- ordersConsumer.Run(ctx)
	}()
	go func() {
		logger.Info("transactions consumer started", zap.String("topic", cfg.Kafka.TransactionsTopic))
		runErr <- txConsumer.Run(ctx)
	}()
	go func() {
		logger.Info("chain scanner started",
			zap.Duration("interval", cfg.Scanner.Interval),
			zap.Uint64("confirmations", cfg.Scanner.Confirmations),
		)
		runErr <- chainScanner.Run(ctx)
	}()

	select {
	case err := <-runErr:
		if err != nil {
			logger.Error("payments worker failed", zap.Error(err))
			panic(err)
		}
	case <-ctx.Done():
		stop() // restore default signal handling: a second Ctrl+C kills immediately
		logger.Info("shutdown signal received, stopping gracefully")

		done := make(chan struct{})
		go func() {
			if err := ordersConsumer.Close(); err != nil {
				logger.Error("failed to close orders consumer", zap.Error(err))
			}
			if err := txConsumer.Close(); err != nil {
				logger.Error("failed to close transactions consumer", zap.Error(err))
			}
			close(done)
		}()

		select {
		case <-done:
			logger.Info("payments stopped gracefully")
		case <-time.After(10 * time.Second):
			panic("graceful shutdown timed out, forcing stop")
		}
	}
}
