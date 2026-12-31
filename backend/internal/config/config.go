package config

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
)

// Config holds runtime configuration loaded from environment variables (and optional .env).
type Config struct {
	Port                   string
	Env                    string
	SupabaseProjectRef     string
	SupabaseURL            string
	SupabasePublishableKey string
	SupabaseServiceRoleKey string
	SupabaseJWTSecret      string
	DatabaseURL            string
	DBMaxConns             int32
	DBSimpleProtocol       bool
	CORSAllowedOrigins     []string
	VAPIDPublicKey         string
	VAPIDPrivateKey        string
	VAPIDSubject           string
	GateBypassGeofence     bool
}

// Load reads optional .env files and resolves configuration from the environment.
func Load() (Config, error) {
	_ = loadDotEnv(".env")
	_ = loadDotEnv("backend/.env")
	_ = loadDotEnv("../.env")
	_ = loadDotEnv("../../.env")

	port := getenv("PORT", "8080")
	env := getenv("ENV", "development")
	originsRaw := getenv("CORS_ALLOWED_ORIGINS", "")
	if originsRaw == "" {
		originsRaw = getenv("CORS_ORIGINS", "http://localhost:5173")
	}
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" {
			origins = append(origins, o)
		}
	}

	dbMaxConns := int32(15)
	if raw := strings.TrimSpace(os.Getenv("DB_MAX_CONNS")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || n <= 0 {
			return Config{}, errors.New("DB_MAX_CONNS must be a positive integer")
		}
		dbMaxConns = int32(n)
	}

	dbSimpleProtocol := false
	if raw := strings.TrimSpace(os.Getenv("DB_SIMPLE_PROTOCOL")); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, errors.New("DB_SIMPLE_PROTOCOL must be a boolean")
		}
		dbSimpleProtocol = b
	}

	gateBypassGeofence := false
	if raw := strings.TrimSpace(os.Getenv("GATE_BYPASS_GEOFENCE")); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, errors.New("GATE_BYPASS_GEOFENCE must be a boolean")
		}
		gateBypassGeofence = b
	}

	cfg := Config{
		Port:                   port,
		Env:                    env,
		SupabaseProjectRef:     strings.TrimSpace(os.Getenv("SUPABASE_PROJECT_REF")),
		SupabaseURL:            strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabasePublishableKey: strings.TrimSpace(os.Getenv("SUPABASE_PUBLISHABLE_KEY")),
		SupabaseServiceRoleKey: strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		SupabaseJWTSecret:      strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET")),
		DatabaseURL:            strings.TrimSpace(os.Getenv("DATABASE_URL")),
		DBMaxConns:             dbMaxConns,
		DBSimpleProtocol:       dbSimpleProtocol,
		CORSAllowedOrigins:     origins,
		VAPIDPublicKey:         strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:        strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		VAPIDSubject:           getenv("VAPID_SUBJECT", "mailto:admin@projectx.local"),
		GateBypassGeofence:     gateBypassGeofence,
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if cfg.SupabaseURL == "" && cfg.SupabaseJWTSecret == "" {
		return Config{}, errors.New("either SUPABASE_URL or SUPABASE_JWT_SECRET is required")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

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
	return scanner.Err()
}
