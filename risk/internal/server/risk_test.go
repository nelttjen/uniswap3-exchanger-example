package server

import (
	"context"
	"testing"

	"risk/internal/config"
	"risk/internal/proto/checker"
	riskrepo "risk/internal/repo/gen/risk"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"
)

type fakeRiskRepo struct {
	order       riskrepo.GetOrderForCheckRow
	recent      int64
	dayVolume   string
	rejected    int64
	monthVolume string
}

func (f *fakeRiskRepo) GetOrderForCheck(context.Context, riskrepo.DBTX, uuid.UUID) (riskrepo.GetOrderForCheckRow, error) {
	return f.order, nil
}

func (f *fakeRiskRepo) CountRecentOrdersByUser(context.Context, riskrepo.DBTX, riskrepo.CountRecentOrdersByUserParams) (int64, error) {
	return f.recent, nil
}

func (f *fakeRiskRepo) CountRejectedByUserToday(context.Context, riskrepo.DBTX, uuid.UUID) (int64, error) {
	return f.rejected, nil
}

func (f *fakeRiskRepo) SumDayVolumeUSDCByUser(context.Context, riskrepo.DBTX, riskrepo.SumDayVolumeUSDCByUserParams) (pgtype.Numeric, error) {
	return numeric(nil, f.dayVolume), nil
}

func (f *fakeRiskRepo) SumMonthVolumeUSDCByAddress(context.Context, riskrepo.DBTX, riskrepo.SumMonthVolumeUSDCByAddressParams) (pgtype.Numeric, error) {
	return numeric(nil, f.monthVolume), nil
}

func numeric(t *testing.T, s string) pgtype.Numeric {
	if s == "" {
		s = "0"
	}
	var n pgtype.Numeric
	if err := n.Scan(s); err != nil {
		if t != nil {
			t.Fatalf("scan numeric %q: %v", s, err)
		}
	}
	return n
}

func riskConfig() config.Config {
	cfg := config.Config{}
	cfg.Limits.MaxOrdersPer10Min = 3
	cfg.Limits.MaxDayVolumeUSDC = 5000
	cfg.Limits.MaxRejectedPerDay = 5
	cfg.Limits.MaxAddrMonthVolumeUSD = 10000
	return cfg
}

func riskOrder(t *testing.T, amountUsdc string) riskrepo.GetOrderForCheckRow {
	return riskrepo.GetOrderForCheckRow{
		ID:              uuid.New(),
		UserID:          uuid.New(),
		ClientAddress:   "0x2ca49c36a1d9d715C3042a3E0Dd8dC1D4498D2bB",
		Status:          riskrepo.OrderStatusApprovalPending,
		AmountInUsdc:    numeric(t, amountUsdc),
		Network:         riskrepo.NetworksEthSepolia,
		TokenInAddress:  "0x0000000000000000000000000000000000000000",
		TokenInDecimals: 18,
		TokenOutAddress: "0x95dff03a82f78cd38dba6a2e2e64437a923b4056",
	}
}

func runRisk(t *testing.T, repo *fakeRiskRepo) *checker.CheckResponse {
	t.Helper()
	srv := NewRiskGRPC(zap.NewNop(), nil, repo, riskConfig(), nil, nil)
	resp, err := srv.Check(context.Background(), &checker.CheckRequest{OrderId: repo.order.ID.String(), Preflight: true})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return resp
}

func TestRiskApprovesWithinLimits(t *testing.T) {
	repo := &fakeRiskRepo{order: riskOrder(t, "100")}
	resp := runRisk(t, repo)
	if !resp.Approved {
		t.Fatalf("expected approval, reasons: %v", resp.Reasons)
	}
}

func TestRiskRejectsTooManyRecentOrders(t *testing.T) {
	repo := &fakeRiskRepo{order: riskOrder(t, "100"), recent: 4}
	resp := runRisk(t, repo)
	if resp.Approved {
		t.Fatal("expected rejection for too many recent orders")
	}
}

func TestRiskRejectsDailyVolumeExceeded(t *testing.T) {
	repo := &fakeRiskRepo{order: riskOrder(t, "200"), dayVolume: "4900"}
	resp := runRisk(t, repo)
	if resp.Approved {
		t.Fatal("expected rejection for daily volume exceeded")
	}
}

func TestRiskRejectsTooManyRejected(t *testing.T) {
	repo := &fakeRiskRepo{order: riskOrder(t, "100"), rejected: 6}
	resp := runRisk(t, repo)
	if resp.Approved {
		t.Fatal("expected rejection for too many rejected orders")
	}
}

func TestRiskRejectsAddressMonthVolumeExceeded(t *testing.T) {
	repo := &fakeRiskRepo{order: riskOrder(t, "200"), monthVolume: "9900"}
	resp := runRisk(t, repo)
	if resp.Approved {
		t.Fatal("expected rejection for address month volume exceeded")
	}
}
