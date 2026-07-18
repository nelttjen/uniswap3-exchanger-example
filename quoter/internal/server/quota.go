package server

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"quoter/internal/proto/quoter"
	"quoter/internal/services/chains/eth"
)

func (q *QuoterGRPC) GetQuote(ctx context.Context, req *quoter.QuoteRequest) (*quoter.QuoteResponse, error) {
	var caller eth.Quoter

	switch req.Network {
	case NetworkETHSepolia:
		caller = q.ethSepoliaQuoter

	case NetworkBaseSepolia:
		caller = q.baseSepoliaQuoter

	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported network: %s", req.Network)
	}

	amountIn, err := parseAmount(req.InAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid amount: %s", err)
	}
	amountOut, err := caller.GetQuote(ctx, req.InToken, req.OutToken, amountIn, req.FeeTier)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get quote: %v", err)
	}

	impact, err := caller.PriceImpact(
		ctx,
		req.InToken, req.OutToken,
		req.InDecimals, req.OutDecimals,
		amountIn, amountOut, req.FeeTier,
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get price impact: %v", err)
	}

	return &quoter.QuoteResponse{
		OutAmount:   amountOut.String(),
		PriceImpact: impact,
		Available:   true,
	}, nil
}

func parseAmount(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(strings.TrimSpace(s), 10)
	if !ok {
		return nil, fmt.Errorf("invalid amount: %q", s)
	}
	if n.Sign() <= 0 {
		return nil, fmt.Errorf("amount must be > 0, got %q", s)
	}
	return n, nil
}
