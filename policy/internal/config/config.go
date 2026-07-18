package config

import (
	"fmt"
	"sync"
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

	Ed25519Seed string `mapstructure:"-"`

	Quoter struct {
		Address string `mapstructure:"-"`
	} `mapstructure:"-"`

	Policy struct {
		AllowedNetworks    []string `mapstructure:"allowed_networks"`
		MinOrderUSDC       float64  `mapstructure:"min_order_usdc"`
		MaxOrderUSDC       float64  `mapstructure:"max_order_usdc"`
		MaxSlippagePercent float64  `mapstructure:"max_slippage_percent"`
		// USDC contract per network, used to price orders in USD
		USDCAddresses map[string]string `mapstructure:"usdc_addresses"`
	} `mapstructure:"policy"`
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
