package env

import (
	"log"
	"time"
)

type Must interface {
	Env
	MustGetEnv(key string, defaultValue ...interface{}) interface{}
	MustGetEnvAsString(key string, defaultValue ...string) string
	MustGetEnvAsInt(key string, defaultValue ...int) int
	MustGetEnvAsBool(key string, defaultValue ...bool) bool
	MustGetEnvAsFloat64(key string, defaultValue ...float64) float64
	MustGetEnvAsDuration(key string, defaultValue ...time.Duration) time.Duration
}

func (e *env) MustGetEnv(key string, defaultValue ...interface{}) interface{} {
	val, err := e.GetEnv(key, defaultValue...)
	if err != nil {
		log.Fatalf("FATAL: Failed to get key `%s` from env: %v", key, err)
	}
	return val
}

func (e *env) MustGetEnvAsString(key string, defaultValue ...string) string {
	val, err := e.GetEnvAsString(key, defaultValue...)
	if err != nil {
		log.Fatalf("FATAL: Failed to get key `%s` from env as string: %v", key, err)
	}
	return val
}

func (e *env) MustGetEnvAsInt(key string, defaultValue ...int) int {
	val, err := e.GetEnvAsInt(key, defaultValue...)
	if err != nil {
		log.Fatalf("FATAL: Failed to get key `%s` from env as int: %v", key, err)
	}
	return val
}

func (e *env) MustGetEnvAsBool(key string, defaultValue ...bool) bool {
	val, err := e.GetEnvAsBool(key, defaultValue...)
	if err != nil {
		log.Fatalf("FATAL: Failed to get key `%s` from env as bool: %v", key, err)
	}
	return val
}

func (e *env) MustGetEnvAsFloat64(key string, defaultValue ...float64) float64 {
	val, err := e.GetEnvAsFloat64(key, defaultValue...)
	if err != nil {
		log.Fatalf("FATAL: Failed to get key `%s` from env as float64: %v", key, err)
	}
	return val
}

func (e *env) MustGetEnvAsDuration(key string, defaultValue ...time.Duration) time.Duration {
	val, err := e.GetEnvAsDuration(key, defaultValue...)
	if err != nil {
		log.Fatalf("FATAL: Failed to get key `%s` from env as time.Duration: %v", key, err)
	}
	return val
}
