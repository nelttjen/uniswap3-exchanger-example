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
		Name        string   `mapstructure:"name"`
		Port        int      `mapstructure:"port"`
		CorsOrigins []string `mapstructure:"cors_origins"`
		CorsHeaders []string `mapstructure:"cors_headers"`
	} `mapstructure:"app"`

	Postgres PostgresConfig `mapstructure:"-"`

	Services struct {
		JWT struct {
			Version        string        `mapstructure:"version"`
			Secret         string        `mapstructure:"-"`
			AuthTimeout    time.Duration `mapstructure:"auth_timeout"`
			RefreshTimeout time.Duration `mapstructure:"refresh_timeout"`
		} `mapstructure:"jwt"`
		Addresses struct {
			QuoterAddress string `mapstructure:"-"`
		} `mapstructure:"-"`
	} `mapstructure:"services"`

	Kafka struct {
		Brokers         []string `mapstructure:"-"`
		OrdersTopic     string   `mapstructure:"-"`
		OrderReadyTopic string   `mapstructure:"-"`
	} `mapstructure:"-"`

	Certs struct {
		Crt string `mapstructure:"-"`
		Key string `mapstructure:"-"`
		Pem string `mapstructure:"-"`
	} `mapstructure:"-"`

	Exchange struct {
		SlippageMax int `mapstructure:"slippage_max"`
		// how long the user has to pay after creating an order
		PaymentDeadline time.Duration `mapstructure:"payment_deadline"`
	} `mapstructure:"exchange"`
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
