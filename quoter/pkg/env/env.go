package env

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

var _ Env = &env{}

type env struct {
	envfiles []string
}

type KeyEnvError struct {
	key string
}

type TypeEnvError struct {
	value        interface{}
	expectedType string
	err          error
}

func (e *KeyEnvError) Error() string {
	return fmt.Sprintf("No such key in environment: %s, default value was not provided", e.key)
}

func (e *TypeEnvError) Error() string {
	return fmt.Sprintf("Failed to convert type to expected type %s, got value: %s. Error: %v", e.expectedType, e.value, e.err)
}

type Env interface {
	LoadEnv() error
	GetEnv(key string, defaultValue ...interface{}) (interface{}, error)
	GetEnvAsString(key string, defaultValue ...string) (string, error)
	GetEnvAsInt(key string, defaultValue ...int) (int, error)
	GetEnvAsBool(key string, defaultValue ...bool) (bool, error)
	GetEnvAsFloat64(key string, defaultValue ...float64) (float64, error)
	GetEnvAsDuration(key string, defaultValue ...time.Duration) (time.Duration, error)
}

func (e *env) LoadEnv() error {
	if e.envfiles == nil || len(e.envfiles) == 0 {
		return nil
	}

	return godotenv.Load(e.envfiles...)
}

func (e *env) GetEnv(key string, defaultValue ...interface{}) (interface{}, error) {
	val, exists := os.LookupEnv(key)

	if !exists {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` not found in env, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return "", &KeyEnvError{key: key}
	}
	return val, nil
}

func (e *env) GetEnvAsString(key string, defaultValue ...string) (string, error) {
	val, err := e.GetEnv(key)

	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` not found in env, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return "", &KeyEnvError{key: key}
	}
	conv, ok := val.(string)
	if !ok {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` is not string, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return "", &TypeEnvError{value: val, expectedType: "string", err: nil}
	}
	return conv, nil
}

func (e *env) GetEnvAsInt(key string, defaultValue ...int) (int, error) {
	val, err := e.GetEnvAsString(key)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` not found in env, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return 0, err
	}
	intVal, err := strconv.Atoi(val)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` is not int, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return 0, &TypeEnvError{value: val, expectedType: "int", err: err}
	}
	return intVal, nil
}

func (e *env) GetEnvAsBool(key string, defaultValue ...bool) (bool, error) {
	val, err := e.GetEnvAsString(key)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` not found in env, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return false, err
	}
	boolVal, err := strconv.ParseBool(val)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` is not bool, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return false, &TypeEnvError{value: val, expectedType: "bool", err: err}
	}
	return boolVal, nil
}

func (e *env) GetEnvAsFloat64(key string, defaultValue ...float64) (float64, error) {
	val, err := e.GetEnvAsString(key)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` not found in env, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return 0, err
	}
	floatVal, err := strconv.ParseFloat(val, 64)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` is not float64, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return 0, &TypeEnvError{value: val, expectedType: "float64", err: err}
	}
	return floatVal, nil
}

func (e *env) GetEnvAsDuration(key string, defaultValue ...time.Duration) (time.Duration, error) {
	val, err := e.GetEnvAsString(key)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` not found in env, using default value: %v", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return 0, err
	}
	durationVal, err := time.ParseDuration(val)
	if err != nil {
		if defaultValue != nil && len(defaultValue) > 0 {
			log.Printf("WARN: key `%s` is not time.Duration, using default value: %v\n`", key, defaultValue[0])
			return defaultValue[0], nil
		}
		return 0, &TypeEnvError{value: val, expectedType: "time.Duration", err: err}
	}
	return durationVal, nil
}

func NewEnv(files []string) Must {
	newEnv := env{
		files,
	}
	return &newEnv
}
