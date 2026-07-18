package eth

import (
	"context"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"go.uber.org/zap"
	uniswap3_math "quoter/pkg/uniswap3-math"
)

type Quoter interface {
	GetQuote(ctx context.Context, tokenIn, tokenOut string, amountIn *big.Int, fee int32) (*big.Int, error)
	PriceImpact(ctx context.Context, tokenIn, tokenOut string, decimals0, decimals1 int32, amountIn, amountOut *big.Int, fee int32) (string, error)
}

type service struct {
	log            *zap.Logger
	rpcUrl         string
	key            string
	quoterAddress  string
	factoryAddress string
	wethAddress    string

	client        *ethclient.Client
	quoter        *UniswapV3QuoterV2
	factoryCaller *bind.BoundContract
}

type ServiceParams struct {
	Logger         *zap.Logger
	Url            string
	Key            string
	QuoterAddress  string
	FactoryAddress string
	WethAddress    string
}

func NewService(params ServiceParams) (Quoter, error) {
	s := &service{
		log:            params.Logger,
		rpcUrl:         strings.Replace(params.Url, "{API_KEY}", params.Key, -1),
		key:            params.Key,
		quoterAddress:  params.QuoterAddress,
		factoryAddress: params.FactoryAddress,
		wethAddress:    params.WethAddress,
	}

	eth, err := ethclient.Dial(s.rpcUrl)
	if err != nil {
		return nil, err
	}
	s.client = eth
	id, err := s.client.ChainID(context.Background()) // ping
	if err != nil {
		return nil, err
	}
	s.log.Debug("ping chain", zap.String("chain_id", id.String()), zap.String("rpc_url", params.Url))
	s.quoter, err = NewUniswapV3QuoterV2(common.HexToAddress(s.quoterAddress), s.client)
	if err != nil {
		return nil, err
	}

	s.factoryCaller = bind.NewBoundContract(common.HexToAddress(s.factoryAddress), uniswap3_math.Uniswap3FactoryABI, s.client, s.client, s.client)

	return s, nil
}
