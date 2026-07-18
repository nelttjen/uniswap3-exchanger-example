package events

import (
	"context"
	"encoding/json"

	"api/pkg/kafkautil"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

type OrderCreated struct {
	OrderID    string `json:"order_id"`
	Network    string `json:"network"`
	WalletType string `json:"wallet_type"` // eoa | safe
}

const (
	TriggerQuoteConfirmed = "quote_confirmed"
)

type OrderReady struct {
	OrderID string `json:"order_id"`
	Network string `json:"network"`
	Trigger string `json:"trigger"`
}

type Producer struct {
	orders     *kafka.Writer
	orderReady *kafka.Writer
	logger     *zap.Logger
}

func NewProducer(brokers []string, ordersTopic, orderReadyTopic string, logger *zap.Logger) *Producer {
	return &Producer{
		logger:     logger,
		orders:     kafkautil.NewWriter(brokers, ordersTopic),
		orderReady: kafkautil.NewWriter(brokers, orderReadyTopic),
	}
}

func (p *Producer) PublishOrderCreated(ctx context.Context, orderID uuid.UUID, network, walletType string) error {
	payload, err := json.Marshal(OrderCreated{OrderID: orderID.String(), Network: network, WalletType: walletType})
	if err != nil {
		return err
	}

	return p.orders.WriteMessages(ctx, kafka.Message{
		Key:   []byte(orderID.String()),
		Value: payload,
	})
}

func (p *Producer) PublishOrderReady(ctx context.Context, event OrderReady) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}

	return p.orderReady.WriteMessages(ctx, kafka.Message{
		Key:   []byte(event.OrderID),
		Value: payload,
	})
}

func (p *Producer) Close() error {
	ordersErr := p.orders.Close()
	if err := p.orderReady.Close(); err != nil {
		return err
	}
	return ordersErr
}
