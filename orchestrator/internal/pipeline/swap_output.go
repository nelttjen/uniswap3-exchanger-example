package pipeline

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	orchrepo "orchestrator/internal/repo/gen/orchestrator"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// keccak256("Transfer(address,address,uint256)")
var transferTopic = crypto.Keccak256Hash([]byte("Transfer(address,address,uint256)"))

const zeroAddress = "0x0000000000000000000000000000000000000000"

// swapOutput reads how much token_out the wallet actually received from the
// swap tx: it sums Transfer(*, wallet) logs of the out-token in the receipt.
// A native (zero-address) out-token lands as WETH, so we parse the WETH
// contract's transfers instead.
func (p *Pipeline) swapOutput(ctx context.Context, order orchrepo.GetOrderForProcessingRow, txHash, walletAddr string) (*big.Int, error) {
	network := string(order.Network)
	client, ok := p.rpcClients[network]
	if !ok {
		return nil, fmt.Errorf("no rpc client for network %s", network)
	}

	outToken := order.TokenOutAddress
	if strings.EqualFold(outToken, zeroAddress) {
		weth, ok := p.cfg.Chain.WETH[network]
		if !ok || weth == "" {
			return nil, fmt.Errorf("native swap output but no WETH configured for %s", network)
		}
		outToken = weth
	}

	receipt, err := client.TransactionReceipt(ctx, common.HexToHash(txHash))
	if err != nil {
		return nil, fmt.Errorf("get swap receipt: %w", err)
	}

	tokenContract := common.HexToAddress(outToken)
	wallet := common.HexToAddress(walletAddr)
	total := new(big.Int)
	found := false
	for _, log := range receipt.Logs {
		if log.Address != tokenContract || len(log.Topics) < 3 || log.Topics[0] != transferTopic {
			continue
		}
		if common.BytesToAddress(log.Topics[2].Bytes()) != wallet {
			continue
		}
		total.Add(total, new(big.Int).SetBytes(log.Data))
		found = true
	}
	if !found {
		return nil, fmt.Errorf("no out-token transfer to wallet in swap tx %s", txHash)
	}
	return total, nil
}
