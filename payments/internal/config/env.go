package config

import (
	"strings"

	"payments/pkg/env"
)

const (
	PostgresHostKey     = "POSTGRES_HOST"
	PostgresPortKey     = "POSTGRES_PORT"
	PostgresUserKey     = "POSTGRES_USER"
	PostgresPasswordKey = "POSTGRES_PASS"
	PostgresDBKey       = "POSTGRES_DB"
	PostgresSSLKey      = "POSTGRES_SSL_MODE"

	KafkaBrokersKey = "KAFKA_BROKERS"

	AlchemyAPIKeyKey = "ALCHEMY_API_KEY"
)

// envLoader runs after viperLoader: only secrets and external connection
// params live in env, behavior settings come from config/local.yaml
func envLoader(to *Config) {
	envStorage := env.LoaderWithSettings()

	to.Postgres.Host = envStorage.MustGetEnvAsString(PostgresHostKey)
	to.Postgres.Port = envStorage.MustGetEnvAsInt(PostgresPortKey)
	to.Postgres.User = envStorage.MustGetEnvAsString(PostgresUserKey)
	to.Postgres.Password = envStorage.MustGetEnvAsString(PostgresPasswordKey)
	to.Postgres.Database = envStorage.MustGetEnvAsString(PostgresDBKey)
	to.Postgres.SSLMode = envStorage.MustGetEnvAsString(PostgresSSLKey)

	to.Kafka.Brokers = strings.Split(envStorage.MustGetEnvAsString(KafkaBrokersKey), ",")

	alchemyKey := envStorage.MustGetEnvAsString(AlchemyAPIKeyKey)
	for network, url := range to.Scanner.RPCURLs {
		to.Scanner.RPCURLs[network] = strings.ReplaceAll(url, "{API_KEY}", alchemyKey)
	}
}
