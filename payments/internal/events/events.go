package events

import (
	"context"
	"encoding/json"

	"payments/pkg/kafkautil"

	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

const (
	DirectionIn  = "in"
	DirectionOut = "out"
)

type ChainTransaction struct {
	Network   string `json:"network"`
	TxHash    string `json:"tx_hash"`
	LogIndex  uint32 `json:"log_index"` // distinguishes several transfers inside one tx, 0 for native
	Direction string `json:"direction"` // "in" | "out" relative to the watched payment address
	Token     string `json:"token"`     // ERC-20 contract, zero address for native coin
	From      string `json:"from"`
	To        string `json:"to"`
	Amount    string `json:"amount"` // raw units (wei-like), decimal string
	Block     uint64 `json:"block"`
}

const (
	TriggerPaymentFound = "payment_found"
)

type OrderReady struct {
	OrderID string `json:"order_id"`
	Network string `json:"network"`
	Trigger string `json:"trigger"`
}

type Producer struct {
	transactions *kafka.Writer
	orderReady   *kafka.Writer
	logger       *zap.Logger
}

func NewProducer(brokers []string, transactionsTopic, orderReadyTopic string, logger *zap.Logger) *Producer {
	return &Producer{
		logger:       logger,
		transactions: kafkautil.NewWriter(brokers, transactionsTopic),
		orderReady:   kafkautil.NewWriter(brokers, orderReadyTopic),
	}
}

func (p *Producer) PublishChainTransaction(ctx context.Context, watchedAddress string, tx ChainTransaction) error {
	payload, err := json.Marshal(tx)
	if err != nil {
		return err
	}

	return p.transactions.WriteMessages(ctx, kafka.Message{
		Key:   []byte(watchedAddress),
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
	txErr := p.transactions.Close()
	if err := p.orderReady.Close(); err != nil {
		return err
	}
	return txErr
}
