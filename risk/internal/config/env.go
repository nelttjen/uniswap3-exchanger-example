package config

import (
	"strings"

	"risk/pkg/env"
)

const (
	PostgresHostKey     = "POSTGRES_HOST"
	PostgresPortKey     = "POSTGRES_PORT"
	PostgresUserKey     = "POSTGRES_USER"
	PostgresPasswordKey = "POSTGRES_PASS"
	PostgresDBKey       = "POSTGRES_DB"
	PostgresSSLKey      = "POSTGRES_SSL_MODE"

	CertCrtPathKey = "CERT_CRT_PATH"
	CertKeyPathKey = "CERT_KEY_PATH"
	CertPemPathKey = "CERT_PEM_PATH"

	Ed25519SeedKey = "ED25519_SEED"

	AlchemyAPIKeyKey = "ALCHEMY_API_KEY"
)

func envLoader(to *Config) {
	envStorage := env.LoaderWithSettings()

	to.Postgres.Host = envStorage.MustGetEnvAsString(PostgresHostKey)
	to.Postgres.Port = envStorage.MustGetEnvAsInt(PostgresPortKey)
	to.Postgres.User = envStorage.MustGetEnvAsString(PostgresUserKey)
	to.Postgres.Password = envStorage.MustGetEnvAsString(PostgresPasswordKey)
	to.Postgres.Database = envStorage.MustGetEnvAsString(PostgresDBKey)
	to.Postgres.SSLMode = envStorage.MustGetEnvAsString(PostgresSSLKey)

	to.Certs.Crt = envStorage.MustGetEnvAsString(CertCrtPathKey)
	to.Certs.Key = envStorage.MustGetEnvAsString(CertKeyPathKey)
	to.Certs.Pem = envStorage.MustGetEnvAsString(CertPemPathKey)

	to.Ed25519Seed = envStorage.MustGetEnvAsString(Ed25519SeedKey)

	alchemyKey := envStorage.MustGetEnvAsString(AlchemyAPIKeyKey)
	for network, url := range to.RPCURLs {
		to.RPCURLs[network] = strings.ReplaceAll(url, "{API_KEY}", alchemyKey)
	}
}
