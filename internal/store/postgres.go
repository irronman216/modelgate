package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/krish/modelgate/internal/auth"
)

// PostgresStore implements auth.KeyStore backed by PostgreSQL.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgres creates a new PostgresStore using an existing connection pool.
func NewPostgres(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// GetKeyByHash fetches an API key record by its SHA-256 hash.
func (s *PostgresStore) GetKeyByHash(ctx context.Context, keyHash string) (*auth.APIKey, error) {
	const query = `
		SELECT id::text, project_id::text, name, key_hash, key_prefix,
		       rate_limit_rpm, daily_budget_usd, monthly_budget_usd,
		       allowed_models, expires_at, revoked_at, created_at, last_used_at
		FROM api_keys
		WHERE key_hash = $1
	`
	var k auth.APIKey
	err := s.pool.QueryRow(ctx, query, keyHash).Scan(
		&k.ID, &k.ProjectID, &k.Name, &k.KeyHash, &k.KeyPrefix,
		&k.RateLimitRPM, &k.DailyBudgetUSD, &k.MonthlyBudgetUSD,
		&k.AllowedModels, &k.ExpiresAt, &k.RevokedAt, &k.CreatedAt, &k.LastUsedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.ErrKeyNotFound
		}
		return nil, fmt.Errorf("query api key: %w", err)
	}
	return &k, nil
}

// CreateKey inserts a new API key record and returns the stored metadata.
func (s *PostgresStore) CreateKey(ctx context.Context, params auth.CreateKeyParams) (*auth.APIKey, error) {
	projectID := params.ProjectID
	if projectID == "" {
		projectID = auth.DefaultProjectID
	}
	allowedModels := params.AllowedModels
	if allowedModels == nil {
		allowedModels = []string{}
	}

	const query = `
		INSERT INTO api_keys (
			project_id, name, key_hash, key_prefix,
			rate_limit_rpm, daily_budget_usd, monthly_budget_usd,
			allowed_models, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, project_id::text, name, key_hash, key_prefix,
		          rate_limit_rpm, daily_budget_usd, monthly_budget_usd,
		          allowed_models, expires_at, revoked_at, created_at, last_used_at
	`
	var k auth.APIKey
	err := s.pool.QueryRow(ctx, query,
		projectID, params.Name, params.KeyHash, params.KeyPrefix,
		params.RateLimitRPM, params.DailyBudgetUSD, params.MonthlyBudgetUSD,
		allowedModels, params.ExpiresAt,
	).Scan(
		&k.ID, &k.ProjectID, &k.Name, &k.KeyHash, &k.KeyPrefix,
		&k.RateLimitRPM, &k.DailyBudgetUSD, &k.MonthlyBudgetUSD,
		&k.AllowedModels, &k.ExpiresAt, &k.RevokedAt, &k.CreatedAt, &k.LastUsedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert api key: %w", err)
	}
	return &k, nil
}

// ListKeys returns all API keys ordered by creation time descending.
func (s *PostgresStore) ListKeys(ctx context.Context) ([]auth.APIKey, error) {
	const query = `
		SELECT id::text, project_id::text, name, key_hash, key_prefix,
		       rate_limit_rpm, daily_budget_usd, monthly_budget_usd,
		       allowed_models, expires_at, revoked_at, created_at, last_used_at
		FROM api_keys
		ORDER BY created_at DESC
	`
	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()

	var keys []auth.APIKey
	for rows.Next() {
		var k auth.APIKey
		if err := rows.Scan(
			&k.ID, &k.ProjectID, &k.Name, &k.KeyHash, &k.KeyPrefix,
			&k.RateLimitRPM, &k.DailyBudgetUSD, &k.MonthlyBudgetUSD,
			&k.AllowedModels, &k.ExpiresAt, &k.RevokedAt, &k.CreatedAt, &k.LastUsedAt,
		); err != nil {
			return nil, fmt.Errorf("scan api key: %w", err)
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// RevokeKey marks an API key as revoked by its UUID or key_prefix.
func (s *PostgresStore) RevokeKey(ctx context.Context, idOrPrefix string) error {
	const query = `
		UPDATE api_keys
		SET revoked_at = NOW()
		WHERE (id::text = $1 OR key_prefix = $1) AND revoked_at IS NULL
	`
	tag, err := s.pool.Exec(ctx, query, idOrPrefix)
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return auth.ErrKeyNotFound
	}
	return nil
}

// TouchLastUsed updates the last_used_at timestamp for an API key.
func (s *PostgresStore) TouchLastUsed(ctx context.Context, id string) error {
	const query = `UPDATE api_keys SET last_used_at = NOW() WHERE id::text = $1`
	_, err := s.pool.Exec(ctx, query, id)
	return err
}
