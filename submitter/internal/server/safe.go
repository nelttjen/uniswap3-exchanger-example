package server

import (
	"context"
	"fmt"
	"math/big"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

var (
	safeNonceSelector       = ethcrypto.Keccak256([]byte("nonce()"))[:4]
	execTransactionSelector = ethcrypto.Keccak256([]byte("execTransaction(address,uint256,bytes,uint8,uint256,uint256,uint256,address,address,bytes)"))[:4]
)

func safeNonce(ctx context.Context, client *ethclient.Client, safe common.Address) (uint64, error) {
	out, err := client.CallContract(ctx, ethereum.CallMsg{To: &safe, Data: safeNonceSelector}, nil)
	if err != nil {
		return 0, fmt.Errorf("read safe nonce: %w", err)
	}
	return new(big.Int).SetBytes(out).Uint64(), nil
}

func buildExecTransaction(to common.Address, value *big.Int, data, signatures []byte) []byte {
	pad := func(b []byte) []byte { return common.LeftPadBytes(b, 32) }
	slot := func(n int64) []byte { return pad(big.NewInt(n).Bytes()) }
	zeroSlot := make([]byte, 32)

	head := make([]byte, 0, 4+10*32)
	head = append(head, execTransactionSelector...)
	head = append(head, pad(to.Bytes())...)                         // to
	head = append(head, math.U256Bytes(new(big.Int).Set(value))...) // value
	dataOffsetAt := len(head)
	head = append(head, zeroSlot...)                      // data offset (filled below)
	head = append(head, zeroSlot...)                      // operation = CALL
	head = append(head, zeroSlot...)                      // safeTxGas
	head = append(head, zeroSlot...)                      // baseGas
	head = append(head, zeroSlot...)                      // gasPrice
	head = append(head, pad(common.Address{}.Bytes())...) // gasToken = 0
	head = append(head, pad(common.Address{}.Bytes())...) // refundReceiver = 0
	sigOffsetAt := len(head)
	head = append(head, zeroSlot...) // signatures offset (filled below)

	argBase := len(head) - 4

	encodeBytes := func(b []byte) []byte {
		out := slot(int64(len(b)))
		out = append(out, b...)
		if p := (32 - len(b)%32) % 32; p > 0 {
			out = append(out, make([]byte, p)...)
		}
		return out
	}

	dataBlock := encodeBytes(data)
	copy(head[dataOffsetAt:dataOffsetAt+32], slot(int64(argBase)))
	head = append(head, dataBlock...)

	copy(head[sigOffsetAt:sigOffsetAt+32], slot(int64(argBase+len(dataBlock))))
	head = append(head, encodeBytes(signatures)...)

	return head
}

type safeSubmit struct {
	idempotencyKey string
	orderID        string
	kind           string
	network        string
	safeAddress    string
	to             string
	value          string
	dataHex        string
	signaturesHex  string
}

func (s *SubmitterGRPC) buildSafeExecTx(ctx context.Context, req safeSubmit) (*types.Transaction, error) {
	if s.executorKey == nil {
		return nil, fmt.Errorf("safe submit requested but no executor key configured")
	}
	client, ok := s.clients[req.network]
	if !ok {
		return nil, fmt.Errorf("unknown network %q", req.network)
	}

	value, ok := new(big.Int).SetString(req.value, 10)
	if !ok {
		return nil, fmt.Errorf("invalid safe value %q", req.value)
	}
	callData := buildExecTransaction(
		common.HexToAddress(req.to), value,
		common.FromHex(req.dataHex), common.FromHex(req.signaturesHex),
	)

	chainID, err := client.ChainID(ctx)
	if err != nil {
		return nil, fmt.Errorf("chain id: %w", err)
	}
	executor := ethcrypto.PubkeyToAddress(s.executorKey.PublicKey)
	nonce, err := client.PendingNonceAt(ctx, executor)
	if err != nil {
		return nil, fmt.Errorf("executor nonce: %w", err)
	}
	tip, err := client.SuggestGasTipCap(ctx)
	if err != nil {
		return nil, fmt.Errorf("gas tip: %w", err)
	}
	head, err := client.HeaderByNumber(ctx, nil)
	if err != nil || head.BaseFee == nil {
		return nil, fmt.Errorf("base fee: %w", err)
	}
	maxFee := new(big.Int).Add(new(big.Int).Mul(head.BaseFee, big.NewInt(2)), tip)

	safe := common.HexToAddress(req.safeAddress)
	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     nonce,
		GasTipCap: tip,
		GasFeeCap: maxFee,
		Gas:       s.cfg.Submitter.GasLimitSafeExec,
		To:        &safe,
		Value:     big.NewInt(0),
		Data:      callData,
	})
	return types.SignTx(tx, types.LatestSignerForChainID(chainID), s.executorKey)
}
