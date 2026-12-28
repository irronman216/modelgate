package cache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/krish/modelgate/internal/providers"
)

const DefaultSimilarityThreshold = 0.95

// Embedder converts prompt text into a dense vector embedding.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// SemanticCache performs similarity-based prompt caching.
type SemanticCache interface {
	Lookup(ctx context.Context, projectID, model, prompt string) (*providers.ChatResponse, bool, error)
	Store(ctx context.Context, projectID, model, prompt string, resp *providers.ChatResponse, ttl time.Duration) error
}

// OllamaEmbedder calls Ollama's /api/embeddings endpoint (e.g. nomic-embed-text).
type OllamaEmbedder struct {
	baseURL    string
	model      string
	httpClient *http.Client
}

// NewOllamaEmbedder creates an OllamaEmbedder.
func NewOllamaEmbedder(baseURL, model string) *OllamaEmbedder {
	if strings.TrimSpace(model) == "" {
		model = "nomic-embed-text"
	}
	return &OllamaEmbedder{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Embed requests an embedding vector from Ollama.
func (e *OllamaEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	body, err := json.Marshal(map[string]string{
		"model":  e.model,
		"prompt": text,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/api/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("ollama embeddings status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var out struct {
		Embedding []float32 `json:"embedding"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Embedding) == 0 {
		return nil, fmt.Errorf("empty embedding returned")
	}
	return out.Embedding, nil
}

// PostgresSemanticCache stores and queries prompt embeddings using pgvector HNSW.
type PostgresSemanticCache struct {
	pool      *pgxpool.Pool
	embedder  Embedder
	threshold float64
}

// NewPostgresSemantic creates a pgvector-backed SemanticCache.
func NewPostgresSemantic(pool *pgxpool.Pool, embedder Embedder, threshold float64) *PostgresSemanticCache {
	if threshold <= 0 || threshold > 1 {
		threshold = DefaultSimilarityThreshold
	}
	return &PostgresSemanticCache{
		pool:      pool,
		embedder:  embedder,
		threshold: threshold,
	}
}

func formatVector(vec []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%g", v)
	}
	b.WriteByte(']')
	return b.String()
}

// Lookup embeds the prompt and searches pgvector for a cached response above the similarity threshold.
func (c *PostgresSemanticCache) Lookup(ctx context.Context, projectID, model, prompt string) (*providers.ChatResponse, bool, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, false, nil
	}
	vec, err := c.embedder.Embed(ctx, prompt)
	if err != nil {
		return nil, false, err
	}

	const query = `
		SELECT id::text, response
		FROM cache_entries
		WHERE project_id::text = $1
		  AND model = $2
		  AND expires_at > NOW()
		  AND (1 - (embedding <=> $3::vector)) >= $4
		ORDER BY embedding <=> $3::vector ASC
		LIMIT 1
	`
	var id string
	var rawResp []byte
	err = c.pool.QueryRow(ctx, query, projectID, model, formatVector(vec), c.threshold).Scan(&id, &rawResp)
	if err != nil {
		return nil, false, nil
	}

	var resp providers.ChatResponse
	if err := json.Unmarshal(rawResp, &resp); err != nil {
		return nil, false, err
	}

	_, _ = c.pool.Exec(ctx, `UPDATE cache_entries SET hits = hits + 1 WHERE id::text = $1`, id)
	return &resp, true, nil
}

// Store embeds the prompt and inserts the response into pgvector.
func (c *PostgresSemanticCache) Store(ctx context.Context, projectID, model, prompt string, resp *providers.ChatResponse, ttl time.Duration) error {
	if strings.TrimSpace(prompt) == "" || resp == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	vec, err := c.embedder.Embed(ctx, prompt)
	if err != nil {
		return err
	}
	rawResp, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(prompt))
	promptHash := hex.EncodeToString(sum[:])

	var tokensSaved int
	if resp.Usage != nil {
		tokensSaved = resp.Usage.TotalTokens
	}

	const query = `
		INSERT INTO cache_entries (project_id, model, prompt_hash, embedding, response, tokens_saved, expires_at)
		VALUES ($1, $2, $3, $4::vector, $5::jsonb, $6, $7)
	`
	_, err = c.pool.Exec(ctx, query, projectID, model, promptHash, formatVector(vec), rawResp, tokensSaved, time.Now().UTC().Add(ttl))
	return err
}

type memSemanticEntry struct {
	projectID string
	model     string
	vec       []float32
	resp      *providers.ChatResponse
	expiresAt time.Time
}

// MemorySemanticCache is an in-memory cosine-similarity cache for unit tests.
type MemorySemanticCache struct {
	mu        sync.RWMutex
	embedder  Embedder
	threshold float64
	entries   []memSemanticEntry
}

// NewMemorySemantic creates an in-memory SemanticCache.
func NewMemorySemantic(embedder Embedder, threshold float64) *MemorySemanticCache {
	if threshold <= 0 || threshold > 1 {
		threshold = DefaultSimilarityThreshold
	}
	return &MemorySemanticCache{
		embedder:  embedder,
		threshold: threshold,
	}
}

// Lookup searches in-memory vectors by cosine similarity.
func (c *MemorySemanticCache) Lookup(ctx context.Context, projectID, model, prompt string) (*providers.ChatResponse, bool, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, false, nil
	}
	vec, err := c.embedder.Embed(ctx, prompt)
	if err != nil {
		return nil, false, err
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	now := time.Now()
	bestScore := -1.0
	var bestResp *providers.ChatResponse

	for _, e := range c.entries {
		if e.projectID != projectID || e.model != model || now.After(e.expiresAt) {
			continue
		}
		score := cosineSimilarity(vec, e.vec)
		if score >= c.threshold && score > bestScore {
			bestScore = score
			bestResp = e.resp
		}
	}
	if bestResp == nil {
		return nil, false, nil
	}
	return bestResp, true, nil
}

// Store embeds and caches the response in memory.
func (c *MemorySemanticCache) Store(ctx context.Context, projectID, model, prompt string, resp *providers.ChatResponse, ttl time.Duration) error {
	if strings.TrimSpace(prompt) == "" || resp == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	vec, err := c.embedder.Embed(ctx, prompt)
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.entries = append(c.entries, memSemanticEntry{
		projectID: projectID,
		model:     model,
		vec:       vec,
		resp:      resp,
		expiresAt: time.Now().Add(ttl),
	})
	c.mu.Unlock()
	return nil
}

func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		av := float64(a[i])
		bv := float64(b[i])
		dot += av * bv
		normA += av * av
		normB += bv * bv
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}
