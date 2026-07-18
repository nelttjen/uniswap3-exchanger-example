package config

import (
	"quoter/pkg/env"
)

const (
	AlchemyAPIKey = "ALCHEMY_API_KEY"

	CertCrtPathKey = "CERT_CRT_PATH"
	CertKeyPathKey = "CERT_KEY_PATH"
	CertPemPathKey = "CERT_PEM_PATH"
)

func envLoader(to *Config) {
	envStorage := env.LoaderWithSettings()

	to.Services.AlchemyKey = envStorage.MustGetEnvAsString(AlchemyAPIKey)
	to.Certs.Crt = envStorage.MustGetEnvAsString(CertCrtPathKey)
	to.Certs.Key = envStorage.MustGetEnvAsString(CertKeyPathKey)
	to.Certs.Pem = envStorage.MustGetEnvAsString(CertPemPathKey)
}
