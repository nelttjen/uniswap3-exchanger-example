package pipeline

import (
	"context"
	"fmt"
	"time"

	orchrepo "orchestrator/internal/repo/gen/orchestrator"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"
)

// pipeline states the reconcile loop re-drives; kafka wake-ups are the fast
// path, this loop is the guarantee (lost events, crashes mid-pipeline,
// checker downtime - everything converges here)
var reconcileStatuses = []orchrepo.OrderStatus{
	orchrepo.OrderStatusPaymentFound,
	orchrepo.OrderStatusApprovalPending,
	orchrepo.OrderStatusApprovalsCollected,
	orchrepo.OrderStatusSwapSubmitted,
	orchrepo.OrderStatusSwapConfirmed,
	orchrepo.OrderStatusPayoutSubmitted,
}

// Reconcile periodically re-reads stuck orders from the DB and pushes them
// through the pipeline. Also expires quote_changed orders the user abandoned:
// that is the only state where we wait for the user while already holding
// their money, so after the timeout it goes to manual refund.
func (p *Pipeline) Reconcile(ctx context.Context) error {
	ticker := time.NewTicker(p.cfg.Pipeline.ReconcileInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := p.reconcileTick(ctx); err != nil {
				p.logger.Error("reconcile tick failed", zap.Error(err))
			}
		}
	}
}

func (p *Pipeline) reconcileTick(ctx context.Context) error {
	for _, status := range reconcileStatuses {
		ids, err := p.repo.ListOrdersInStatus(ctx, p.db, status)
		if err != nil {
			return fmt.Errorf("list %s orders: %w", status, err)
		}
		for _, id := range ids {
			if err := p.Process(ctx, id); err != nil {
				p.logger.Warn("reconcile: order processing failed",
					zap.Error(err), zap.String("orderID", id.String()), zap.String("status", string(status)))
			}
		}
	}

	olderThan := pgtype.Interval{Microseconds: p.cfg.Pipeline.QuoteChangedTimeout.Microseconds(), Valid: true}
	expired, err := p.repo.RefundStuckQuoteChanged(ctx, p.db, olderThan)
	if err != nil {
		return fmt.Errorf("refund stuck quote_changed: %w", err)
	}
	if expired > 0 {
		p.logger.Info("stale quote_changed orders sent to refunding", zap.Int64("count", expired))
	}
	return nil
}
