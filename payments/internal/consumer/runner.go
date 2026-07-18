package consumer

import (
	"context"
	"errors"

	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

type Handler func(ctx context.Context, msg kafka.Message)

type Runner struct {
	name   string
	reader *kafka.Reader
	logger *zap.Logger
	handle Handler
}

func newRunner(name string, reader *kafka.Reader, logger *zap.Logger, handle Handler) *Runner {
	return &Runner{
		name:   name,
		reader: reader,
		logger: logger,
		handle: handle,
	}
}

func (r *Runner) Run(ctx context.Context) error {
	for {
		msg, err := r.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, kafka.ErrGroupClosed) {
				return nil
			}
			return err
		}

		r.handle(ctx, msg)

		if err := r.reader.CommitMessages(ctx, msg); err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			r.logger.Error("failed to commit message", zap.String("consumer", r.name), zap.Error(err))
		}
	}
}

func (r *Runner) Close() error {
	return r.reader.Close()
}
