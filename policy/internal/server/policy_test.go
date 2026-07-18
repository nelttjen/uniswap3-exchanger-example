package server

import (
	"context"
	"testing"

	"policy/internal/config"
	"policy/internal/proto/checker"
	quoterpb "policy/internal/proto/quoter"
	policyrepo "policy/internal/repo/gen/policy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

const usdcAddress = "0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238"

type fakePolicyRepo struct {
	order       policyrepo.GetOrderForCheckRow
	blacklisted bool
}

func (f *fakePolicyRepo) GetOrderForCheck(context.Context, policyrepo.DBTX, uuid.UUID) (policyrepo.GetOrderForCheckRow, error) {
	return f.order, nil
}

func (f *fakePolicyRepo) GetUsdcPairInfo(context.Context, policyrepo.DBTX, policyrepo.GetUsdcPairInfoParams) (policyrepo.GetUsdcPairInfoRow, error) {
	return policyrepo.GetUsdcPairInfoRow{FeeTier: 3000, UsdcDecimals: 6}, nil
}

func (f *fakePolicyRepo) IsWalletBlacklisted(context.Context, policyrepo.DBTX, policyrepo.IsWalletBlacklistedParams) (bool, error) {
	return f.blacklisted, nil
}

type fakeQuoter struct {
	available   bool
	priceImpact string
	outAmount   string
}

func (f *fakeQuoter) GetQuote(context.Context, *quoterpb.QuoteRequest, ...grpc.CallOption) (*quoterpb.QuoteResponse, error) {
	return &quoterpb.QuoteResponse{OutAmount: f.outAmount, PriceImpact: f.priceImpact, Available: f.available}, nil
}

func (f *fakeQuoter) Health(context.Context, *quoterpb.EmptyMessage, ...grpc.CallOption) (*quoterpb.EmptyMessage, error) {
	return &quoterpb.EmptyMessage{}, nil
}

func numeric(t *testing.T, s string) pgtype.Numeric {
	t.Helper()
	var n pgtype.Numeric
	if err := n.Scan(s); err != nil {
		t.Fatalf("scan numeric %q: %v", s, err)
	}
	return n
}

func policyConfig() config.Config {
	cfg := config.Config{}
	cfg.Policy.AllowedNetworks = []string{"eth-sepolia"}
	cfg.Policy.MinOrderUSDC = 10
	cfg.Policy.MaxOrderUSDC = 1000
	cfg.Policy.MaxSlippagePercent = 5
	cfg.Policy.USDCAddresses = map[string]string{
		"eth-sepolia":  usdcAddress,
		"base-sepolia": usdcAddress,
	}
	return cfg
}

func policyOrder(t *testing.T, network, amountIn string) policyrepo.GetOrderForCheckRow {
	return policyrepo.GetOrderForCheckRow{
		ID:               uuid.New(),
		UserID:           uuid.New(),
		ClientAddress:    "0x2ca49c36a1d9d715C3042a3E0Dd8dC1D4498D2bB",
		Status:           policyrepo.OrderStatusApprovalPending,
		AmountIn:         numeric(t, amountIn),
		AmountInUsdc:     numeric(t, amountIn),
		QuoteAmount:      numeric(t, "19.5"),
		Network:          policyrepo.Networks(network),
		TokenInAddress:   usdcAddress,
		TokenInDecimals:  6,
		TokenOutAddress:  "0x0000000000000000000000000000000000000000",
		TokenOutDecimals: 18,
		FeeTier:          3000,
	}
}

func runPolicy(t *testing.T, repo *fakePolicyRepo, q *fakeQuoter) *checker.CheckResponse {
	t.Helper()
	srv := NewPolicyGRPC(zap.NewNop(), nil, repo, q, policyConfig(), nil)
	resp, err := srv.Check(context.Background(), &checker.CheckRequest{OrderId: repo.order.ID.String(), Preflight: true})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return resp
}

func okQuoter() *fakeQuoter {
	return &fakeQuoter{available: true, priceImpact: "0.10", outAmount: "1000000"}
}

func TestPolicyApprovesValidOrder(t *testing.T) {
	repo := &fakePolicyRepo{order: policyOrder(t, "eth-sepolia", "500")}
	resp := runPolicy(t, repo, okQuoter())
	if !resp.Approved {
		t.Fatalf("expected approval, reasons: %v", resp.Reasons)
	}
}

func TestPolicyRejectsDisallowedNetwork(t *testing.T) {
	repo := &fakePolicyRepo{order: policyOrder(t, "base-sepolia", "500")}
	resp := runPolicy(t, repo, okQuoter())
	if resp.Approved {
		t.Fatal("expected rejection for disallowed network")
	}
}

func TestPolicyRejectsBlacklistedPayer(t *testing.T) {
	repo := &fakePolicyRepo{order: policyOrder(t, "eth-sepolia", "500"), blacklisted: true}
	resp := runPolicy(t, repo, okQuoter())
	if resp.Approved {
		t.Fatal("expected rejection for blacklisted payer")
	}
}

func TestPolicyRejectsBelowMinimum(t *testing.T) {
	repo := &fakePolicyRepo{order: policyOrder(t, "eth-sepolia", "5")}
	resp := runPolicy(t, repo, okQuoter())
	if resp.Approved {
		t.Fatal("expected rejection below minimum")
	}
}

func TestPolicyRejectsAboveMaximum(t *testing.T) {
	repo := &fakePolicyRepo{order: policyOrder(t, "eth-sepolia", "2000")}
	resp := runPolicy(t, repo, okQuoter())
	if resp.Approved {
		t.Fatal("expected rejection above maximum")
	}
}

func TestPolicyRejectsNoLiquidity(t *testing.T) {
	repo := &fakePolicyRepo{order: policyOrder(t, "eth-sepolia", "500")}
	resp := runPolicy(t, repo, &fakeQuoter{available: false})
	if resp.Approved {
		t.Fatal("expected rejection with no liquidity")
	}
}

func TestPolicyRejectsHighSlippage(t *testing.T) {
	repo := &fakePolicyRepo{order: policyOrder(t, "eth-sepolia", "500")}
	resp := runPolicy(t, repo, &fakeQuoter{available: true, priceImpact: "6.0", outAmount: "1000000"})
	if resp.Approved {
		t.Fatal("expected rejection for high slippage")
	}
}
