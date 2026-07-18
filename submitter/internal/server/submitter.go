package server

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"

	"submitter/internal/config"
	submitterpb "submitter/internal/proto/submitter"
	submitterrepo "submitter/internal/repo/gen/submitter"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const zeroAddress = "0x0000000000000000000000000000000000000000"

type SubmitterGRPC struct {
	submitterpb.UnimplementedSubmitterServiceServer

	logger *zap.Logger
	db     *pgxpool.Pool
	repo   submitterrepo.Querier

	clients     map[string]*ethclient.Client
	cfg         config.Config
	executorKey *ecdsa.PrivateKey
}

func NewSubmitterGRPC(logger *zap.Logger, db *pgxpool.Pool, repo submitterrepo.Querier, clients map[string]*ethclient.Client, cfg config.Config, executorKey *ecdsa.PrivateKey) *SubmitterGRPC {
	return &SubmitterGRPC{
		logger:      logger,
		db:          db,
		repo:        repo,
		clients:     clients,
		cfg:         cfg,
		executorKey: executorKey,
	}
}

func (s *SubmitterGRPC) Health(ctx context.Context, _ *submitterpb.SubmitterEmpty) (*submitterpb.SubmitterEmpty, error) {
	return &submitterpb.SubmitterEmpty{}, nil
}

func (s *SubmitterGRPC) Prepare(ctx context.Context, req *submitterpb.PrepareRequest) (*submitterpb.PrepareResponse, error) {
	client, ok := s.clients[req.Network]
	if !ok {
		return nil, status.Errorf(codes.InvalidArgument, "unknown network %q", req.Network)
	}

	var nonce uint64
	if req.WalletType == "safe" {
		sn, err := safeNonce(ctx, client, common.HexToAddress(req.SafeAddress))
		if err != nil {
			s.logger.Error("failed to read safe nonce", zap.Error(err), zap.String("safe", req.SafeAddress))
			return nil, status.Error(codes.Unavailable, "rpc: safe nonce")
		}
		nonce = sn
	} else {
		pendingNonce, err := client.PendingNonceAt(ctx, common.HexToAddress(req.FromAddress))
		if err != nil {
			s.logger.Error("failed to get pending nonce", zap.Error(err), zap.String("network", req.Network))
			return nil, status.Error(codes.Unavailable, "rpc: pending nonce")
		}
		maxLive, err := s.repo.MaxLiveNonce(ctx, s.db, submitterrepo.MaxLiveNonceParams{
			Network:     submitterrepo.Networks(req.Network),
			FromAddress: req.FromAddress,
		})
		if err != nil {
			s.logger.Error("failed to get max live nonce", zap.Error(err))
			return nil, status.Error(codes.Internal, "wal: max live nonce")
		}
		nonce = pendingNonce
		if next := uint64(maxLive + 1); maxLive >= 0 && next > nonce {
			nonce = next
		}
	}

	chainID, err := client.ChainID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "rpc: chain id")
	}

	tip, err := client.SuggestGasTipCap(ctx)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "rpc: gas tip")
	}
	head, err := client.HeaderByNumber(ctx, nil)
	if err != nil || head.BaseFee == nil {
		return nil, status.Error(codes.Unavailable, "rpc: base fee")
	}
	maxFee := new(big.Int).Add(new(big.Int).Mul(head.BaseFee, big.NewInt(2)), tip)

	gasLimit := s.cfg.Submitter.GasLimitERC20
	switch {
	case req.Kind == "swap":
		gasLimit = s.cfg.Submitter.GasLimitSwap
	case strings.EqualFold(req.Token, zeroAddress):
		gasLimit = s.cfg.Submitter.GasLimitNative
	}

	return &submitterpb.PrepareResponse{
		Nonce:                nonce,
		ChainId:              chainID.String(),
		GasLimit:             gasLimit,
		MaxFeePerGas:         maxFee.String(),
		MaxPriorityFeePerGas: tip.String(),
	}, nil
}

func (s *SubmitterGRPC) Simulate(ctx context.Context, req *submitterpb.SimulateRequest) (*submitterpb.SimulateResponse, error) {
	client, ok := s.clients[req.Network]
	if !ok {
		return nil, status.Errorf(codes.InvalidArgument, "unknown network %q", req.Network)
	}

	rawBytes, err := hex.DecodeString(strings.TrimPrefix(req.SignedTx, "0x"))
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "signed_tx is not hex")
	}
	tx := new(types.Transaction)
	if err := tx.UnmarshalBinary(rawBytes); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode signed tx: %v", err)
	}
	sender, err := types.Sender(types.LatestSignerForChainID(tx.ChainId()), tx)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "cannot recover tx sender")
	}

	_, err = client.CallContract(ctx, ethereum.CallMsg{
		From:      sender,
		To:        tx.To(),
		Gas:       tx.Gas(),
		GasFeeCap: tx.GasFeeCap(),
		GasTipCap: tx.GasTipCap(),
		Value:     tx.Value(),
		Data:      tx.Data(),
	}, nil)
	if err != nil {
		s.logger.Info("simulation reverted", zap.Error(err), zap.String("txHash", tx.Hash().Hex()))
		return &submitterpb.SimulateResponse{Ok: false, RevertReason: err.Error()}, nil
	}

	return &submitterpb.SimulateResponse{Ok: true}, nil
}

