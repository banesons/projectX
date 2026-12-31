package config

import "testing"

func TestLoadPoolAndCORSOptions(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "postgresql://postgres:secret@localhost:5432/postgres")
	t.Setenv("SUPABASE_URL", "https://example.supabase.co")
	t.Setenv("SUPABASE_JWT_SECRET", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("CORS_ORIGINS", "https://projectx.pages.dev/, https://app.example.com, http://localhost:5173")
	t.Setenv("DB_MAX_CONNS", "")
	t.Setenv("DB_SIMPLE_PROTOCOL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.DBMaxConns != 15 {
		t.Fatalf("expected default DBMaxConns=15, got %d", cfg.DBMaxConns)
	}
	if cfg.DBSimpleProtocol {
		t.Fatalf("expected default DBSimpleProtocol=false")
	}
	if cfg.GateBypassGeofence {
		t.Fatalf("expected default GateBypassGeofence=false")
	}
	if len(cfg.CORSAllowedOrigins) != 3 || cfg.CORSAllowedOrigins[0] != "https://projectx.pages.dev" || cfg.CORSAllowedOrigins[1] != "https://app.example.com" || cfg.CORSAllowedOrigins[2] != "http://localhost:5173" {
		t.Fatalf("unexpected CORSAllowedOrigins: %#v", cfg.CORSAllowedOrigins)
	}

	t.Setenv("DB_MAX_CONNS", "8")
	t.Setenv("DB_SIMPLE_PROTOCOL", "true")
	t.Setenv("GATE_BYPASS_GEOFENCE", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() unexpected error with overrides: %v", err)
	}
	if cfg.DBMaxConns != 8 || !cfg.DBSimpleProtocol || !cfg.GateBypassGeofence {
		t.Fatalf("expected DBMaxConns=8, DBSimpleProtocol=true, GateBypassGeofence=true, got %d / %v / %v", cfg.DBMaxConns, cfg.DBSimpleProtocol, cfg.GateBypassGeofence)
	}
}

func TestLoadRejectsInvalidPoolEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "postgresql://postgres:secret@localhost:5432/postgres")
	t.Setenv("SUPABASE_URL", "https://example.supabase.co")

	t.Setenv("DB_MAX_CONNS", "0")
	if _, err := Load(); err == nil {
		t.Fatalf("expected error for DB_MAX_CONNS=0")
	}

	t.Setenv("DB_MAX_CONNS", "10")
	t.Setenv("DB_SIMPLE_PROTOCOL", "notabool")
	if _, err := Load(); err == nil {
		t.Fatalf("expected error for invalid DB_SIMPLE_PROTOCOL")
	}
}
