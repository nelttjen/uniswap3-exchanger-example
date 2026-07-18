package config

type ChainConfig struct {
	Api         string `mapstructure:"api"`
	V3QuoterV2  string `mapstructure:"v3_quoter_v2"`
	V3Factory   string `mapstructure:"v3_factory"`
	WethAddress string `mapstructure:"weth_address"`
}
