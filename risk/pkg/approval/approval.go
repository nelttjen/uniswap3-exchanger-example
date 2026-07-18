package approval

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

type Order struct {
	OrderID        string
	UserID         string
	Network        string
	TokenIn        string
	TokenOut       string
	AmountIn       string
	QuoteAmount    string // amount user is owed
	PaymentAmount  string // actually received on-chain
	PayerAddress   string
	PaymentAddress string
	PaymentTxHash  string
}

func (o Order) Fields() map[string]string {
	return map[string]string{
		"order_id":        o.OrderID,
		"user_id":         o.UserID,
		"network":         o.Network,
		"token_in":        strings.ToLower(o.TokenIn),
		"token_out":       strings.ToLower(o.TokenOut),
		"amount_in":       o.AmountIn,
		"quote_amount":    o.QuoteAmount,
		"payment_amount":  o.PaymentAmount,
		"payer_address":   strings.ToLower(o.PayerAddress),
		"payment_address": strings.ToLower(o.PaymentAddress),
		"payment_tx_hash": strings.ToLower(o.PaymentTxHash),
		"idempotency_key": o.OrderID + "-swap-v1",
	}
}

func CanonicalJSON(o Order) ([]byte, error) {
	canonical, err := json.Marshal(o.Fields())
	if err != nil {
		return nil, fmt.Errorf("marshal canonical payload: %w", err)
	}
	return canonical, nil
}

func HashHex(canonical []byte) string {
	hash := sha256.Sum256(canonical)
	return hex.EncodeToString(hash[:])
}

func Build(priv ed25519.PrivateKey, o Order) (payloadHash, signature string, err error) {
	canonical, err := CanonicalJSON(o)
	if err != nil {
		return "", "", err
	}

	hash := sha256.Sum256(canonical)
	return hex.EncodeToString(hash[:]), hex.EncodeToString(ed25519.Sign(priv, hash[:])), nil
}

func KeyFromSeedHex(seedHex string) (ed25519.PrivateKey, error) {
	seed, err := hex.DecodeString(strings.TrimSpace(seedHex))
	if err != nil {
		return nil, fmt.Errorf("decode ed25519 seed: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("ed25519 seed must be %d bytes, got %d", ed25519.SeedSize, len(seed))
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
