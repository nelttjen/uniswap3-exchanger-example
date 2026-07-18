package watcher

import (
	"context"
	"errors"
	"time"

	submitterrepo "submitter/internal/repo/gen/submitter"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type Watcher struct {
	logger   *zap.Logger
	db       *pgxpool.Pool
	repo     submitterrepo.Querier
	clients  map[string]*ethclient.Client
	interval time.Duration
}

func New(logger *zap.Logger, db *pgxpool.Pool, repo submitterrepo.Querier, clients map[string]*ethclient.Client, interval time.Duration) *Watcher {
	return &Watcher{
		logger:   logger,
		db:       db,
		repo:     repo,
		clients:  clients,
		interval: interval,
	}
}

func (w *Watcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := w.tick(ctx); err != nil {
				if errors.Is(err, context.Canceled) {
					return nil
				}
				w.logger.Error("watcher tick failed", zap.Error(err))
			}
		}
	}
}

func (w *Watcher) tick(ctx context.Context) error {
	subs, err := w.repo.ListUnfinishedSubmissions(ctx, w.db)
	if err != nil {
		return err
	}

	for _, sub := range subs {
		client, ok := w.clients[string(sub.Network)]
		if !ok {
			w.logger.Warn("no rpc client for network", zap.String("network", string(sub.Network)))
			continue
		}
		w.reconcile(ctx, client, sub)
	}
	return nil
}

func (w *Watcher) reconcile(ctx context.Context, client *ethclient.Client, sub submitterrepo.Submission) {
	hash := common.HexToHash(sub.TxHash)

	receipt, err := client.TransactionReceipt(ctx, hash)
	if err == nil {
		status := submitterrepo.SubmissionStatusConfirmed
		if receipt.Status == 0 {
			// reverted on-chain: gas is burned, nothing moved, manual for admin to decide what next
			status = submitterrepo.SubmissionStatusFailed
		}
		w.setStatus(ctx, sub, status)
		return
	}
	if !errors.Is(err, ethereum.NotFound) {
		w.logger.Warn("receipt lookup failed", zap.Error(err), zap.String("txHash", sub.TxHash))
		return
	}

	_, pending, err := client.TransactionByHash(ctx, hash)
	if err == nil {
		if !pending {
			return // mined, receipt will show up next tick
		}
		if sub.Status == submitterrepo.SubmissionStatusSubmitting {
			// crash happened after broadcast but before the status update
			w.setStatus(ctx, sub, submitterrepo.SubmissionStatusSubmitted)
		}
		return
	}

	accountNonce, nErr := client.NonceAt(ctx, common.HexToAddress(sub.FromAddress), nil)
	if nErr == nil && accountNonce > uint64(sub.Nonce) {
		w.logger.Warn("submission lost: nonce consumed, tx unknown",
			zap.String("txHash", sub.TxHash), zap.Int64("nonce", sub.Nonce))
		w.setStatus(ctx, sub, submitterrepo.SubmissionStatusFailed)
	}
}

func (w *Watcher) setStatus(ctx context.Context, sub submitterrepo.Submission, status submitterrepo.SubmissionStatus) {
	if err := w.repo.SetSubmissionStatus(ctx, w.db, submitterrepo.SetSubmissionStatusParams{
		ID:     sub.ID,
		Status: status,
	}); err != nil {
		w.logger.Error("failed to set submission status", zap.Error(err), zap.String("txHash", sub.TxHash))
		return
	}
	w.logger.Info("submission reconciled",
		zap.String("txHash", sub.TxHash),
		zap.String("kind", string(sub.Kind)),
		zap.String("orderID", sub.OrderID.String()),
		zap.String("status", string(status)),
	)
}
