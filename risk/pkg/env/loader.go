package env

import (
	"log"
	"os"
	"slices"
	"strings"
)

const (
	KeyFromFile = "ENV_FROM_FILE"
	KeyFiles    = "ENV_FILES"
)

func LoaderWithSettings() Must {
	files := make([]string, 0)
	if slices.Contains([]string{"1", "true", "True"}, os.Getenv(KeyFromFile)) {
		files = strings.Split(os.Getenv(KeyFiles), ",")
		if len(files) == 0 {
			files = []string{".env"}
		}
	}
	e := NewEnv(files)
	if err := e.LoadEnv(); err != nil {
		log.Fatalf("FATAL: Failed to load env: %v", err)
	}
	return e
}
