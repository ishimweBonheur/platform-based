package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port           string
	Environment    string
	DatabaseURL    string
	RedisAddr      string
	RedisPassword  string
	KafkaBrokers   []string
	AllowedOrigins []string
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load environment file: %w", err)
	}

	port := valueOrDefault("APP_PORT", "8083")
	if err := validatePort(port); err != nil {
		return Config{}, err
	}

	databaseURL, err := required("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	parsedDatabaseURL, err := url.Parse(databaseURL)
	if err != nil || parsedDatabaseURL.Scheme != "postgres" && parsedDatabaseURL.Scheme != "postgresql" {
		return Config{}, errors.New("DATABASE_URL must be a valid PostgreSQL URL")
	}

	redisAddr, err := required("REDIS_ADDR")
	if err != nil {
		return Config{}, err
	}
	if _, _, err := net.SplitHostPort(redisAddr); err != nil {
		return Config{}, errors.New("REDIS_ADDR must be a host:port address")
	}
	redisPassword, err := required("REDIS_PASSWORD")
	if err != nil {
		return Config{}, err
	}

	rawBrokers, err := required("KAFKA_BROKERS")
	if err != nil {
		return Config{}, err
	}
	var brokers []string
	for _, broker := range strings.Split(rawBrokers, ",") {
		broker = strings.TrimSpace(broker)
		if _, _, err := net.SplitHostPort(broker); err != nil {
			return Config{}, errors.New("KAFKA_BROKERS must contain comma-separated host:port addresses")
		}
		brokers = append(brokers, broker)
	}

	origins := splitList(valueOrDefault("CORS_ALLOWED_ORIGINS", "http://localhost:5174,http://localhost:8084"))
	for _, origin := range origins {
		parsedOrigin, err := url.Parse(origin)
		if err != nil ||
			(parsedOrigin.Scheme != "http" && parsedOrigin.Scheme != "https") ||
			parsedOrigin.Host == "" ||
			parsedOrigin.User != nil ||
			parsedOrigin.Path != "" ||
			parsedOrigin.RawQuery != "" ||
			parsedOrigin.Fragment != "" {
			return Config{}, fmt.Errorf("invalid CORS origin %q", origin)
		}
	}

	return Config{
		Port:           port,
		Environment:    valueOrDefault("APP_ENV", "development"),
		DatabaseURL:    databaseURL,
		RedisAddr:      redisAddr,
		RedisPassword:  redisPassword,
		KafkaBrokers:   brokers,
		AllowedOrigins: origins,
	}, nil
}

func required(key string) (string, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return value, nil
}

func valueOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func splitList(value string) []string {
	items := strings.Split(value, ",")
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}
	return result
}

func validatePort(port string) error {
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return errors.New("APP_PORT must be a valid TCP port")
	}
	return nil
}
