package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
	"github.com/toxicbishop/lorebook/server/internal/memory"
)

const (
	// VectorDimension must match the SQL vector(1536) column definition.
	VectorDimension = 1536

	supabasePoolerSuffix = ".pooler.supabase.com"
	supabasePoolerHost   = "pooler.supabase.com"
	pgBouncerPort        = "6543"
	postgresDefaultPort  = "5432"
)

// ErrNotFound indicates that the requested record does not exist or is not visible to the caller.
var ErrNotFound = errors.New("not found")

// Store wraps a pgxpool.Pool and enforces user_id scoping on all private queries.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore creates a new Store backed by the provided connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// ShouldUseSimpleProtocol reports whether pgx should use the simple query protocol
// to stay compatible with transaction poolers such as PgBouncer / Supabase pooler :6543.
func ShouldUseSimpleProtocol(databaseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(databaseURL))
	if err != nil || u.Host == "" {
		return false
	}

	pgBouncer := strings.TrimSpace(u.Query().Get("pgbouncer"))
	if strings.EqualFold(pgBouncer, "true") || pgBouncer == "1" {
		return true
	}

	port := u.Port()
	if port == pgBouncerPort {
		return true
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if (host == supabasePoolerHost || strings.HasSuffix(host, supabasePoolerSuffix)) && port != postgresDefaultPort {
		return true
	}

	return false
}

// Open initializes a pgxpool.Pool, configures simple protocol when targeting a transaction
// pooler, registers pgvector types on each new connection, and verifies connectivity.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(strings.TrimSpace(databaseURL))
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	if ShouldUseSimpleProtocol(databaseURL) {
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	}

	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}

// ParseUUID validates a canonical hyphenated UUID string and returns it normalized to lowercase.
func ParseUUID(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 36 {
		return "", fmt.Errorf("invalid uuid %q", raw)
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", fmt.Errorf("invalid uuid %q", raw)
			}
		default:
			if !isASCIIHex(c) {
				return "", fmt.Errorf("invalid uuid %q", raw)
			}
		}
	}
	return strings.ToLower(s), nil
}

func isASCIIHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func unmarshalCharacters(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	var chars []string
	if err := json.Unmarshal(raw, &chars); err != nil {
		return nil, fmt.Errorf("decode characters json: %w", err)
	}
	return nonNilStrings(chars), nil
}

func unmarshalMemory(raw []byte) (memory.StoryMemory, error) {
	if len(raw) == 0 {
		return memory.Empty(), nil
	}
	var mem memory.StoryMemory
	if err := json.Unmarshal(raw, &mem); err != nil {
		return memory.StoryMemory{}, fmt.Errorf("decode memory json: %w", err)
	}
	return normalizeMemory(mem), nil
}

func normalizeMemory(mem memory.StoryMemory) memory.StoryMemory {
	if mem.Characters == nil {
		mem.Characters = []memory.Character{}
	}
	if mem.Locations == nil {
		mem.Locations = []memory.Location{}
	}
	if mem.Threads == nil {
		mem.Threads = []string{}
	}
	return mem
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilInts(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}
