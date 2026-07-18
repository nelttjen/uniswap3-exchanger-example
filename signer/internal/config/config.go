package config

import (
	"sync"
)

var (
	once          sync.Once
	genesisConfig Config
)

// Signer is configured entirely via env: one image, many instances, each
// fully defined by its environment (key, network, approvers) - nothing baked
// into the image.
type Config struct {
	App struct {
		Port int
	}

	Certs struct {
		Crt string
		Key string
		Pem string
	}

	// secp256k1 private key of the wallet this signer serves (EOA mode);
	// the key IS the wallet - its derived address is pinned automatically
	ETHPrivateKey string

	// uniswap v3 router and WETH of this signer's network; the router is the
	// signer's OWN whitelist - a swap destination never comes from the request
	RouterAddress string
	WETHAddress   string

	Signer struct {
		ID         string
		WalletType string // "eoa" (safe: reserved)
		// the only network this signer's key serves: requests for others are refused
		Network string
		// zero trust: only this mTLS client CN may call Sign
		AllowedClientCN string
		// approver name -> hex Ed25519 public key; an approval from EVERY
		// entry must be present and valid, otherwise the signer refuses
		RequiredApprovers map[string]string
	}
}

func NewConfig() Config {
	var config Config

	envLoader(&config)

	return config
}

func GetConfig() Config {
	once.Do(func() {
		genesisConfig = NewConfig()
	})
	return genesisConfig
}
