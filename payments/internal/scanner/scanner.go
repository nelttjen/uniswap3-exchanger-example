package scanner

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"payments/internal/events"
	paymentsrepo "payments/internal/repo/gen/payments"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// keccak256("Transfer(address,address,uint256)")
var transferTopic = crypto.Keccak256Hash([]byte("Transfer(address,address,uint256)"))

const zeroAddress = "0x0000000000000000000000000000000000000000"

const maxBlocksPerTick = 10 // alchemy free plan

type publisher interface {
	PublishChainTransaction(ctx context.Context, watchedAddress string, tx events.ChainTransaction) error
}

type Chain struct {
	Network string
	Client  *ethclient.Client
}

type Scanner struct {
	logger *zap.Logger
	db     *pgxpool.Pool
	repo   paymentsrepo.Querier

	chains        []Chain
	producer      publisher
	interval      time.Duration
	confirmations uint64
}

type Params struct {
	Logger        *zap.Logger
	DB            *pgxpool.Pool
	Repo          paymentsrepo.Querier
	Chains        []Chain
	Producer      publisher
	Interval      time.Duration
	Confirmations uint64
}

func New(params Params) *Scanner {
	return &Scanner{
		logger:        params.Logger,
		db:            params.DB,
		repo:          params.Repo,
		chains:        params.Chains,
		producer:      params.Producer,
		interval:      params.Interval,
		confirmations: params.Confirmations,
	}
}

func (s *Scanner) Run(ctx context.Context) error {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			// close the payment window on overdue orders before scanning:
			// an expired order's address drops out of the watch set
			if expired, err := s.repo.ExpireOverdueOrders(ctx, s.db); err != nil {
				s.logger.Error("failed to expire overdue orders", zap.Error(err))
			} else if expired > 0 {
				s.logger.Info("orders expired past their payment deadline", zap.Int64("count", expired))
			}

			for _, chain := range s.chains {
				if err := s.scanChain(ctx, chain); err != nil {
					if errors.Is(err, context.Canceled) {
						return nil
					}
					s.logger.Error("chain scan failed", zap.Error(err), zap.String("network", chain.Network))
				}
			}
		}
	}
}

func (s *Scanner) scanChain(ctx context.Context, chain Chain) error {
	latest, err := chain.Client.BlockNumber(ctx)
	if err != nil {
		return fmt.Errorf("get latest block: %w", err)
	}
	if latest < s.confirmations {
		return nil
	}
	target := latest - s.confirmations // reorg safety

	network := paymentsrepo.Networks(chain.Network)
	cursor, err := s.repo.GetScannerCursor(ctx, s.db, network)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("get cursor: %w", err)
		}
		// first run: start from now, history before the service existed is not our business
		if err := s.repo.SetScannerCursor(ctx, s.db, paymentsrepo.SetScannerCursorParams{
			Network:          network,
			LastScannedBlock: int64(target),
		}); err != nil {
			return fmt.Errorf("init cursor: %w", err)
		}
		s.logger.Info("scanner cursor initialized", zap.String("network", chain.Network), zap.Uint64("block", target))
		return nil
	}

	if uint64(cursor) >= target {
		return nil // nothing new yet
	}

	from := uint64(cursor) + 1
	to := min(target, from+maxBlocksPerTick-1)

	addresses, err := s.repo.ListScanAddresses(ctx, s.db, network)
	if err != nil {
		return fmt.Errorf("list scan addresses: %w", err)
	}

	if len(addresses) > 0 {
		if err := s.scanRange(ctx, chain, addresses, from, to); err != nil {
			return err
		}
	}

	if err := s.repo.SetScannerCursor(ctx, s.db, paymentsrepo.SetScannerCursorParams{
		Network:          network,
		LastScannedBlock: int64(to),
	}); err != nil {
		return fmt.Errorf("advance cursor: %w", err)
	}
	return nil
}

func (s *Scanner) scanRange(ctx context.Context, chain Chain, addresses []string, from, to uint64) error {
	watched := make(map[common.Address]bool, len(addresses))
	topicAddrs := make([]common.Hash, 0, len(addresses))
	for _, a := range addresses {
		addr := common.HexToAddress(a)
		watched[addr] = true
		topicAddrs = append(topicAddrs, common.BytesToHash(addr.Bytes()))
	}

	if err := s.scanERC20(ctx, chain, watched, topicAddrs, from, to); err != nil {
		return err
	}
	return s.scanNative(ctx, chain, watched, from, to)
}

