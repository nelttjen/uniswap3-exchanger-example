package config

import (
	"strings"

	"api/pkg/env"
)

const (
	PostgresHostKey     = "POSTGRES_HOST"
	PostgresPortKey     = "POSTGRES_PORT"
	PostgresUserKey     = "POSTGRES_USER"
	PostgresPasswordKey = "POSTGRES_PASS"
	PostgresDBKey       = "POSTGRES_DB"
	PostgresSSLKey      = "POSTGRES_SSL_MODE"

	JWTSecretKey = "JWT_SECRET"

	CertCrtPathKey = "CERT_CRT_PATH"
	CertKeyPathKey = "CERT_KEY_PATH"
	CertPemPathKey = "CERT_PEM_PATH"

	QuoterAddressKey = "QUOTER_CONNECTION_ADDRESS"

	KafkaBrokersKey         = "KAFKA_BROKERS"
	KafkaOrdersTopicKey     = "KAFKA_ORDERS_TOPIC"
	KafkaOrderReadyTopicKey = "KAFKA_ORDER_READY_TOPIC"
)

func envLoader(to *Config) {
	envStorage := env.LoaderWithSettings()

	to.Postgres.Host = envStorage.MustGetEnvAsString(PostgresHostKey)
	to.Postgres.Port = envStorage.MustGetEnvAsInt(PostgresPortKey)
	to.Postgres.User = envStorage.MustGetEnvAsString(PostgresUserKey)
	to.Postgres.Password = envStorage.MustGetEnvAsString(PostgresPasswordKey)
	to.Postgres.Database = envStorage.MustGetEnvAsString(PostgresDBKey)
	to.Postgres.SSLMode = envStorage.MustGetEnvAsString(PostgresSSLKey)

	to.Services.JWT.Secret = envStorage.MustGetEnvAsString(JWTSecretKey)
	to.Services.Addresses.QuoterAddress = envStorage.MustGetEnvAsString(QuoterAddressKey)

	to.Certs.Crt = envStorage.MustGetEnvAsString(CertCrtPathKey)
	to.Certs.Key = envStorage.MustGetEnvAsString(CertKeyPathKey)
	to.Certs.Pem = envStorage.MustGetEnvAsString(CertPemPathKey)

	to.Kafka.Brokers = strings.Split(envStorage.MustGetEnvAsString(KafkaBrokersKey), ",")
	to.Kafka.OrdersTopic = envStorage.MustGetEnvAsString(KafkaOrdersTopicKey)
	to.Kafka.OrderReadyTopic = envStorage.MustGetEnvAsString(KafkaOrderReadyTopicKey)
}
