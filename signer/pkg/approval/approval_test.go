package approval

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"
)

func testOrder() Order {
	return Order{
		OrderID:        "281a4faf-aa22-404f-b870-3b3ef50c6310",
		UserID:         "b98d856f-ae8c-48ff-90fd-c79d54bd4d6d",
		Network:        "eth-sepolia",
		TokenIn:        "0x0000000000000000000000000000000000000000",
		TokenOut:       "0x95DFF03A82F78CD38DBA6A2E2E64437A923B4056", // mixed case on purpose
		AmountIn:       "0.01",
		QuoteAmount:    "19.565642",
		PaymentAmount:  "0.0105",
		PayerAddress:   "0x2ca49c36a1d9d715C3042a3E0Dd8dC1D4498D2bB",
		PaymentAddress: "0xbc6AD74a3a2BbE6f01Cd30e4415921a717819217",
		PaymentTxHash:  "0xABCDEF",
	}
}

// the checker signs, the signer independently re-derives the hash and verifies:
// the full approval round-trip must close
func TestApprovalRoundTrip(t *testing.T) {
	seed := "4c8e0bb840b134c9942d1ba00fdcbe6f2f95d41ec9464ec7f8dd3f17c60f1c2e"
	priv, err := KeyFromSeedHex(seed)
	if err != nil {
		t.Fatalf("key from seed: %v", err)
	}

	payloadHash, signature, err := Build(priv, testOrder())
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	// signer side: rebuild the hash from the same order data
	canonical, err := CanonicalJSON(testOrder())
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	if got := HashHex(canonical); got != payloadHash {
		t.Fatalf("re-derived hash mismatch: %s != %s", got, payloadHash)
	}

	hashBytes, _ := hex.DecodeString(payloadHash)
	sigBytes, _ := hex.DecodeString(signature)
	if !ed25519.Verify(priv.Public().(ed25519.PublicKey), hashBytes, sigBytes) {
		t.Fatal("signature does not verify")
	}
}

// any payload field change must change the hash - otherwise approvals could be
// replayed onto a modified order
func TestTamperedPayloadChangesHash(t *testing.T) {
	original, _ := CanonicalJSON(testOrder())

	tampered := testOrder()
	tampered.QuoteAmount = "999999"
	tamperedJSON, _ := CanonicalJSON(tampered)

	if HashHex(original) == HashHex(tamperedJSON) {
		t.Fatal("tampered payload produced the same hash")
	}
}

// address case must not affect the hash: DB stores mixed-case, canonical form lowercases
func TestAddressCaseInsensitive(t *testing.T) {
	upper := testOrder()
	lower := testOrder()
	lower.PayerAddress = "0x2ca49c36a1d9d715c3042a3e0dd8dc1d4498d2bb"

	upperJSON, _ := CanonicalJSON(upper)
	lowerJSON, _ := CanonicalJSON(lower)
	if HashHex(upperJSON) != HashHex(lowerJSON) {
		t.Fatal("address case changed the hash")
	}
}