func (s *Scanner) scanERC20(ctx context.Context, chain Chain, watched map[common.Address]bool, topicAddrs []common.Hash, from, to uint64) error {
	queries := []struct {
		topics    [][]common.Hash
		direction string
	}{
		{[][]common.Hash{{transferTopic}, nil, topicAddrs}, events.DirectionIn},  // topic2 = to
		{[][]common.Hash{{transferTopic}, topicAddrs, nil}, events.DirectionOut}, // topic1 = from
	}

	for _, q := range queries {
		logs, err := chain.Client.FilterLogs(ctx, ethereum.FilterQuery{
			FromBlock: new(big.Int).SetUint64(from),
			ToBlock:   new(big.Int).SetUint64(to),
			Topics:    q.topics,
		})
		if err != nil {
			return fmt.Errorf("filter %s logs: %w", q.direction, err)
		}

		for _, l := range logs {
			if len(l.Topics) < 3 || l.Removed {
				continue
			}
			transferFrom := common.BytesToAddress(l.Topics[1].Bytes())
			transferTo := common.BytesToAddress(l.Topics[2].Bytes())

			watchedAddr := transferTo
			if q.direction == events.DirectionOut {
				watchedAddr = transferFrom
			}

			event := events.ChainTransaction{
				Network:   chain.Network,
				TxHash:    l.TxHash.Hex(),
				LogIndex:  uint32(l.Index),
				Direction: q.direction,
				Token:     strings.ToLower(l.Address.Hex()),
				From:      strings.ToLower(transferFrom.Hex()),
				To:        strings.ToLower(transferTo.Hex()),
				Amount:    new(big.Int).SetBytes(l.Data).String(),
				Block:     l.BlockNumber,
			}
			if err := s.publish(ctx, watchedAddr, event); err != nil {
				return err
			}
		}
	}
	return nil
}

// scanNative walks blocks tx by tx: native coin transfers emit no logs.
// NOTE: only plain EOA transfers are visible this way - native transfers made
// by contracts (e.g. a Safe multisig payout) are internal calls and need trace
// APIs like alchemy_getAssetTransfers instead.
func (s *Scanner) scanNative(ctx context.Context, chain Chain, watched map[common.Address]bool, from, to uint64) error {
	chainID, err := chain.Client.ChainID(ctx)
	if err != nil {
		return fmt.Errorf("chain id: %w", err)
	}
	signer := types.LatestSignerForChainID(chainID)

	for n := from; n <= to; n++ {
		block, err := chain.Client.BlockByNumber(ctx, new(big.Int).SetUint64(n))
		if err != nil {
			return fmt.Errorf("block %d: %w", n, err)
		}

		for _, tx := range block.Transactions() {
			if tx.Value().Sign() <= 0 || tx.To() == nil {
				continue
			}

			sender, err := types.Sender(signer, tx)
			if err != nil {
				continue
			}

			var direction string
			var watchedAddr common.Address
			switch {
			case watched[*tx.To()]:
				direction, watchedAddr = events.DirectionIn, *tx.To()
			case watched[sender]:
				direction, watchedAddr = events.DirectionOut, sender
			default:
				continue
			}

			event := events.ChainTransaction{
				Network:   chain.Network,
				TxHash:    tx.Hash().Hex(),
				Direction: direction,
				Token:     zeroAddress,
				From:      strings.ToLower(sender.Hex()),
				To:        strings.ToLower(tx.To().Hex()),
				Amount:    tx.Value().String(),
				Block:     n,
			}
			if err := s.publish(ctx, watchedAddr, event); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Scanner) publish(ctx context.Context, watchedAddr common.Address, event events.ChainTransaction) error {
	if err := s.producer.PublishChainTransaction(ctx, strings.ToLower(watchedAddr.Hex()), event); err != nil {
		return fmt.Errorf("publish tx %s: %w", event.TxHash, err)
	}
	s.logger.Info("chain transaction published",
		zap.String("network", event.Network),
		zap.String("direction", event.Direction),
		zap.String("txHash", event.TxHash),
		zap.String("token", event.Token),
		zap.String("amount", event.Amount),
	)
	return nil
}
