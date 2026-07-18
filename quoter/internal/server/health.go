package server

import (
	"context"

	"quoter/internal/proto/quoter"
)

func (q *QuoterGRPC) Health(_ context.Context, _ *quoter.EmptyMessage) (*quoter.EmptyMessage, error) {
	q.logger.Info("health check ok")
	return &quoter.EmptyMessage{}, nil
}
