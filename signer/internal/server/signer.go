package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"signer/internal/config"
	signerpb "signer/internal/proto/signer"
	"signer/pkg/approval"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const zeroAddress = "0x0000000000000000000000000000000000000000"

// keccak256("transfer(address,uint256)")[:4]
var erc20TransferSelector = []byte{0xa9, 0x05, 0x9c, 0xbb}

type SignerGRPC struct {
	signerpb.UnimplementedSignerServiceServer

	logger *zap.Logger

	signerID   string
	network    string
	walletType string
	key        *ecdsa.PrivateKey
	wallet     common.Address
	approvers  map[string]ed25519.PublicKey

	router common.Address
	weth   common.Address
}

func NewSignerGRPC(logger *zap.Logger, cfg config.Config, key *ecdsa.PrivateKey) (*SignerGRPC, error) {
	approvers := make(map[string]ed25519.PublicKey, len(cfg.Signer.RequiredApprovers))
	for name, pubHex := range cfg.Signer.RequiredApprovers {
		pub, err := hex.DecodeString(strings.TrimSpace(pubHex))
		if err != nil || len(pub) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("invalid ed25519 public key for approver %q", name)
		}
		approvers[name] = pub
	}
	if len(approvers) == 0 {
		return nil, fmt.Errorf("no required approvers configured, refusing to start")
	}

	return &SignerGRPC{
		logger:     logger,
		signerID:   cfg.Signer.ID,
		network:    cfg.Signer.Network,
		walletType: cfg.Signer.WalletType,
		key:        key,
		wallet:     ethcrypto.PubkeyToAddress(key.PublicKey),
		approvers:  approvers,
		router:     common.HexToAddress(cfg.RouterAddress),
		weth:       common.HexToAddress(cfg.WETHAddress),
	}, nil
}

func (s *SignerGRPC) Health(ctx context.Context, _ *signerpb.SignerEmpty) (*signerpb.SignerEmpty, error) {
	return &signerpb.SignerEmpty{}, nil
}

func (s *SignerGRPC) Sign(ctx context.Context, req *signerpb.SignRequest) (*signerpb.SignResponse, error) {
	if req.Payload == nil || req.Tx == nil {
		return nil, status.Error(codes.InvalidArgument, "payload and tx are required")
	}

	// 1. re-derive the payload hash from the payload fields: approvals are
	// verified against our (signer) hash, not the one the caller claims
	payloadHash, err := s.payloadHash(req.Payload)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "payload hash: %v", err)
	}

	// 2. an approval from every configured approver, signature over our hash
	if err := s.verifyApprovals(payloadHash, req.Approvals); err != nil {
		s.logger.Warn("sign refused: approvals verification failed", zap.Error(err), zap.String("orderID", req.Payload.OrderId))
		return nil, status.Errorf(codes.PermissionDenied, "approvals: %v", err)
	}

	// 3. transaction params must be consistent with the approved payload
	if err := s.verifyTxAgainstPayload(req.Tx, req.Payload); err != nil {
		s.logger.Warn("sign refused: tx does not match payload", zap.Error(err), zap.String("orderID", req.Payload.OrderId))
		return nil, status.Errorf(codes.PermissionDenied, "tx vs payload: %v", err)
	}

	// 4. build and sign, by wallet type
	switch s.walletType {
	case "safe":
		resp, err := s.signSafe(req.Tx)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "sign safe tx: %v", err)
		}
		s.logger.Info("safe tx signed",
			zap.String("orderID", req.Payload.OrderId),
			zap.String("kind", req.Tx.Kind),
			zap.String("safeTxHash", resp.TxHash),
			zap.String("owner", resp.OwnerAddress),
		)
		return resp, nil

	case "eoa":
		signedTx, err := s.buildAndSignEOA(req.Tx)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "build tx: %v", err)
		}
		raw, err := signedTx.MarshalBinary()
		if err != nil {
			return nil, status.Error(codes.Internal, "marshal signed tx")
		}
		s.logger.Info("transaction signed",
			zap.String("orderID", req.Payload.OrderId),
			zap.String("kind", req.Tx.Kind),
			zap.String("txHash", signedTx.Hash().Hex()),
			zap.Uint64("nonce", req.Tx.Nonce),
		)
		return &signerpb.SignResponse{
			SignerId: s.signerID,
			TxHash:   signedTx.Hash().Hex(),
			SignedTx: hex.EncodeToString(raw),
		}, nil

	default:
		return nil, status.Errorf(codes.Unimplemented, "unknown wallet type %q", s.walletType)
	}
}

