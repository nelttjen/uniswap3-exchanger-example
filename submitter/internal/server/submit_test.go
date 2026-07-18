package server

import (
	"context"
	"encoding/hex"
	"math/big"
	"testing"

	"submitter/internal/config"
	submitterpb "submitter/internal/proto/submitter"
	submitterrepo "submitter/internal/repo/gen/submitter"

	"github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeSubmitterRepo struct {
	existing    submitterrepo.Submission
	inserted    bool
	broadcasted bool
}

func (f *fakeSubmitterRepo) InsertSubmission(context.Context, submitterrepo.DBTX, submitterrepo.InsertSubmissionParams) (uuid.UUID, error) {
	f.inserted = true
	return uuid.Nil, pgx.ErrNoRows
}

func (f *fakeSubmitterRepo) GetSubmissionByIdempotencyKey(context.Context, submitterrepo.DBTX, string) (submitterrepo.Submission, error) {
	return f.existing, nil
}

func (f *fakeSubmitterRepo) SetSubmissionStatus(context.Context, submitterrepo.DBTX, submitterrepo.SetSubmissionStatusParams) error {
	return nil
}

func (f *fakeSubmitterRepo) SupersedeSubmission(context.Context, submitterrepo.DBTX, submitterrepo.SupersedeSubmissionParams) (int64, error) {
	return 1, nil
}

func (f *fakeSubmitterRepo) ListUnfinishedSubmissions(context.Context, submitterrepo.DBTX) ([]submitterrepo.Submission, error) {
	return nil, nil
}

func (f *fakeSubmitterRepo) MaxLiveNonce(context.Context, submitterrepo.DBTX, submitterrepo.MaxLiveNonceParams) (int64, error) {
	return -1, nil
}

func signedTxHex(t *testing.T) (string, string) {
	t.Helper()
	key, err := ethcrypto.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	chainID := big.NewInt(11155111)
	to := ethcrypto.PubkeyToAddress(key.PublicKey)
	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     0,
		GasTipCap: big.NewInt(1_000_000_000),
		GasFeeCap: big.NewInt(2_000_000_000),
		Gas:       21000,
		To:        &to,
		Value:     big.NewInt(1),
	})
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(chainID), key)
	if err != nil {
		t.Fatalf("sign tx: %v", err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal tx: %v", err)
	}
	return hex.EncodeToString(raw), signed.Hash().Hex()
}

func TestSubmitIsIdempotentOnConfirmedSubmission(t *testing.T) {
	raw, txHash := signedTxHex(t)
	orderID := uuid.New()
	repo := &fakeSubmitterRepo{existing: submitterrepo.Submission{
		IdempotencyKey: orderID.String() + "-swap-v1",
		OrderID:        orderID,
		TxHash:         txHash,
		Status:         submitterrepo.SubmissionStatusConfirmed,
	}}

	srv := NewSubmitterGRPC(zap.NewNop(), nil, repo, map[string]*ethclient.Client{"eth-sepolia": nil}, config.Config{}, nil)

	resp, err := srv.Submit(context.Background(), &submitterpb.SubmitRequest{
		IdempotencyKey: orderID.String() + "-swap-v1",
		OrderId:        orderID.String(),
		Kind:           "swap",
		Network:        "eth-sepolia",
		WalletType:     "eoa",
		SignedTx:       raw,
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if resp.Status != string(submitterrepo.SubmissionStatusConfirmed) {
		t.Fatalf("expected confirmed status, got %q", resp.Status)
	}
	if repo.broadcasted {
		t.Fatal("must not broadcast an already-confirmed submission")
	}
}

func TestSubmitRejectsUnknownNetwork(t *testing.T) {
	srv := NewSubmitterGRPC(zap.NewNop(), nil, &fakeSubmitterRepo{}, map[string]*ethclient.Client{}, config.Config{}, nil)
	_, err := srv.Submit(context.Background(), &submitterpb.SubmitRequest{Network: "unknown", WalletType: "eoa"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument, got %v", err)
	}
}
