package consumer

import (
	"context"
	"encoding/json"
	"errors"

	"orchestrator/pkg/kafkautil"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

// OrderReady mirrors the wake-up event published by api and payments. It is
// intentionally a bare wake-up call: the pipeline reads the order from the DB
// (source of truth) and acts on its current status, so duplicates, stale and
// racing events all converge to a skip.
type OrderReady struct {
	OrderID string `json:"order_id"`
	Network string `json:"network"`
	Trigger string `json:"trigger"`
}

type Processor interface {
	Process(ctx context.Context, orderID uuid.UUID) error
}

type Consumer struct {
	reader   *kafka.Reader
	logger   *zap.Logger
	pipeline Processor
}

type Params struct {
	Brokers  []string
	Topic    string
	GroupID  string
	Logger   *zap.Logger
	Pipeline Processor
}

func New(params Params) *Consumer {
	return &Consumer{
		logger:   params.Logger,
		pipeline: params.Pipeline,
		reader:   kafkautil.NewReader(params.Brokers, params.Topic, params.GroupID),
	}
}

// Run blocks until ctx is canceled. At-least-once: the message is committed
// after processing; every pipeline transition is an idempotent CAS, so
// re-delivery is harmless. A transient processing error does NOT block the
// partition - the reconcile loop is the retry mechanism, not kafka.
func (c *Consumer) Run(ctx context.Context) error {
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, kafka.ErrGroupClosed) {
				return nil
			}
			return err
		}

		c.handle(ctx, msg)

		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			c.logger.Error("failed to commit message", zap.Error(err))
		}
	}
}

func (c *Consumer) handle(ctx context.Context, msg kafka.Message) {
	var event OrderReady
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		c.logger.Error("failed to unmarshal order ready event", zap.Error(err), zap.ByteString("value", msg.Value))
		return
	}

	orderID, err := uuid.Parse(event.OrderID)
	if err != nil {
		c.logger.Error("invalid order id in event", zap.Error(err), zap.String("orderID", event.OrderID))
		return
	}

	c.logger.Info("order wake-up",
		zap.String("orderID", event.OrderID),
		zap.String("trigger", event.Trigger),
	)
	if err := c.pipeline.Process(ctx, orderID); err != nil {
		// left in its current state, the reconcile loop retries
		c.logger.Error("pipeline processing failed", zap.Error(err), zap.String("orderID", event.OrderID))
	}
}

func (c *Consumer) Close() error {
	return c.reader.Close()
}
