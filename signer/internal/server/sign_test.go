package server

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"testing"

	"signer/internal/config"
	signerpb "signer/internal/proto/signer"
	"signer/pkg/approval"

	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type approver struct {
	name string
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
}

func newApprover(t *testing.T, name string) approver {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate approver key: %v", err)
	}
	return approver{name: name, priv: priv, pub: pub}
}

func testOrder() approval.Order {
	return approval.Order{
		OrderID:        "6f1a0f7e-2c3d-4a5b-8c9d-0e1f2a3b4c5d",
		UserID:         "a1b2c3d4-e5f6-7a8b-9c0d-1e2f3a4b5c6d",
		Network:        "eth-sepolia",
		TokenIn:        "0x0000000000000000000000000000000000000000",
		TokenOut:       "0x95dff03a82f78cd38dba6a2e2e64437a923b4056",
		AmountIn:       "0.01",
		QuoteAmount:    "19.5",
		PaymentAmount:  "0.01",
		PayerAddress:   "0x2ca49c36a1d9d715C3042a3E0Dd8dC1D4498D2bB",
		PaymentAddress: "0xbc6AD74a3a2BbE6f01Cd30e4415921a717819217",
		PaymentTxHash:  "0xabcdef",
	}
}

func orderPayload(o approval.Order) *signerpb.OrderPayload {
	return &signerpb.OrderPayload{
		OrderId:        o.OrderID,
		UserId:         o.UserID,
		Network:        o.Network,
		TokenIn:        o.TokenIn,
		TokenOut:       o.TokenOut,
		AmountIn:       o.AmountIn,
		QuoteAmount:    o.QuoteAmount,
		PaymentAmount:  o.PaymentAmount,
		PayerAddress:   o.PayerAddress,
		PaymentAddress: o.PaymentAddress,
		PaymentTxHash:  o.PaymentTxHash,
	}
}

func buildApproval(t *testing.T, a approver, o approval.Order) *signerpb.Approval {
	t.Helper()
	hash, sig, err := approval.Build(a.priv, o)
	if err != nil {
		t.Fatalf("build approval: %v", err)
	}
	return &signerpb.Approval{Service: a.name, Approved: true, PayloadHash: hash, Signature: sig}
}

func newTestSigner(t *testing.T, approvers ...approver) (*SignerGRPC, string) {
	t.Helper()
	key, err := ethcrypto.GenerateKey()
	if err != nil {
		t.Fatalf("generate wallet key: %v", err)
	}
	required := make(map[string]string, len(approvers))
	for _, a := range approvers {
		required[a.name] = hex.EncodeToString(a.pub)
	}
	cfg := config.Config{}
	cfg.Signer.ID = "signer-test"
	cfg.Signer.Network = "eth-sepolia"
	cfg.Signer.WalletType = "eoa"
	cfg.Signer.RequiredApprovers = required

	srv, err := NewSignerGRPC(zap.NewNop(), cfg, key)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	return srv, ethcrypto.PubkeyToAddress(key.PublicKey).Hex()
}

func payoutTx(wallet string, o approval.Order) *signerpb.TxParams {
	return &signerpb.TxParams{
		Kind:                 "payout",
		Network:              "eth-sepolia",
		FromAddress:          wallet,
		ToAddress:            o.PayerAddress,
		Token:                o.TokenOut,
		AmountRaw:            "1000000",
		Nonce:                0,
		ChainId:              "11155111",
		GasLimit:             21000,
		MaxFeePerGas:         "2000000000",
		MaxPriorityFeePerGas: "1000000000",
	}
}

func statusCode(err error) codes.Code {
	return status.Code(err)
}

