package config

import (
	"fmt"
	"log"

	"orchestrator/pkg/utils/rootdir"

	"github.com/spf13/viper"
)

func viperLoader(c *Config) {
	v := viper.New()
	v.SetConfigType("yaml")
	v.AddConfigPath(rootdir.Path("config")) // host runs: <module root>/config
	v.AddConfigPath("config")               // container runs: ./config relative to workdir
	v.SetConfigName("local")
	if err := v.ReadInConfig(); err != nil {
		log.Fatal(fmt.Errorf("failed to initialize app: config read failed: %w", err))
	}

	if err := v.Unmarshal(c); err != nil {
		log.Fatal(fmt.Errorf("failed to initialize app: config unmarshal failed: %w", err))
	}
}
