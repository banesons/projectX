package middleware

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"projectx/backend/internal/httpx"
)

// TokenVerifier validates a bearer JWT and returns normalized AuthClaims.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (AuthClaims, error)
}

// UserResolver maps verified Supabase auth claims to an active core.users Principal.
type UserResolver interface {
	ResolveOrProvisionUser(ctx context.Context, claims AuthClaims) (Principal, error)
}

// SupabaseVerifier verifies Supabase JWTs using HS256 secret and/or Supabase JWKS endpoint.
type SupabaseVerifier struct {
	jwtSecret  string
	jwksURL    string
	httpClient *http.Client

	mu        sync.RWMutex
	keys      map[string]any
	fetchedAt time.Time
}

// NewSupabaseVerifier creates a SupabaseVerifier.
func NewSupabaseVerifier(supabaseURL, jwtSecret string) *SupabaseVerifier {
	var jwksURL string
	if supabaseURL != "" {
		jwksURL = strings.TrimRight(supabaseURL, "/") + "/auth/v1/.well-known/jwks.json"
	}
	return &SupabaseVerifier{
		jwtSecret:  jwtSecret,
		jwksURL:    jwksURL,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		keys:       make(map[string]any),
	}
}

type supabaseClaims struct {
	Email         string         `json:"email"`
	Phone         string         `json:"phone"`
	EmailVerified bool           `json:"email_confirmed_at,omitempty"`
	UserMetadata  map[string]any `json:"user_metadata"`
	AppMetadata   map[string]any `json:"app_metadata"`
	jwt.RegisteredClaims
}

// Verify parses and validates the JWT signature and standard claims.
func (v *SupabaseVerifier) Verify(ctx context.Context, tokenString string) (AuthClaims, error) {
	claims := &supabaseClaims{}
	parsed, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		alg := token.Method.Alg()
		if strings.HasPrefix(alg, "HS") {
			if v.jwtSecret == "" {
				return nil, errors.New("hmac secret not configured")
			}
			return []byte(v.jwtSecret), nil
		}
		if v.jwksURL == "" {
			return nil, fmt.Errorf("unsupported jwt alg %s without jwks", alg)
		}
		kid, _ := token.Header["kid"].(string)
		return v.lookupJWK(ctx, kid)
	}, jwt.WithValidMethods([]string{"HS256", "HS384", "HS512", "RS256", "ES256"}))
	if err != nil || !parsed.Valid {
		return AuthClaims{}, fmt.Errorf("invalid token: %w", err)
	}

	sub, err := uuid.Parse(claims.Subject)
	if err != nil {
		return AuthClaims{}, errors.New("invalid subject uuid in token")
	}

	name := extractMetadataString(claims.UserMetadata, "full_name", "name", "user_name")
	if name == "" {
		if claims.Email != "" {
			name = strings.Split(claims.Email, "@")[0]
		} else if claims.Phone != "" {
			name = claims.Phone
		} else {
			name = "User"
		}
	}

	verified := claims.Email != "" || claims.Phone != ""
	return AuthClaims{
		AuthUserID: sub,
		Email:      strings.TrimSpace(claims.Email),
		Phone:      strings.TrimSpace(claims.Phone),
		Name:       name,
		Verified:   verified,
	}, nil
}

func extractMetadataString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if raw, ok := m[k]; ok {
			if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func (v *SupabaseVerifier) lookupJWK(ctx context.Context, kid string) (any, error) {
	v.mu.RLock()
	key, ok := v.keys[kid]
	fresh := time.Since(v.fetchedAt) < 15*time.Minute
	v.mu.RUnlock()
	if ok && fresh {
		return key, nil
	}
	if err := v.refreshJWKS(ctx); err != nil {
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	if kid == "" && len(v.keys) == 1 {
		for _, k := range v.keys {
			return k, nil
		}
	}
	return nil, fmt.Errorf("jwk kid %q not found", kid)
}

type jwkSet struct {
	Keys []jwkEntry `json:"keys"`
}

type jwkEntry struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func (v *SupabaseVerifier) refreshJWKS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks endpoint returned status %d", resp.StatusCode)
	}
	var set jwkSet
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return err
	}
	parsed := make(map[string]any, len(set.Keys))
	for _, k := range set.Keys {
		pub, err := parseJWK(k)
		if err == nil {
			parsed[k.Kid] = pub
		}
	}
	v.mu.Lock()
	v.keys = parsed
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}

func parseJWK(k jwkEntry) (any, error) {
	switch k.Kty {
	case "EC":
		if k.Crv != "P-256" {
			return nil, fmt.Errorf("unsupported curve %s", k.Crv)
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(xb),
			Y:     new(big.Int).SetBytes(yb),
		}, nil
	case "RSA":
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		e := 0
		for _, b := range eb {
			e = e<<8 + int(b)
		}
		return &rsa.PublicKey{
			N: new(big.Int).SetBytes(nb),
			E: e,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported jwk kty %s", k.Kty)
	}
}

// Auth enforces Bearer JWT authentication and resolves the global core.users Principal.
func Auth(verifier TokenVerifier, resolver UserResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
				httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid Authorization Bearer token")
				return
			}
			token := strings.TrimSpace(authHeader[7:])
			if token == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "empty Bearer token")
				return
			}

			claims, err := verifier.Verify(r.Context(), token)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "invalid_token", "token verification failed")
				return
			}

			principal, err := resolver.ResolveOrProvisionUser(r.Context(), claims)
			if err != nil {
				httpx.HandleError(w, err)
				return
			}
			if !principal.IsActive {
				httpx.WriteError(w, http.StatusForbidden, "account_disabled", "user account is globally disabled")
				return
			}

			ctx := WithPrincipal(r.Context(), principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
