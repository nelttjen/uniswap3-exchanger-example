package server

import (
	"go.uber.org/zap"
	"quoter/internal/proto/quoter"
	"quoter/internal/services/chains/eth"
)

const (
	NetworkETHSepolia  = "eth-sepolia"
	NetworkBaseSepolia = "base-sepolia"
)

type QuoterGRPC struct {
	quoter.UnimplementedQuoterServiceServer

	logger            *zap.Logger
	ethSepoliaQuoter  eth.Quoter
	baseSepoliaQuoter eth.Quoter
}

func NewQuoterGRPC(logger *zap.Logger, ethSepolia, baseSepolia eth.Quoter) *QuoterGRPC {
	q := QuoterGRPC{
		logger:            logger,
		ethSepoliaQuoter:  ethSepolia,
		baseSepoliaQuoter: baseSepolia,
	}

	return &q
}