func (s *SubmitterGRPC) Submit(ctx context.Context, req *submitterpb.SubmitRequest) (*submitterpb.SubmitResponse, error) {
	client, ok := s.clients[req.Network]
	if !ok {
		return nil, status.Errorf(codes.InvalidArgument, "unknown network %q", req.Network)
	}

	var tx *types.Transaction
	if req.WalletType == "safe" {
		var err error
		tx, err = s.buildSafeExecTx(ctx, safeSubmit{
			idempotencyKey: req.IdempotencyKey,
			orderID:        req.OrderId,
			kind:           req.Kind,
			network:        req.Network,
			safeAddress:    req.SafeAddress,
			to:             req.SafeTo,
			value:          req.SafeValue,
			dataHex:        req.SafeData,
			signaturesHex:  req.SafeSignatures,
		})
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "build safe execTransaction: %v", err)
		}
	} else {
		rawBytes, err := hex.DecodeString(strings.TrimPrefix(req.SignedTx, "0x"))
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "signed_tx is not hex")
		}
		tx = new(types.Transaction)
		if err := tx.UnmarshalBinary(rawBytes); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "decode signed tx: %v", err)
		}
	}

	sender, err := types.Sender(types.LatestSignerForChainID(tx.ChainId()), tx)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "cannot recover tx sender")
	}

	orderID, err := uuid.Parse(req.OrderId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid order id: %v", err)
	}

	txHash := tx.Hash().Hex()

	// wal of this tx
	_, err = s.repo.InsertSubmission(ctx, s.db, submitterrepo.InsertSubmissionParams{
		IdempotencyKey: req.IdempotencyKey,
		OrderID:        orderID,
		Kind:           submitterrepo.SubmissionKind(req.Kind),
		Network:        submitterrepo.Networks(req.Network),
		WalletType:     submitterrepo.WalletType(req.WalletType),
		FromAddress:    strings.ToLower(sender.Hex()),
		Nonce:          int64(tx.Nonce()),
		TxHash:         txHash,
	})
	alreadySubmitted := false
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.logger.Error("failed to insert submission", zap.Error(err), zap.String("orderID", req.OrderId))
			return nil, status.Error(codes.Internal, "wal: insert")
		}
		existing, getErr := s.repo.GetSubmissionByIdempotencyKey(ctx, s.db, req.IdempotencyKey)
		if getErr != nil {
			return nil, status.Error(codes.Internal, "wal: get existing")
		}
		switch {
		case existing.Status == submitterrepo.SubmissionStatusConfirmed,
			existing.Status == submitterrepo.SubmissionStatusFailed:
			return &submitterpb.SubmitResponse{TxHash: existing.TxHash, Status: string(existing.Status)}, nil

		case strings.EqualFold(existing.TxHash, txHash):
			alreadySubmitted = existing.Status == submitterrepo.SubmissionStatusSubmitted

		case existing.Status == submitterrepo.SubmissionStatusSubmitting:
			if _, err := s.repo.SupersedeSubmission(ctx, s.db, submitterrepo.SupersedeSubmissionParams{
				TxHash:         txHash,
				Nonce:          int64(tx.Nonce()),
				IdempotencyKey: req.IdempotencyKey,
			}); err != nil {
				return nil, status.Error(codes.Internal, "wal: supersede")
			}
			s.logger.Info("superseded a never-broadcast submission",
				zap.String("oldTxHash", existing.TxHash), zap.String("newTxHash", txHash))

		default:
			return &submitterpb.SubmitResponse{TxHash: existing.TxHash, Status: "already_submitted"}, nil
		}
	}

	if err := client.SendTransaction(ctx, tx); err != nil {
		if isAlreadyKnown(err) {
			s.logger.Info("tx already known by the node", zap.String("txHash", txHash))
		} else {
			s.logger.Error("broadcast failed", zap.Error(err), zap.String("txHash", txHash))
			return nil, status.Errorf(codes.Unavailable, "broadcast: %v", err)
		}
	}

	sub, err := s.repo.GetSubmissionByIdempotencyKey(ctx, s.db, req.IdempotencyKey)
	if err == nil && sub.Status == submitterrepo.SubmissionStatusSubmitting {
		if err := s.repo.SetSubmissionStatus(ctx, s.db, submitterrepo.SetSubmissionStatusParams{
			ID:     sub.ID,
			Status: submitterrepo.SubmissionStatusSubmitted,
		}); err != nil {
			s.logger.Warn("failed to mark submission submitted", zap.Error(err), zap.String("txHash", txHash))
		}
	}

	s.logger.Info("transaction submitted",
		zap.String("orderID", req.OrderId),
		zap.String("kind", req.Kind),
		zap.String("txHash", txHash),
		zap.Uint64("nonce", tx.Nonce()),
	)

	respStatus := "submitted"
	if alreadySubmitted {
		respStatus = "already_submitted"
	}
	return &submitterpb.SubmitResponse{TxHash: txHash, Status: respStatus}, nil
}

func isAlreadyKnown(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already known") ||
		strings.Contains(msg, "already exists") ||
		strings.Contains(msg, "known transaction") ||
		strings.Contains(msg, "nonce too low") // mined between retry attempts
}
