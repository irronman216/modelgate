package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		dbURL = "postgres://modelgate:modelgate_dev_password@localhost:5432/modelgate?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to connect to postgres: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "postgres unreachable: %v\n", err)
		os.Exit(1)
	}

	ks := store.NewPostgres(pool)

	switch os.Args[1] {
	case "create":
		runCreate(ctx, ks, os.Args[2:])
	case "list":
		runList(ctx, ks)
	case "revoke":
		runRevoke(ctx, ks, os.Args[2:])
	default:
		printUsage()
		os.Exit(1)
	}
}

func runCreate(ctx context.Context, ks *store.PostgresStore, args []string) {
	fs := flag.NewFlagSet("create", flag.ExitOnError)
	name := fs.String("name", "", "Key name (required)")
	rpm := fs.Int("rpm", 60, "Rate limit in requests per minute")
	daily := fs.Float64("daily", 5.0, "Daily budget in USD")
	monthly := fs.Float64("monthly", 50.0, "Monthly budget in USD")
	models := fs.String("models", "", "Comma-separated allowed models (empty = all)")
	_ = fs.Parse(args)

	if strings.TrimSpace(*name) == "" {
		fmt.Fprintln(os.Stderr, "error: -name is required")
		os.Exit(1)
	}

	var allowed []string
	for _, m := range strings.Split(*models, ",") {
		if trimmed := strings.TrimSpace(m); trimmed != "" {
			allowed = append(allowed, trimmed)
		}
	}

	rawKey, keyHash, keyPrefix, err := auth.GenerateKey()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to generate key: %v\n", err)
		os.Exit(1)
	}

	created, err := ks.CreateKey(ctx, auth.CreateKeyParams{
		ProjectID:        auth.DefaultProjectID,
		Name:             *name,
		KeyHash:          keyHash,
		KeyPrefix:        keyPrefix,
		RateLimitRPM:     *rpm,
		DailyBudgetUSD:   *daily,
		MonthlyBudgetUSD: *monthly,
		AllowedModels:    allowed,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create key: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Created ModelGate API key (save this now, it will not be shown again):")
	fmt.Printf("  ID:      %s\n", created.ID)
	fmt.Printf("  Name:    %s\n", created.Name)
	fmt.Printf("  Key:     %s\n", rawKey)
	fmt.Printf("  Limits:  %d rpm, $%.2f/day, $%.2f/month\n", created.RateLimitRPM, created.DailyBudgetUSD, created.MonthlyBudgetUSD)
	if len(created.AllowedModels) > 0 {
		fmt.Printf("  Models:  %s\n", strings.Join(created.AllowedModels, ", "))
	} else {
		fmt.Println("  Models:  all")
	}
}

func runList(ctx context.Context, ks *store.PostgresStore) {
	keys, err := ks.ListKeys(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to list keys: %v\n", err)
		os.Exit(1)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tPREFIX\tNAME\tRPM\tDAILY\tMONTHLY\tSTATUS\tMODELS")
	for _, k := range keys {
		status := "active"
		if k.RevokedAt != nil {
			status = "revoked"
		}
		models := "all"
		if len(k.AllowedModels) > 0 {
			models = strings.Join(k.AllowedModels, ",")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t$%.2f\t$%.2f\t%s\t%s\n",
			k.ID, k.KeyPrefix, k.Name, k.RateLimitRPM, k.DailyBudgetUSD, k.MonthlyBudgetUSD, status, models)
	}
	_ = w.Flush()
}

func runRevoke(ctx context.Context, ks *store.PostgresStore, args []string) {
	fs := flag.NewFlagSet("revoke", flag.ExitOnError)
	id := fs.String("id", "", "Key UUID or key_prefix to revoke (required)")
	_ = fs.Parse(args)

	if strings.TrimSpace(*id) == "" {
		fmt.Fprintln(os.Stderr, "error: -id is required")
		os.Exit(1)
	}

	if err := ks.RevokeKey(ctx, strings.TrimSpace(*id)); err != nil {
		fmt.Fprintf(os.Stderr, "failed to revoke key: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Revoked key: %s\n", *id)
}

func printUsage() {
	fmt.Println("Usage: keyctl <create|list|revoke> [flags]")
}
