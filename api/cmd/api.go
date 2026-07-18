package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"api/internal/config"
	"api/internal/dto"
	"api/internal/events"
	"api/internal/models"
	quoterprc "api/internal/proto/quoter"
	exchangerepo "api/internal/repo/gen/exchange"
	ordersrepo "api/internal/repo/gen/orders"
	usersrepo "api/internal/repo/gen/users"
	"api/internal/services"
	authservice "api/internal/services/auth"
	exchangesvc "api/internal/services/exchange"
	orderservice "api/internal/services/order"
	quoterservice "api/internal/services/quoter"
	authmw "api/internal/transport/middleware/auth"
	"api/pkg/kafkautil"
	"api/pkg/utils/postgres"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	router "api/internal/transport/http"
)

func main() {
	// essentials
	cfg := config.GetConfig()
	logger, _ := zap.NewDevelopment()

	pgx, err := postgres.NewPoolBackground(cfg.Postgres.DSN(false))
	if err != nil {
		logger.Fatal("failed to create postgres pool", zap.Error(err))
		panic(err)
	}
	defer pgx.Close()

	logger.Info("postgres pool created")

	v := validator.New()
	if err := v.RegisterValidation(dto.AuthUsernameRegexKey, func(fl validator.FieldLevel) bool {
		return dto.AuthUsernameRegex.MatchString(fl.Field().String())
	}); err != nil {
		logger.Fatal("failed to register validation for auth username regex", zap.Error(err))
		panic(err)
	}
	if err := v.RegisterValidation(dto.AuthPasswordRegexKey, func(fl validator.FieldLevel) bool {
		return dto.AuthPasswordRegex.MatchString(fl.Field().String())
	}); err != nil {
		logger.Fatal("failed to register validation for auth password regex", zap.Error(err))
		panic(err)
	}

	// === qrpc ===
	cert, _ := tls.LoadX509KeyPair(cfg.Certs.Crt, cfg.Certs.Key)
	caPool := x509.NewCertPool()
	caPEM, _ := os.ReadFile(cfg.Certs.Pem)
	caPool.AppendCertsFromPEM(caPEM)
	creds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert}, // api.crt/api.key
		RootCAs:      caPool,
	})

	grpcConn, err := grpc.NewClient(cfg.Services.Addresses.QuoterAddress, grpc.WithTransportCredentials(creds))
	if err != nil {
		logger.Warn("failed to create gRPC client with quoter", zap.Error(err))
	}
	quoterGrpcClient := quoterprc.NewQuoterServiceClient(grpcConn)
	healthCtx, healthCancel := context.WithTimeout(context.Background(), 10*time.Second)
	_, err = quoterGrpcClient.Health(healthCtx, &quoterprc.EmptyMessage{}, grpc.WaitForReady(true))
	healthCancel()
	if err != nil {
		logger.Warn("failed to get health from quoter", zap.Error(err))
	} else {
		logger.Info("quoter health check passed")
	}

	// === kafka ===
	kafkaCtx, kafkaCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := kafkautil.Ping(kafkaCtx, cfg.Kafka.Brokers); err != nil {
		// warn only: api can still serve quotes, but new orders won't get payment addresses
		logger.Warn("kafka is not reachable", zap.Error(err), zap.Strings("brokers", cfg.Kafka.Brokers))
	} else {
		logger.Info("kafka ping passed")
	}
	kafkaCancel()

	eventsProducer := events.NewProducer(cfg.Kafka.Brokers, cfg.Kafka.OrdersTopic, cfg.Kafka.OrderReadyTopic, logger)
	defer func() {
		if err := eventsProducer.Close(); err != nil {
			logger.Warn("failed to close kafka producer", zap.Error(err))
		}
	}()

	// === repo ===
	exchangeRepo := exchangerepo.New()
	userRepo := usersrepo.New()
	orderRepo := ordersrepo.New()

	// === services ===

	quoteCalcService := quoterservice.NewService(logger, quoterGrpcClient)
	exchangeService := exchangesvc.NewService(pgx, logger, exchangeRepo, quoteCalcService, quoteCalcService, models.DefaultUSDCAddresses)

	orderService := orderservice.NewService(orderservice.ServiceParams{
		BaseParams: services.BaseParams{
			Logger: logger,
			DB:     pgx,
		},
		Quoter:          exchangeService,
		OrderRepo:       orderRepo,
		Events:          eventsProducer,
		PaymentDeadline: cfg.Exchange.PaymentDeadline,
	})

	jwtService := authservice.NewJWTService(cfg, logger)
	passwordService := authservice.NewPasswordService(logger)

	authService := authservice.NewAuthService(authservice.ServiceParams{
		BaseParams: services.BaseParams{
			Logger: logger,
			DB:     pgx,
		},
		UserRepo:    userRepo,
		Jwt:         jwtService,
		PasswordSvc: passwordService,
	})

	authMW := authmw.NewMiddleware(authService, logger)

	// http server
	httpServer := fiber.New(fiber.Config{
		AppName: cfg.App.Name,
	})

	r := router.NewUniversalRouter(router.UniversalRouterParams{
		App:          httpServer,
		Logger:       logger,
		Validator:    v,
		AuthMW:       authMW,
		ExcService:   exchangeService,
		OrderService: orderService,
		AuthService:  authService,
	})
	r.RegisterRoutes()

	// run

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", zap.Int("port", cfg.App.Port))
		serveErr <- httpServer.Listen(fmt.Sprintf(":%d", cfg.App.Port))
	}()

	select {
	case err := <-serveErr:
		if err != nil {
			logger.Error("HTTP server failed", zap.Error(err))
			panic(err)
		}
	case <-ctx.Done():
		stop() // restore default signal handling: a second Ctrl+C kills immediately
		logger.Info("shutdown signal received, stopping HTTP server gracefully")

		done := make(chan struct{})
		go func() {
			err := httpServer.Shutdown()
			if err != nil {
				logger.Error("failed to shutdown HTTP server", zap.Error(err))
			}
			close(done)
		}()

		select {
		case <-done:
			logger.Info("gRPC server stopped gracefully")
		case <-time.After(10 * time.Second):
			panic("graceful shutdown timed out, forcing stop")
		}
	}
}
