package config

import (
	"fmt"
	"log"

	"api/pkg/utils/rootdir"
	"github.com/spf13/viper"
)

func viperLoader(c *Config) {
	v := viper.New()
	v.SetConfigType("yaml")
	v.AddConfigPath(rootdir.Path("config")) // yea yea this is bad, but who cares?
	v.AddConfigPath("config")               // works in container: ./config relative to workdir
	v.SetConfigName("local")                // for dev env I'll simplify only local config!!
	if err := v.ReadInConfig(); err != nil {
		log.Fatal(fmt.Errorf("failed to initialize app: config read failed: %w", err))
	}

	if err := v.Unmarshal(c); err != nil {
		log.Fatal(fmt.Errorf("failed to initialize app: config unmarshal failed: %w", err))
	}
}
