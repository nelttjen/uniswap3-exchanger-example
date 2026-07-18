package server

import (
	"fmt"
	"math/big"

	signerpb "signer/internal/proto/signer"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
)

var (
	// keccak256("EIP712Domain(uint256 chainId,address verifyingContract)")
	safeDomainTypehash = ethcrypto.Keccak256([]byte("EIP712Domain(uint256 chainId,address verifyingContract)"))
	// keccak256("SafeTx(...,uint256 nonce)")
	safeTxTypehash = ethcrypto.Keccak256([]byte("SafeTx(address to,uint256 value,bytes data,uint8 operation,uint256 safeTxGas,uint256 baseGas,uint256 gasPrice,address gasToken,address refundReceiver,uint256 nonce)"))
)

func safeTxHash(safe common.Address, chainID *big.Int, to common.Address, value *big.Int, data []byte, safeNonce uint64) common.Hash {
	pad32 := func(b []byte) []byte { return common.LeftPadBytes(b, 32) }

	domainSeparator := ethcrypto.Keccak256(
		safeDomainTypehash,
		pad32(chainID.Bytes()),
		pad32(safe.Bytes()),
	)

	zero := make([]byte, 32)
	safeTxStructHash := ethcrypto.Keccak256(
		safeTxTypehash,
		pad32(to.Bytes()),         // address to
		pad32(value.Bytes()),      // value uint256
		ethcrypto.Keccak256(data), // keccak of the calldata bytes
		zero,                      // operation = 0 (CALL)
		zero,                      // safeTxGas = 0
		zero,                      // baseGas = 0
		zero,                      // gasPrice = 0
		zero,                      // gasToken = 0x0
		zero,                      // refundReceiver = 0x0
		pad32(new(big.Int).SetUint64(safeNonce).Bytes()),
	)

	// 0x19 0x01 || domainSeparator || safeTxStructHash
	return common.BytesToHash(ethcrypto.Keccak256(
		[]byte{0x19, 0x01}, domainSeparator, safeTxStructHash,
	))
}

func (s *SignerGRPC) signSafe(tx *signerpb.TxParams) (*signerpb.SignResponse, error) {
	if tx.SafeAddress == "" {
		return nil, fmt.Errorf("safe_address is required for a safe signer")
	}
	chainID, ok := new(big.Int).SetString(tx.ChainId, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain id %q", tx.ChainId)
	}

	to, value, data, err := s.buildInnerCall(tx)
	if err != nil {
		return nil, err
	}

	safe := common.HexToAddress(tx.SafeAddress)
	digest := safeTxHash(safe, chainID, to, value, data, tx.Nonce)

	// s.logger.Debug("safe tx params",
	// 	zap.String("safe", safe.Hex()),
	// 	zap.String("chainId", chainID.String()),
	// 	zap.String("to", to.Hex()),
	// 	zap.String("value", value.String()),
	// 	zap.String("data", "0x"+fmt.Sprintf("%x", data)),
	// 	zap.Uint64("safeNonce", tx.Nonce),
	// 	zap.String("safeTxHash", digest.Hex()),
	// )

	sig, err := ethcrypto.Sign(digest.Bytes(), s.key)
	if err != nil {
		return nil, fmt.Errorf("sign safe tx hash: %w", err)
	}
	sig[64] += 27

	return &signerpb.SignResponse{
		SignerId:     s.signerID,
		TxHash:       digest.Hex(),
		OwnerAddress: s.wallet.Hex(),
		Signature:    fmt.Sprintf("%x", sig),
		SafeTo:       to.Hex(),
		SafeValue:    value.String(),
		SafeData:     fmt.Sprintf("%x", data),
	}, nil
}

func (s *SignerGRPC) buildInnerCall(tx *signerpb.TxParams) (common.Address, *big.Int, []byte, error) {
	amount, ok := new(big.Int).SetString(tx.AmountRaw, 10)
	if !ok || amount.Sign() <= 0 {
		return common.Address{}, nil, nil, fmt.Errorf("invalid amount %q", tx.AmountRaw)
	}

	switch {
	case tx.Kind == "swap":
		return s.buildSwapCall(tx, amount)
	case tx.Token == "" || tx.Token == zeroAddress:
		return common.HexToAddress(tx.ToAddress), amount, nil, nil
	default:
		recipient := common.HexToAddress(tx.ToAddress)
		data := make([]byte, 0, 68)
		data = append(data, erc20TransferSelector...)                      // erc20 transfer
		data = append(data, common.LeftPadBytes(recipient.Bytes(), 32)...) // address (user)
		data = append(data, math.U256Bytes(new(big.Int).Set(amount))...)   // value
		return common.HexToAddress(tx.Token), big.NewInt(0), data, nil     // call to contract, not user
	}
}