func TestSignSucceedsWithAllApprovals(t *testing.T) {
	risk, policy := newApprover(t, "risk"), newApprover(t, "policy")
	srv, wallet := newTestSigner(t, risk, policy)
	o := testOrder()

	resp, err := srv.Sign(context.Background(), &signerpb.SignRequest{
		Payload:   orderPayload(o),
		Approvals: []*signerpb.Approval{buildApproval(t, risk, o), buildApproval(t, policy, o)},
		Tx:        payoutTx(wallet, o),
	})
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if resp.SignedTx == "" || resp.TxHash == "" {
		t.Fatalf("expected a signed tx, got %+v", resp)
	}
}

func TestSignRejectsTamperedPayload(t *testing.T) {
	risk, policy := newApprover(t, "risk"), newApprover(t, "policy")
	srv, wallet := newTestSigner(t, risk, policy)
	o := testOrder()
	approvals := []*signerpb.Approval{buildApproval(t, risk, o), buildApproval(t, policy, o)}

	tampered := orderPayload(o)
	tampered.QuoteAmount = "999999"

	_, err := srv.Sign(context.Background(), &signerpb.SignRequest{
		Payload:   tampered,
		Approvals: approvals,
		Tx:        payoutTx(wallet, o),
	})
	if statusCode(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestSignRejectsMissingApprover(t *testing.T) {
	risk, policy := newApprover(t, "risk"), newApprover(t, "policy")
	srv, wallet := newTestSigner(t, risk, policy)
	o := testOrder()

	_, err := srv.Sign(context.Background(), &signerpb.SignRequest{
		Payload:   orderPayload(o),
		Approvals: []*signerpb.Approval{buildApproval(t, risk, o)},
		Tx:        payoutTx(wallet, o),
	})
	if statusCode(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestSignRejectsInvalidSignature(t *testing.T) {
	risk, policy := newApprover(t, "risk"), newApprover(t, "policy")
	srv, wallet := newTestSigner(t, risk, policy)
	o := testOrder()

	bad := buildApproval(t, policy, o)
	bad.Signature = hex.EncodeToString(make([]byte, ed25519.SignatureSize))

	_, err := srv.Sign(context.Background(), &signerpb.SignRequest{
		Payload:   orderPayload(o),
		Approvals: []*signerpb.Approval{buildApproval(t, risk, o), bad},
		Tx:        payoutTx(wallet, o),
	})
	if statusCode(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestSignRejectsUnapprovedVerdict(t *testing.T) {
	risk, policy := newApprover(t, "risk"), newApprover(t, "policy")
	srv, wallet := newTestSigner(t, risk, policy)
	o := testOrder()

	declined := buildApproval(t, policy, o)
	declined.Approved = false

	_, err := srv.Sign(context.Background(), &signerpb.SignRequest{
		Payload:   orderPayload(o),
		Approvals: []*signerpb.Approval{buildApproval(t, risk, o), declined},
		Tx:        payoutTx(wallet, o),
	})
	if statusCode(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestSignRejectsPayoutToWrongRecipient(t *testing.T) {
	risk, policy := newApprover(t, "risk"), newApprover(t, "policy")
	srv, wallet := newTestSigner(t, risk, policy)
	o := testOrder()

	tx := payoutTx(wallet, o)
	tx.ToAddress = "0x000000000000000000000000000000000000dEaD"

	_, err := srv.Sign(context.Background(), &signerpb.SignRequest{
		Payload:   orderPayload(o),
		Approvals: []*signerpb.Approval{buildApproval(t, risk, o), buildApproval(t, policy, o)},
		Tx:        tx,
	})
	if statusCode(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestSignRejectsForeignNetwork(t *testing.T) {
	risk, policy := newApprover(t, "risk"), newApprover(t, "policy")
	srv, wallet := newTestSigner(t, risk, policy)
	o := testOrder()

	tx := payoutTx(wallet, o)
	tx.Network = "base-sepolia"

	_, err := srv.Sign(context.Background(), &signerpb.SignRequest{
		Payload:   orderPayload(o),
		Approvals: []*signerpb.Approval{buildApproval(t, risk, o), buildApproval(t, policy, o)},
		Tx:        tx,
	})
	if statusCode(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}
