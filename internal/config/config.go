package config

import (
	"bufio"
	"os"
	"strings"
)

// Config holds the runtime configuration for the ModelGate gateway, admin API, and ingestor.
type Config struct {
	Port               string
	AdminPort          string
	AdminEmail         string
	AdminPassword      string
	AdminJWTSecret     string
	GatewayURL         string
	LogLevel           string
	DatabaseURL        string
	RedisAddr          string
	KafkaBrokers       []string
	KafkaTopic         string
	KafkaDLQTopic      string
	ClickHouseURL      string
	ClickHouseDB       string
	RedactPII          bool
	AlertWebhookURL    string
	OllamaBaseURL      string
	OllamaDefaultModel string
	OpenAIAPIKey       string
	GeminiAPIKey       string
}

// Load reads configuration from .env (if present) and environment variables with sensible local defaults.
func Load() Config {
	loadDotEnv(".env")

	var brokers []string
	if raw := strings.TrimSpace(os.Getenv("KAFKA_BROKERS")); raw != "" {
		for _, b := range strings.Split(raw, ",") {
			if t := strings.TrimSpace(b); t != "" {
				brokers = append(brokers, t)
			}
		}
	}

	return Config{
		Port:               getEnv("PORT", "8080"),
		AdminPort:          getEnv("ADMIN_PORT", "8081"),
		AdminEmail:         getEnv("ADMIN_EMAIL", "admin@modelgate.local"),
		AdminPassword:      getEnv("ADMIN_PASSWORD", "admin123"),
		AdminJWTSecret:     getEnv("ADMIN_JWT_SECRET", "modelgate-dev-jwt-secret-change-me"),
		GatewayURL:         strings.TrimRight(getEnv("GATEWAY_URL", "http://localhost:8080"), "/"),
		LogLevel:           strings.ToLower(getEnv("LOG_LEVEL", "info")),
		DatabaseURL:        getEnv("DATABASE_URL", ""),
		RedisAddr:          getEnv("REDIS_ADDR", ""),
		KafkaBrokers:       brokers,
		KafkaTopic:         getEnv("KAFKA_TOPIC", "llm.requests"),
		KafkaDLQTopic:      getEnv("KAFKA_DLQ_TOPIC", "llm.requests.dlq"),
		ClickHouseURL:      strings.TrimRight(getEnv("CLICKHOUSE_URL", "http://localhost:8123"), "/"),
		ClickHouseDB:       getEnv("CLICKHOUSE_DB", "modelgate"),
		RedactPII:          strings.EqualFold(getEnv("REDACT_PII", "false"), "true"),
		AlertWebhookURL:    getEnv("ALERT_WEBHOOK_URL", ""),
		OllamaBaseURL:      strings.TrimRight(getEnv("OLLAMA_BASE_URL", "http://localhost:11434"), "/"),
		OllamaDefaultModel: getEnv("OLLAMA_DEFAULT_MODEL", "llama3.2"),
		OpenAIAPIKey:       getEnv("OPENAI_API_KEY", ""),
		GeminiAPIKey:       getEnv("GEMINI_API_KEY", ""),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
