// Command safeapprove sends a one-off ERC-20 approve(spender, max) FROM a Safe,
// so a Safe-owned wallet can let the Uniswap router pull an input token. It
// reuses the project's Safe primitives: owner keys sign the SafeTxHash, the
// executor key relays execTransaction and pays gas.
//
// Usage (eth Safe approving the router for FUSDC):
//
//	go run ./scripts/safeapprove \
//	  -rpc https://eth-sepolia.g.alchemy.com/v2/KEY \
//	  -safe 0xbC0822... \
//	  -token 0x95dff03a... \
//	  -spender 0x3bFA4769... \
//	  -owners <ownerKeyHex>,<ownerKeyHex> \
//	  -executor <executorKeyHex>
package main

import (
	"context"
	"flag"
	"log"
	"math/big"
	"sort"
	"strings"
	"time"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

var (
	safeTxTypehash = ethcrypto.Keccak256([]byte("SafeTx(address to,uint256 value,bytes data,uint8 operation,uint256 safeTxGas,uint256 baseGas,uint256 gasPrice,address gasToken,address refundReceiver,uint256 nonce)"))
	domainTypehash = ethcrypto.Keccak256([]byte("EIP712Domain(uint256 chainId,address verifyingContract)"))
	approveSel     = ethcrypto.Keccak256([]byte("approve(address,uint256)"))[:4]
	nonceSel       = ethcrypto.Keccak256([]byte("nonce()"))[:4]
	execSel        = ethcrypto.Keccak256([]byte("execTransaction(address,uint256,bytes,uint8,uint256,uint256,uint256,address,address,bytes)"))[:4]
)

func pad(b []byte) []byte { return common.LeftPadBytes(b, 32) }

func main() {
	rpc := flag.String("rpc", "", "RPC URL")
	safeHex := flag.String("safe", "", "Safe contract address")
	tokenHex := flag.String("token", "", "ERC-20 token to approve")
	spenderHex := flag.String("spender", "", "spender (uniswap router)")
	ownersCSV := flag.String("owners", "", "comma-separated owner private key hexes (>= threshold)")
	executorHex := flag.String("executor", "", "executor private key hex")
	flag.Parse()

	client, err := ethclient.Dial(*rpc)
	must(err)
	ctx := context.Background()

	safe := common.HexToAddress(*safeHex)
	token := common.HexToAddress(*tokenHex)
	spender := common.HexToAddress(*spenderHex)
	chainID, err := client.ChainID(ctx)
	must(err)

	// inner call: token.approve(spender, uint256 max)
	maxUint := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
	inner := append([]byte{}, approveSel...)
	inner = append(inner, pad(spender.Bytes())...)
	inner = append(inner, math.U256Bytes(new(big.Int).Set(maxUint))...)

	safeNonce := readSafeNonce(ctx, client, safe)
	digest := safeTxHash(safe, chainID, token, big.NewInt(0), inner, safeNonce)
	log.Printf("safeTxHash: %s (nonce %d)", digest.Hex(), safeNonce)

	// owner signatures, sorted by recovered owner address ascending
	type sig struct {
		owner common.Address
		bytes []byte
	}
	var sigs []sig
	for _, kh := range strings.Split(*ownersCSV, ",") {
		key, err := ethcrypto.HexToECDSA(strings.TrimSpace(strings.TrimPrefix(kh, "0x")))
		must(err)
		s, err := ethcrypto.Sign(digest.Bytes(), key)
		must(err)
		s[64] += 27
		sigs = append(sigs, sig{owner: ethcrypto.PubkeyToAddress(key.PublicKey), bytes: s})
	}
	sort.Slice(sigs, func(i, j int) bool {
		return strings.ToLower(sigs[i].owner.Hex()) < strings.ToLower(sigs[j].owner.Hex())
	})
	var packed []byte
	for _, s := range sigs {
		packed = append(packed, s.bytes...)
		log.Printf("owner signature: %s", s.owner.Hex())
	}

	// build + send execTransaction from the executor
	callData := buildExec(token, big.NewInt(0), inner, packed)
	execKey, err := ethcrypto.HexToECDSA(strings.TrimSpace(strings.TrimPrefix(*executorHex, "0x")))
	must(err)
	executor := ethcrypto.PubkeyToAddress(execKey.PublicKey)

	nonce, err := client.PendingNonceAt(ctx, executor)
	must(err)
	tip, err := client.SuggestGasTipCap(ctx)
	must(err)
	head, err := client.HeaderByNumber(ctx, nil)
	must(err)
	maxFee := new(big.Int).Add(new(big.Int).Mul(head.BaseFee, big.NewInt(2)), tip)

	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID: chainID, Nonce: nonce, GasTipCap: tip, GasFeeCap: maxFee,
		Gas: 120000, To: &safe, Value: big.NewInt(0), Data: callData,
	})
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(chainID), execKey)
	must(err)
	must(client.SendTransaction(ctx, signed))
	log.Printf("execTransaction sent: %s (executor %s)", signed.Hash().Hex(), executor.Hex())

	for i := 0; i < 60; i++ {
		r, err := client.TransactionReceipt(ctx, signed.Hash())
		if err == nil {
			if r.Status == 1 {
				log.Printf("APPROVE CONFIRMED in block %d", r.BlockNumber.Uint64())
			} else {
				log.Printf("execTransaction REVERTED (status 0) - check owners/threshold/balance")
			}
			return
		}
		time.Sleep(2 * time.Second)
	}
	log.Printf("timed out waiting for receipt; check %s", signed.Hash().Hex())
}

