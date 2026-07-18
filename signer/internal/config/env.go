package config

import (
	"log"
	"strings"

	"signer/pkg/env"
)

const (
	AppPortKey = "PORT"

	CertCrtPathKey = "CERT_CRT_PATH"
	CertKeyPathKey = "CERT_KEY_PATH"
	CertPemPathKey = "CERT_PEM_PATH"

	ETHPrivateKeyKey = "ETH_PRIVATE_KEY"

	RouterAddressKey = "ROUTER_ADDRESS"
	WETHAddressKey   = "WETH_ADDRESS"

	SignerIDKey        = "SIGNER_ID"
	WalletTypeKey      = "WALLET_TYPE"
	NetworkKey         = "NETWORK"
	AllowedClientCNKey = "ALLOWED_CLIENT_CN"
	// comma-separated name=hexpubkey pairs: "policy=abc...,risk=def..."
	RequiredApproversKey = "REQUIRED_APPROVERS"
)

func parseApprovers(raw string) map[string]string {
	approvers := make(map[string]string)
	for _, pair := range strings.Split(raw, ",") {
		name, key, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || name == "" || key == "" {
			log.Fatalf("FATAL: invalid REQUIRED_APPROVERS entry %q, want name=hexpubkey", pair)
		}
		approvers[strings.TrimSpace(name)] = strings.TrimSpace(key)
	}
	return approvers
}

func envLoader(to *Config) {
	envStorage := env.LoaderWithSettings()

	to.App.Port = envStorage.MustGetEnvAsInt(AppPortKey, 50061)

	to.Certs.Crt = envStorage.MustGetEnvAsString(CertCrtPathKey)
	to.Certs.Key = envStorage.MustGetEnvAsString(CertKeyPathKey)
	to.Certs.Pem = envStorage.MustGetEnvAsString(CertPemPathKey)

	to.ETHPrivateKey = envStorage.MustGetEnvAsString(ETHPrivateKeyKey)

	// optional: without them the signer refuses swap requests but still serves transfers
	to.RouterAddress = envStorage.MustGetEnvAsString(RouterAddressKey, "")
	to.WETHAddress = envStorage.MustGetEnvAsString(WETHAddressKey, "")

	to.Signer.ID = envStorage.MustGetEnvAsString(SignerIDKey)
	to.Signer.WalletType = envStorage.MustGetEnvAsString(WalletTypeKey, "eoa")
	to.Signer.Network = envStorage.MustGetEnvAsString(NetworkKey)
	to.Signer.AllowedClientCN = envStorage.MustGetEnvAsString(AllowedClientCNKey, "orchestrator")
	to.Signer.RequiredApprovers = parseApprovers(envStorage.MustGetEnvAsString(RequiredApproversKey))
}
