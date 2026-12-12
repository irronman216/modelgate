package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const DefaultProjectID = "00000000-0000-0000-0000-000000000001"

// ErrKeyNotFound is returned when an API key does not exist.
var ErrKeyNotFound = errors.New("api key not found")

// APIKey represents a ModelGate Mode 1 API key and its limits.
type APIKey struct {
	ID               string
	ProjectID        string
	Name             string
	KeyHash          string
	KeyPrefix        string
	RateLimitRPM     int
	DailyBudgetUSD   float64
	MonthlyBudgetUSD float64
	AllowedModels    []string
	ExpiresAt        *time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
	LastUsedAt       *time.Time
}

// IsModelAllowed checks whether the given model is permitted for this key.
// An empty AllowedModels slice permits all models.
func (k *APIKey) IsModelAllowed(model string) bool {
	if len(k.AllowedModels) == 0 {
		return true
	}
	return slices.Contains(k.AllowedModels, model)
}

// CreateKeyParams holds parameters for creating a new ModelGate API key.
type CreateKeyParams struct {
	ProjectID        string
	Name             string
	KeyHash          string
	KeyPrefix        string
	RateLimitRPM     int
	DailyBudgetUSD   float64
	MonthlyBudgetUSD float64
	AllowedModels    []string
	ExpiresAt        *time.Time
}

// KeyStore defines persistence operations for ModelGate API keys.
type KeyStore interface {
	GetKeyByHash(ctx context.Context, keyHash string) (*APIKey, error)
	CreateKey(ctx context.Context, params CreateKeyParams) (*APIKey, error)
	ListKeys(ctx context.Context) ([]APIKey, error)
	RevokeKey(ctx context.Context, idOrPrefix string) error
	TouchLastUsed(ctx context.Context, id string) error
}

type contextKey struct{}

// WithAPIKey stores the authenticated APIKey on the request context.
func WithAPIKey(ctx context.Context, key *APIKey) context.Context {
	return context.WithValue(ctx, contextKey{}, key)
}

// FromContext retrieves the authenticated APIKey from the request context.
func FromContext(ctx context.Context) (*APIKey, bool) {
	k, ok := ctx.Value(contextKey{}).(*APIKey)
	return k, ok && k != nil
}

// GenerateKey creates a new random mg_live_ key, its SHA-256 hash, and a short display prefix.
func GenerateKey() (rawKey, keyHash, keyPrefix string, err error) {
	var buf [32]byte
	if _, err = rand.Read(buf[:]); err != nil {
		return "", "", "", err
	}
	rawKey = "mg_live_" + hex.EncodeToString(buf[:])
	keyHash = HashKey(rawKey)
	keyPrefix = rawKey[:16] + "..."
	return rawKey, keyHash, keyPrefix, nil
}

// HashKey computes the SHA-256 hex digest of a raw ModelGate API key.
func HashKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

type cachedKey struct {
	key       *APIKey
	expiresAt time.Time
}

// Middleware validates Bearer mg_live_... keys against store with a short in-memory cache.
func Middleware(store KeyStore, cacheTTL time.Duration) func(http.Handler) http.Handler {
	var mu sync.RWMutex
	cache := make(map[string]cachedKey)

	lookup := func(ctx context.Context, hash string) (*APIKey, error) {
		if cacheTTL > 0 {
			mu.RLock()
			entry, ok := cache[hash]
			mu.RUnlock()
			if ok && time.Now().Before(entry.expiresAt) {
				return entry.key, nil
			}
		}

		key, err := store.GetKeyByHash(ctx, hash)
		if err != nil {
			return nil, err
		}

		if cacheTTL > 0 {
			mu.Lock()
			cache[hash] = cachedKey{key: key, expiresAt: time.Now().Add(cacheTTL)}
			mu.Unlock()
		}
		return key, nil
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if !strings.HasPrefix(authHeader, "Bearer ") {
				writeUnauthorized(w, "Missing or invalid Authorization header")
				return
			}

			rawKey := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			if !strings.HasPrefix(rawKey, "mg_live_") {
				writeUnauthorized(w, "Invalid ModelGate API key")
				return
			}

			key, err := lookup(r.Context(), HashKey(rawKey))
			if err != nil {
				writeUnauthorized(w, "Invalid API key")
				return
			}

			if key.RevokedAt != nil {
				writeUnauthorized(w, "API key has been revoked")
				return
			}
			if key.ExpiresAt != nil && time.Now().After(*key.ExpiresAt) {
				writeUnauthorized(w, "API key has expired")
				return
			}

			go func(id string) {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = store.TouchLastUsed(ctx, id)
			}(key.ID)

			next.ServeHTTP(w, r.WithContext(WithAPIKey(r.Context(), key)))
		})
	}
}

func writeUnauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{
			"message": message,
			"type":    "authentication_error",
		},
	})
}