func readSafeNonce(ctx context.Context, client *ethclient.Client, safe common.Address) uint64 {
	out, err := client.CallContract(ctx, ethereum.CallMsg{To: &safe, Data: nonceSel}, nil)
	must(err)
	return new(big.Int).SetBytes(out).Uint64()
}

func safeTxHash(safe common.Address, chainID *big.Int, to common.Address, value *big.Int, data []byte, nonce uint64) common.Hash {
	dom := ethcrypto.Keccak256(domainTypehash, pad(chainID.Bytes()), pad(safe.Bytes()))
	z := make([]byte, 32)
	st := ethcrypto.Keccak256(safeTxTypehash, pad(to.Bytes()), pad(value.Bytes()), ethcrypto.Keccak256(data),
		z, z, z, z, z, z, pad(new(big.Int).SetUint64(nonce).Bytes()))
	return common.BytesToHash(ethcrypto.Keccak256([]byte{0x19, 0x01}, dom, st))
}

func buildExec(to common.Address, value *big.Int, data, signatures []byte) []byte {
	slot := func(n int64) []byte { return pad(big.NewInt(n).Bytes()) }
	z := make([]byte, 32)
	head := append([]byte{}, execSel...)
	head = append(head, pad(to.Bytes())...)
	head = append(head, math.U256Bytes(new(big.Int).Set(value))...)
	dataOff := len(head)
	head = append(head, z...) // data offset
	for i := 0; i < 6; i++ {
		head = append(head, z...) // op, safeTxGas, baseGas, gasPrice, gasToken, refundReceiver
	}
	sigOff := len(head)
	head = append(head, z...) // signatures offset
	base := len(head) - 4
	enc := func(b []byte) []byte {
		out := slot(int64(len(b)))
		out = append(out, b...)
		if p := (32 - len(b)%32) % 32; p > 0 {
			out = append(out, make([]byte, p)...)
		}
		return out
	}
	db := enc(data)
	copy(head[dataOff:dataOff+32], slot(int64(base)))
	head = append(head, db...)
	copy(head[sigOff:sigOff+32], slot(int64(base+len(db))))
	head = append(head, enc(signatures)...)
	return head
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
