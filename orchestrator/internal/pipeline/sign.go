package pipeline

import (
	"context"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"go.uber.org/zap"
	"orchestrator/internal/config"
	signerpb "orchestrator/internal/proto/signer"
	submitterpb "orchestrator/internal/proto/submitter"
)

// signPlan is the result of collecting signatures: for eoa a full signed tx,
// for safe the inner call plus the threshold owner signatures the submitter
// wraps in execTransaction.
type signPlan struct {
	isSafe    bool
	signedTx  string // eoa: hex raw signed tx
	safeTo    string // safe: inner call fields (identical across all signers)
	safeValue string
	safeData  string
	sigs      string // safe: owner signatures concatenated, sorted by owner
	txHash    string // eoa tx hash / safe SafeTxHash, for logging
}

// sign collects the signature(s) needed for the wallet. EOA: the first signer
// returns the full signed tx. Safe: query signers until `threshold` valid owner
// signatures are collected, then sort them by owner address (Safe requires
// ascending order) and concatenate.
func (p *Pipeline) sign(ctx context.Context, wallet config.Wallet, req *signerpb.SignRequest) (*signPlan, error) {
	req.Tx.WalletType = wallet.Type
	if wallet.Type == "safe" {
		req.Tx.SafeAddress = wallet.Address
	}

	if wallet.Type != "safe" {
		for _, addr := range wallet.Signers {
			client, ok := p.clients.Signers[addr]
			if !ok {
				continue
			}
			resp, err := client.Sign(ctx, req)
			if err != nil {
				p.logger.Warn("signer refused or failed", zap.String("signer", addr), zap.Error(err))
				continue
			}
			return &signPlan{signedTx: resp.SignedTx, txHash: resp.TxHash}, nil
		}
		return nil, fmt.Errorf("no eoa signer produced a signature for wallet %s", wallet.Address)
	}

	// safe: collect threshold owner signatures
	type ownerSig struct {
		owner string
		sig   string
	}
	var collected []ownerSig
	var safeTo, safeValue, safeData, safeTxHash string
	for _, addr := range wallet.Signers {
		if len(collected) >= wallet.Threshold {
			break
		}
		client, ok := p.clients.Signers[addr]
		if !ok {
			continue
		}
		resp, err := client.Sign(ctx, req)
		if err != nil {
			p.logger.Warn("safe owner signer refused or failed", zap.String("signer", addr), zap.Error(err))
			continue
		}
		collected = append(collected, ownerSig{owner: resp.OwnerAddress, sig: resp.Signature})
		safeTo, safeValue, safeData, safeTxHash = resp.SafeTo, resp.SafeValue, resp.SafeData, resp.TxHash
	}
	if len(collected) < wallet.Threshold {
		return nil, fmt.Errorf("collected %d/%d safe signatures for wallet %s", len(collected), wallet.Threshold, wallet.Address)
	}

	// Safe checkSignatures requires signatures ordered by ascending owner address
	sort.Slice(collected, func(i, j int) bool {
		return strings.ToLower(collected[i].owner) < strings.ToLower(collected[j].owner)
	})
	var sigs strings.Builder
	for _, c := range collected {
		raw, err := hex.DecodeString(strings.TrimPrefix(c.sig, "0x"))
		if err != nil {
			return nil, fmt.Errorf("decode owner %s signature: %w", c.owner, err)
		}
		sigs.Write(raw)
	}

	return &signPlan{
		isSafe:    true,
		safeTo:    safeTo,
		safeValue: safeValue,
		safeData:  safeData,
		sigs:      hex.EncodeToString([]byte(sigs.String())),
		txHash:    safeTxHash,
	}, nil
}

// submitRequest builds the Submit call from a sign plan, filling either the
// eoa signed_tx or the safe execTransaction fields.
func submitRequest(plan *signPlan, wallet config.Wallet, idempotencyKey, orderID, kind, network string) *submitterpb.SubmitRequest {
	req := &submitterpb.SubmitRequest{
		IdempotencyKey: idempotencyKey,
		OrderId:        orderID,
		Kind:           kind,
		Network:        network,
		WalletType:     wallet.Type,
	}
	if plan.isSafe {
		req.SafeAddress = wallet.Address
		req.SafeTo = plan.safeTo
		req.SafeValue = plan.safeValue
		req.SafeData = plan.safeData
		req.SafeSignatures = plan.sigs
	} else {
		req.SignedTx = plan.signedTx
	}
	return req
}