func (s *SignerGRPC) payloadHash(p *signerpb.OrderPayload) (string, error) {
	canonical, err := approval.CanonicalJSON(approval.Order{
		OrderID:        p.OrderId,
		UserID:         p.UserId,
		Network:        p.Network,
		TokenIn:        p.TokenIn,
		TokenOut:       p.TokenOut,
		AmountIn:       p.AmountIn,
		QuoteAmount:    p.QuoteAmount,
		PaymentAmount:  p.PaymentAmount,
		PayerAddress:   p.PayerAddress,
		PaymentAddress: p.PaymentAddress,
		PaymentTxHash:  p.PaymentTxHash,
	})
	if err != nil {
		return "", err
	}
	return approval.HashHex(canonical), nil
}

func (s *SignerGRPC) verifyApprovals(payloadHash string, approvals []*signerpb.Approval) error {
	hashBytes, err := hex.DecodeString(payloadHash)
	if err != nil {
		return fmt.Errorf("decode payload hash: %w", err)
	}

	byService := make(map[string]*signerpb.Approval, len(approvals))
	for _, a := range approvals {
		byService[a.Service] = a
	}

	for name, pub := range s.approvers {
		a, ok := byService[name]
		if !ok {
			return fmt.Errorf("missing approval from %q", name)
		}
		if !a.Approved {
			return fmt.Errorf("%q did not approve", name)
		}
		if a.PayloadHash != payloadHash {
			return fmt.Errorf("%q approval is for a different payload", name)
		}
		sig, err := hex.DecodeString(a.Signature)
		if err != nil {
			return fmt.Errorf("decode %q signature: %w", name, err)
		}
		if !ed25519.Verify(pub, hashBytes, sig) {
			return fmt.Errorf("%q signature is invalid", name)
		}
	}
	return nil
}

func (s *SignerGRPC) verifyTxAgainstPayload(tx *signerpb.TxParams, p *signerpb.OrderPayload) error {
	if tx.Network != s.network {
		return fmt.Errorf("network %q is not served by this signer (%q)", tx.Network, s.network)
	}
	if p.Network != tx.Network {
		return fmt.Errorf("payload network %q != tx network %q", p.Network, tx.Network)
	}
	if s.walletType == "safe" {
		if !strings.EqualFold(tx.SafeAddress, tx.FromAddress) {
			return fmt.Errorf("safe from %q != safe_address %q", tx.FromAddress, tx.SafeAddress)
		}
	} else if !strings.EqualFold(tx.FromAddress, s.wallet.Hex()) {
		return fmt.Errorf("from %q is not this signer's wallet", tx.FromAddress)
	}

	switch tx.Kind {
	case "payout":
		if !strings.EqualFold(tx.ToAddress, p.PayerAddress) {
			return fmt.Errorf("payout recipient %q is not the payer", tx.ToAddress)
		}
		if !strings.EqualFold(tx.Token, p.TokenOut) {
			return fmt.Errorf("payout token %q is not the order's out token", tx.Token)
		}
	case "refund":
		if !strings.EqualFold(tx.ToAddress, p.PayerAddress) {
			return fmt.Errorf("refund recipient %q is not the payer", tx.ToAddress)
		}
		if !strings.EqualFold(tx.Token, p.TokenIn) {
			return fmt.Errorf("refund token %q is not the order's in token", tx.Token)
		}
	case "swap":
		// destination is always the signer's own routerm funds land on our own
		// wallet (recipient is set by the builder, not by the caller)
		if s.router == (common.Address{}) {
			return fmt.Errorf("swap is not enabled on this signer: no router configured")
		}
		if !strings.EqualFold(tx.Token, p.TokenIn) {
			return fmt.Errorf("swap input token %q is not the order's in token", tx.Token)
		}
		if !strings.EqualFold(tx.SwapTokenOut, p.TokenOut) {
			return fmt.Errorf("swap output token %q is not the order's out token", tx.SwapTokenOut)
		}
		if _, ok := new(big.Int).SetString(tx.SwapAmountOutMin, 10); !ok || tx.SwapAmountOutMin == "0" {
			return fmt.Errorf("swap requires a positive amount_out_min")
		}
	default:
		return fmt.Errorf("unknown tx kind %q", tx.Kind)
	}
	return nil
}

