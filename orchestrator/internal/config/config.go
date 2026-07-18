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

// Checker is one entry of the extensible check list: adding a service is a
// config entry, the CheckService contract never changes.
type Checker struct {
	Name    string `mapstructure:"name"` // "policy" | "risk" | future
	Address string `mapstructure:"address"`
	Active  bool   `mapstructure:"active"`
}

// Wallet describes the company-side wallet the pipeline pays out from on a
// given network and which signers hold its key(s).
type Wallet struct {
	Address   string   `mapstructure:"address"`
	Type      string   `mapstructure:"type"` // "eoa" (safe: reserved)
	Signers   []string `mapstructure:"signers"`
	Threshold int      `mapstructure:"threshold"`
}

type Config struct {
	Postgres PostgresConfig `mapstructure:"-"`

	Certs struct {
		Crt string `mapstructure:"-"`
		Key string `mapstructure:"-"`
		Pem string `mapstructure:"-"`
	} `mapstructure:"-"`

	Kafka struct {
		Brokers         []string `mapstructure:"-"`
		OrderReadyTopic string   `mapstructure:"order_ready_topic"`
		GroupID         string   `mapstructure:"group_id"`
	} `mapstructure:"kafka"`

	Pipeline struct {
		CheckerTimeout      time.Duration `mapstructure:"checker_timeout"`
		ReconcileInterval   time.Duration `mapstructure:"reconcile_interval"`
		QuoteChangedTimeout time.Duration `mapstructure:"quote_changed_timeout"`
	} `mapstructure:"pipeline"`

	Checkers []Checker `mapstructure:"checkers"`

	Submitter struct {
		Address string `mapstructure:"address"`
	} `mapstructure:"submitter"`

	// network -> wallet type ("eoa"|"safe") -> wallet + its signers
	Wallets map[string]map[string]Wallet `mapstructure:"wallets"`

	Chain struct {
		// RPC endpoint per network, {API_KEY} replaced with the alchemy key;
		// used to read the actual swap output from the tx receipt
		RPCURLs map[string]string `mapstructure:"rpc_urls"`
		// WETH per network: a native (zero-address) swap output lands as WETH
		WETH map[string]string `mapstructure:"weth"`
	} `mapstructure:"chain"`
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
