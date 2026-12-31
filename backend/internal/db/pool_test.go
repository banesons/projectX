package db

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestBuildPoolConfigDefaultsAndPoolerDetection(t *testing.T) {
	cfg, err := BuildPoolConfig("postgresql://postgres:secret@db.example.supabase.co:5432/postgres", PoolOptions{})
	if err != nil {
		t.Fatalf("BuildPoolConfig direct: %v", err)
	}
	if cfg.MaxConns != 15 || cfg.MinConns != 2 {
		t.Fatalf("expected MaxConns=15 MinConns=2, got %d / %d", cfg.MaxConns, cfg.MinConns)
	}
	if cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeCacheStatement {
		t.Fatalf("expected default QueryExecModeCacheStatement on port 5432, got %v", cfg.ConnConfig.DefaultQueryExecMode)
	}

	// Port 6543 (Supabase transaction pooler) must switch to simple protocol automatically.
	poolerCfg, err := BuildPoolConfig("postgresql://postgres.ref:secret@aws-0-ap-south-1.pooler.supabase.com:6543/postgres", PoolOptions{
		MaxConns: 10,
	})
	if err != nil {
		t.Fatalf("BuildPoolConfig pooler: %v", err)
	}
	if poolerCfg.MaxConns != 10 {
		t.Fatalf("expected MaxConns=10, got %d", poolerCfg.MaxConns)
	}
	if poolerCfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
		t.Fatalf("expected QueryExecModeSimpleProtocol on port 6543, got %v", poolerCfg.ConnConfig.DefaultQueryExecMode)
	}

	// Explicit SimpleProtocol=true enables simple protocol even on port 5432, and MaxConns=1 clamps MinConns.
	explicitCfg, err := BuildPoolConfig("postgresql://postgres:secret@localhost:5432/postgres", PoolOptions{
		MaxConns:       1,
		SimpleProtocol: true,
	})
	if err != nil {
		t.Fatalf("BuildPoolConfig explicit: %v", err)
	}
	if explicitCfg.MinConns != 1 {
		t.Fatalf("expected MinConns=1 when MaxConns=1, got %d", explicitCfg.MinConns)
	}
	if explicitCfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
		t.Fatalf("expected QueryExecModeSimpleProtocol when SimpleProtocol=true, got %v", explicitCfg.ConnConfig.DefaultQueryExecMode)
	}
}