func (s *SignerGRPC) buildAndSignEOA(tx *signerpb.TxParams) (*types.Transaction, error) {
	chainID, ok := new(big.Int).SetString(tx.ChainId, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain id %q", tx.ChainId)
	}
	amount, ok := new(big.Int).SetString(tx.AmountRaw, 10)
	if !ok || amount.Sign() <= 0 {
		return nil, fmt.Errorf("invalid amount %q", tx.AmountRaw)
	}
	maxFee, ok := new(big.Int).SetString(tx.MaxFeePerGas, 10)
	if !ok {
		return nil, fmt.Errorf("invalid max fee %q", tx.MaxFeePerGas)
	}
	tip, ok := new(big.Int).SetString(tx.MaxPriorityFeePerGas, 10)
	if !ok {
		return nil, fmt.Errorf("invalid priority fee %q", tx.MaxPriorityFeePerGas)
	}

	var to common.Address
	var value *big.Int
	var data []byte

	switch {
	case tx.Kind == "swap":
		var err error
		to, value, data, err = s.buildSwapCall(tx, amount)
		if err != nil {
			return nil, err
		}
	case strings.EqualFold(tx.Token, zeroAddress):
		// native coin transfer
		to = common.HexToAddress(tx.ToAddress)
		value = amount
	default:
		// erc20: transfer(recipient, amount) built here
		recipient := common.HexToAddress(tx.ToAddress)
		to = common.HexToAddress(tx.Token) // erc20 is contract, not the user. So we need to call transfer on contract
		value = big.NewInt(0)
		data = make([]byte, 0, 68)
		data = append(data, erc20TransferSelector...)                      // keccak of transfer in contract
		data = append(data, common.LeftPadBytes(recipient.Bytes(), 32)...) // to
		data = append(data, common.LeftPadBytes(amount.Bytes(), 32)...)    // amount
	}

	unsigned := types.NewTx(&types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     tx.Nonce,
		GasTipCap: tip,
		GasFeeCap: maxFee,
		Gas:       tx.GasLimit,
		To:        &to,
		Value:     value,
		Data:      data,
	})

	return types.SignTx(unsigned, types.LatestSignerForChainID(chainID), s.key)
}

// uniswap3
// keccak256("exactInputSingle((address,address,uint24,address,uint256,uint256,uint160))")[:4]
var exactInputSingleSelector = []byte{0x04, 0xe4, 0x5a, 0xaf}

func (s *SignerGRPC) buildSwapCall(tx *signerpb.TxParams, amountIn *big.Int) (common.Address, *big.Int, []byte, error) {
	amountOutMin, ok := new(big.Int).SetString(tx.SwapAmountOutMin, 10)
	if !ok || amountOutMin.Sign() <= 0 {
		return common.Address{}, nil, nil, fmt.Errorf("invalid amount_out_min %q", tx.SwapAmountOutMin)
	}

	value := big.NewInt(0)
	tokenIn := common.HexToAddress(tx.Token)
	if strings.EqualFold(tx.Token, zeroAddress) {
		tokenIn = s.weth
		value = amountIn // router wraps msg.value into WETH itself (uniswap3 feat)
	}
	tokenOut := common.HexToAddress(tx.SwapTokenOut)
	if strings.EqualFold(tx.SwapTokenOut, zeroAddress) {
		tokenOut = s.weth
	}
	if tokenIn == (common.Address{}) || tokenOut == (common.Address{}) {
		return common.Address{}, nil, nil, fmt.Errorf("swap token resolves to empty address (WETH not configured?)")
	}

	recipient := s.fundsWallet(tx)

	data := make([]byte, 0, 4+7*32)
	data = append(data, exactInputSingleSelector...)                                           // uniswap3 func to swap
	data = append(data, common.LeftPadBytes(tokenIn.Bytes(), 32)...)                           // token0
	data = append(data, common.LeftPadBytes(tokenOut.Bytes(), 32)...)                          // token1
	data = append(data, common.LeftPadBytes(big.NewInt(int64(tx.SwapFeeTier)).Bytes(), 32)...) // fee tier
	data = append(data, common.LeftPadBytes(recipient.Bytes(), 32)...)                         // receiver (us)
	data = append(data, common.LeftPadBytes(amountIn.Bytes(), 32)...)                          // token0 to swap
	data = append(data, common.LeftPadBytes(amountOutMin.Bytes(), 32)...)                      // min token1 to receive (or revert)
	data = append(data, common.LeftPadBytes(big.NewInt(0).Bytes(), 32)...)                     // sqrtPriceLimitX96: none

	return s.router, value, data, nil
}

func (s *SignerGRPC) fundsWallet(tx *signerpb.TxParams) common.Address {
	if s.walletType == "safe" {
		return common.HexToAddress(tx.SafeAddress)
	}
	return s.wallet
}
