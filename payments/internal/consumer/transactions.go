package consumer

import (
	"context"
	"encoding/json"
	"time"

	"payments/internal/events"
	"payments/internal/services/payment"
	"payments/pkg/kafkautil"

	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

func NewChainTransactions(params Params) *Runner {
	handle := func(ctx context.Context, msg kafka.Message) {
		var event events.ChainTransaction
		if err := json.Unmarshal(msg.Value, &event); err != nil {
			params.Logger.Error("failed to unmarshal chain transaction event", zap.Error(err), zap.ByteString("value", msg.Value))
			return
		}

		if event.Direction != events.DirectionIn {
			return
		}

		transfer := payment.IncomingTransfer{
			Network:   event.Network,
			TxHash:    event.TxHash,
			Token:     event.Token,
			From:      event.From,
			To:        event.To,
			AmountRaw: event.Amount,
		}

		var err error
		for attempt := 1; attempt <= 3; attempt++ {
			if err = params.Payments.ProcessIncomingTransfer(ctx, transfer); err == nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		params.Logger.Error("giving up on chain transaction event", zap.Error(err), zap.String("txHash", event.TxHash))
	}

	return newRunner(
		"chain-transactions",
		kafkautil.NewReader(params.Brokers, params.Topic, params.GroupID),
		params.Logger,
		handle,
	)
}
