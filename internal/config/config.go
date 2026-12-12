package config

import (
	"os"
	"strings"
)

// Config holds the runtime configuration for the ModelGate gateway.
type Config struct {
	Port               string
	LogLevel           string
	DatabaseURL        string
	RedisAddr          string
	OllamaBaseURL      string
	OllamaDefaultModel string
	OpenAIAPIKey       string
	GeminiAPIKey       string
}

// Load reads configuration from environment variables with sensible local defaults.
func Load() Config {
	return Config{
		Port:               getEnv("PORT", "8080"),
		LogLevel:           strings.ToLower(getEnv("LOG_LEVEL", "info")),
		DatabaseURL:        getEnv("DATABASE_URL", ""),
		RedisAddr:          getEnv("REDIS_ADDR", ""),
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
