package config

import (
	"sync"
)

var (
	once          sync.Once
	genesisConfig Config
)

type Config struct {
	App struct {
		Name string `mapstructure:"name"`
		Port int    `mapstructure:"port"`
	} `mapstructure:"app"`

	Services struct {
		AlchemyKey  string `mapstructure:"-"`
		BlockChains struct {
			Eth  ChainConfig `mapstructure:"eth-sepolia"`
			Base ChainConfig `mapstructure:"base-sepolia"`
		} `mapstructure:"blockchains"`
	} `mapstructure:"services"`

	Certs struct {
		Crt string `mapstructure:"-"`
		Key string `mapstructure:"-"`
		Pem string `mapstructure:"-"`
	} `mapstructure:"-"`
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
