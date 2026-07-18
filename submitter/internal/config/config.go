package config

import (
	"fmt"
	"sync"
	"time"
)

var (
	once          sync.Once
	genesisConfig Config
)

type PostgresConfig struct {
	Host     string `mapstructure:"-"`
	Port     int    `mapstructure:"-"`
	User     string `mapstructure:"-"`
	Password string `mapstructure:"-"`
	Database string `mapstructure:"-"`
	SSLMode  string `mapstructure:"-"`
}

func (c PostgresConfig) DSN(secure bool) string {
	if secure {
		return fmt.Sprintf("postgres://%s:...@%s:%d/%s?sslmode=%s", c.User, c.Host, c.Port, c.Database, c.SSLMode)
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s", c.User, c.Password, c.Host, c.Port, c.Database, c.SSLMode)
}

type Config struct {
	App struct {
		Port int `mapstructure:"port"`
	} `mapstructure:"app"`

	Postgres PostgresConfig `mapstructure:"-"`

	Certs struct {
		Crt string `mapstructure:"-"`
		Key string `mapstructure:"-"`
		Pem string `mapstructure:"-"`
	} `mapstructure:"-"`

	Submitter struct {
		// zero trust: only this mTLS client CN may call Prepare/Submit
		AllowedClientCN string `mapstructure:"allowed_client_cn"`
		// RPC endpoint per network, {API_KEY} replaced with the alchemy key
		RPCURLs map[string]string `mapstructure:"rpc_urls"`
		// receipt polling of unfinished submissions
		WatchInterval time.Duration `mapstructure:"watch_interval"`
		// gas limits for the transfer kinds the signer builds
		GasLimitNative uint64 `mapstructure:"gas_limit_native"`
		GasLimitERC20  uint64 `mapstructure:"gas_limit_erc20"`
		GasLimitSwap   uint64 `mapstructure:"gas_limit_swap"`
		// gas limit for a Safe execTransaction envelope
		GasLimitSafeExec uint64 `mapstructure:"gas_limit_safe_exec"`
	} `mapstructure:"submitter"`

	// low-privilege EOA that relays Safe execTransaction calls and pays their
	// gas; it is NOT a Safe owner, so it can only burn its own gas
	ExecutorPrivateKey string `mapstructure:"-"`
}

func NewConfig() Config {
	var config Config

	viperLoader(&config)
	envLoader(&config)

	return config
}

func GetConfig() Config {
	once.Do(func() {
		genesisConfig = NewConfig()
	})
	return genesisConfig
}
