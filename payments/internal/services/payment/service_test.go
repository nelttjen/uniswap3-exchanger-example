package payment

import (
	"context"
	"testing"

	"payments/internal/events"
	paymentsrepo "payments/internal/repo/gen/payments"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"
)

const nativeToken = "0x0000000000000000000000000000000000000000"

type fakePaymentsRepo struct {
	order      paymentsrepo.GetWaitingOrderByPayerRow
	noOrder    bool
	markedRows int64
	marked     bool
}

func (f *fakePaymentsRepo) GetWaitingOrderByPayer(context.Context, paymentsrepo.DBTX, paymentsrepo.GetWaitingOrderByPayerParams) (paymentsrepo.GetWaitingOrderByPayerRow, error) {
	if f.noOrder {
		return paymentsrepo.GetWaitingOrderByPayerRow{}, pgx.ErrNoRows
	}
	return f.order, nil
}

func (f *fakePaymentsRepo) MarkOrderPaymentFound(context.Context, paymentsrepo.DBTX, paymentsrepo.MarkOrderPaymentFoundParams) (int64, error) {
	f.marked = true
	return f.markedRows, nil
}

func (f *fakePaymentsRepo) AssignPaymentAddress(context.Context, paymentsrepo.DBTX, paymentsrepo.AssignPaymentAddressParams) (int64, error) {
	return 0, nil
}

func (f *fakePaymentsRepo) ExpireOverdueOrders(context.Context, paymentsrepo.DBTX) (int64, error) {
	return 0, nil
}

func (f *fakePaymentsRepo) GetScannerCursor(context.Context, paymentsrepo.DBTX, paymentsrepo.Networks) (int64, error) {
	return 0, nil
}

func (f *fakePaymentsRepo) ListScanAddresses(context.Context, paymentsrepo.DBTX, paymentsrepo.Networks) ([]string, error) {
	return nil, nil
}

func (f *fakePaymentsRepo) SetScannerCursor(context.Context, paymentsrepo.DBTX, paymentsrepo.SetScannerCursorParams) error {
	return nil
}

type fakePublisher struct {
	published int
}

func (f *fakePublisher) PublishOrderReady(context.Context, events.OrderReady) error {
	f.published++
	return nil
}

func numeric(t *testing.T, s string) pgtype.Numeric {
	t.Helper()
	var n pgtype.Numeric
	if err := n.Scan(s); err != nil {
		t.Fatalf("scan numeric %q: %v", s, err)
	}
	return n
}

func waitingOrder(t *testing.T, amountIn string) paymentsrepo.GetWaitingOrderByPayerRow {
	return paymentsrepo.GetWaitingOrderByPayerRow{
		ID:              uuid.New(),
		AmountIn:        numeric(t, amountIn),
		PaymentAddress:  "0xbc6AD74a3a2BbE6f01Cd30e4415921a717819217",
		TokenInAddress:  nativeToken,
		TokenInDecimals: 18,
	}
}

func newService(repo *fakePaymentsRepo, pub *fakePublisher) Service {
	return NewService(ServiceParams{
		Logger:       zap.NewNop(),
		PaymentsRepo: repo,
		Events:       pub,
	})
}

func transfer(amountRaw, token string) IncomingTransfer {
	return IncomingTransfer{
		Network:   "eth-sepolia",
		TxHash:    "0xdeadbeef",
		Token:     token,
		From:      "0x2ca49c36a1d9d715C3042a3E0Dd8dC1D4498D2bB",
		To:        "0xbc6AD74a3a2BbE6f01Cd30e4415921a717819217",
		AmountRaw: amountRaw,
	}
}

func TestPaymentMatchesValidTransfer(t *testing.T) {
	repo := &fakePaymentsRepo{order: waitingOrder(t, "0.01"), markedRows: 1}
	pub := &fakePublisher{}
	if err := newService(repo, pub).ProcessIncomingTransfer(context.Background(), transfer("10000000000000000", nativeToken)); err != nil {
		t.Fatalf("process: %v", err)
	}
	if !repo.marked {
		t.Fatal("expected order marked as payment_found")
	}
	if pub.published != 1 {
		t.Fatalf("expected 1 published event, got %d", pub.published)
	}
}

func TestPaymentSkipsWrongToken(t *testing.T) {
	repo := &fakePaymentsRepo{order: waitingOrder(t, "0.01"), markedRows: 1}
	pub := &fakePublisher{}
	if err := newService(repo, pub).ProcessIncomingTransfer(context.Background(), transfer("10000000000000000", "0x95dff03a82f78cd38dba6a2e2e64437a923b4056")); err != nil {
		t.Fatalf("process: %v", err)
	}
	if repo.marked || pub.published != 0 {
		t.Fatal("wrong token must not match the order")
	}
}

func TestPaymentSkipsInsufficientAmount(t *testing.T) {
	repo := &fakePaymentsRepo{order: waitingOrder(t, "0.01"), markedRows: 1}
	pub := &fakePublisher{}
	if err := newService(repo, pub).ProcessIncomingTransfer(context.Background(), transfer("5000000000000000", nativeToken)); err != nil {
		t.Fatalf("process: %v", err)
	}
	if repo.marked || pub.published != 0 {
		t.Fatal("underpayment must not match the order")
	}
}

func TestPaymentSkipsWithoutWaitingOrder(t *testing.T) {
	repo := &fakePaymentsRepo{noOrder: true}
	pub := &fakePublisher{}
	if err := newService(repo, pub).ProcessIncomingTransfer(context.Background(), transfer("10000000000000000", nativeToken)); err != nil {
		t.Fatalf("process: %v", err)
	}
	if repo.marked || pub.published != 0 {
		t.Fatal("a transfer without a waiting order must be skipped")
	}
}
