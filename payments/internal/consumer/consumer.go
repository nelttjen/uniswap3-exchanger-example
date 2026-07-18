package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"payments/internal/services/payment"
	"payments/pkg/kafkautil"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

type OrderCreated struct {
	OrderID    string `json:"order_id"`
	Network    string `json:"network"`
	WalletType string `json:"wallet_type"`
}

type Params struct {
	Brokers  []string
	Topic    string
	GroupID  string
	Logger   *zap.Logger
	Payments payment.Service
}

func NewOrdersCreated(params Params) *Runner {
	handle := func(ctx context.Context, msg kafka.Message) {
		var event OrderCreated
		if err := json.Unmarshal(msg.Value, &event); err != nil {
			// poison message: log and skip, retrying can't fix a broken payload
			params.Logger.Error("failed to unmarshal order created event", zap.Error(err), zap.ByteString("value", msg.Value))
			return
		}

		orderID, err := uuid.Parse(event.OrderID)
		if err != nil {
			params.Logger.Error("invalid order id in event", zap.Error(err), zap.String("orderID", event.OrderID))
			return
		}

		for attempt := 1; attempt <= 3; attempt++ {
			err = params.Payments.AssignAddress(ctx, orderID, event.Network, event.WalletType)
			if err == nil {
				return
			}
			if errors.Is(err, payment.ErrUnknownNetwork) {
				params.Logger.Error("cannot assign payment address", zap.Error(err), zap.String("orderID", orderID.String()))
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		params.Logger.Error("giving up on order created event", zap.Error(err), zap.String("orderID", orderID.String()))
	}

	return newRunner(
		"orders-created",
		kafkautil.NewReader(params.Brokers, params.Topic, params.GroupID),
		params.Logger,
		handle,
	)
}
