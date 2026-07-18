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
	Postgres PostgresConfig `mapstructure:"-"`

	Kafka struct {
		Brokers           []string `mapstructure:"-"`
		OrdersTopic       string   `mapstructure:"orders_topic"`
		TransactionsTopic string   `mapstructure:"transactions_topic"`
		OrderReadyTopic   string   `mapstructure:"order_ready_topic"`
		GroupID           string   `mapstructure:"group_id"`
	} `mapstructure:"kafka"`

	Payment struct {
		// company receive address per network AND wallet type: network -> {eoa,safe} -> address
		ReceiveAddresses map[string]map[string]string `mapstructure:"receive_addresses"`
	} `mapstructure:"payment"`

	Scanner struct {
		// RPC endpoint per registered network, {API_KEY} replaced with the alchemy key
		RPCURLs       map[string]string `mapstructure:"rpc_urls"`
		Interval      time.Duration     `mapstructure:"interval"`
		Confirmations uint64            `mapstructure:"confirmations"`
	} `mapstructure:"scanner"`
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
