package server

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	riskrepo "risk/internal/repo/gen/risk"
	"risk/pkg/tokenamount"
	"risk/pkg/utils/postgres"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// keccak256("Transfer(address,address,uint256)")
var transferTopic = crypto.Keccak256Hash([]byte("Transfer(address,address,uint256)"))

const zeroAddress = "0x0000000000000000000000000000000000000000"

// verifyPaymentOnChain proves the order's payment really happened: the tx
// exists, succeeded, and moved at least amount_in of the order's in-token to
// its payment_address. This closes the trust hole where a forged kafka event
// could push an unpaid order into the pipeline - without a real transfer here,
// risk refuses to approve and the signer never signs.
//
// Returns a non-empty reason string when the payment cannot be confirmed.
func (s *RiskGRPC) verifyPaymentOnChain(ctx context.Context, order riskrepo.GetOrderForCheckRow) (string, error) {
	client, ok := s.rpcClients[string(order.Network)]
	if !ok {
		return "", fmt.Errorf("no rpc client for network %s", order.Network)
	}

	txHash := common.HexToHash(order.PaymentTxHash)
	receipt, err := client.TransactionReceipt(ctx, txHash)
	if err != nil {
		// unknown tx is a hard fail: we cannot confirm a payment that the node
		// does not know about (could be forged, could be a wrong hash)
		return fmt.Sprintf("payment transaction %s not found on-chain", order.PaymentTxHash), nil
	}
	if receipt.Status != types.ReceiptStatusSuccessful {
		return fmt.Sprintf("payment transaction %s reverted on-chain", order.PaymentTxHash), nil
	}

	required, err := tokenamount.NewTokenAmountFromString(
		postgres.NumericToString(order.AmountIn), int(order.TokenInDecimals))
	if err != nil {
		return "", fmt.Errorf("parse amount_in: %w", err)
	}

	received := s.receivedAmount(ctx, client, order, receipt, txHash)
	if received == nil {
		return fmt.Sprintf("payment transaction %s has no matching transfer to %s", order.PaymentTxHash, order.PaymentAddress), nil
	}
	if received.Cmp(required.Raw()) < 0 {
		return fmt.Sprintf("payment %s is below the order amount %s", received, required.String()), nil
	}

	return "", nil
}

// receivedAmount sums what the payment_address actually received in the order's
// in-token from this tx: ERC-20 via Transfer logs, native via the tx value.
func (s *RiskGRPC) receivedAmount(ctx context.Context, client *ethclient.Client, order riskrepo.GetOrderForCheckRow, receipt *types.Receipt, txHash common.Hash) *big.Int {
	paymentAddr := common.HexToAddress(order.PaymentAddress)

	if strings.EqualFold(order.TokenInAddress, zeroAddress) {
		// native coin: the transfer is the tx value, and only if it targets the address
		tx, _, err := client.TransactionByHash(ctx, txHash)
		if err != nil || tx.To() == nil || *tx.To() != paymentAddr {
			return nil
		}
		return tx.Value()
	}

	// ERC-20: sum Transfer(*, paymentAddr) logs emitted by the in-token contract
	tokenContract := common.HexToAddress(order.TokenInAddress)
	total := new(big.Int)
	found := false
	for _, log := range receipt.Logs {
		if log.Address != tokenContract || len(log.Topics) < 3 || log.Topics[0] != transferTopic {
			continue
		}
		if common.BytesToAddress(log.Topics[2].Bytes()) != paymentAddr {
			continue
		}
		total.Add(total, new(big.Int).SetBytes(log.Data))
		found = true
	}
	if !found {
		return nil
	}
	return total
}
