package config

import (
	"fmt"
	"log"

	"github.com/spf13/viper"
	"quoter/pkg/utils/rootdir"
)

func viperLoader(c *Config) {
	v := viper.New()
	v.SetConfigType("yaml")
	v.AddConfigPath(rootdir.Path("config")) // works in local dev (full caller path)
	v.AddConfigPath("config")               // works in container: ./config relative to workdir
	v.SetConfigName("local")                // for dev env I'll simplify only local config!!
	if err := v.ReadInConfig(); err != nil {
		log.Fatal(fmt.Errorf("failed to initialize app: config read failed: %w", err))
	}

	if err := v.Unmarshal(c); err != nil {
		log.Fatal(fmt.Errorf("failed to initialize app: config unmarshal failed: %w", err))
	}
}
