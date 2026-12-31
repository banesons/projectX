package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"projectx/backend/internal/httpx"
)

// ObjectStorage abstracts private bucket upload and short-lived signed URL generation.
type ObjectStorage interface {
	Configured() bool
	Upload(ctx context.Context, objectPath, contentType string, data []byte) error
	CreateSignedURL(ctx context.Context, objectPath string, expiresInSeconds int) (string, error)
}

// SupabaseStorage implements ObjectStorage against a private Supabase Storage bucket
// using SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY.
type SupabaseStorage struct {
	supabaseURL    string
	serviceRoleKey string
	bucket         string
	httpClient     *http.Client
}

// NewSupabaseStorage constructs a SupabaseStorage client. If serviceRoleKey is empty,
// Configured() returns false and upload operations fail gracefully with 503 storage_not_configured.
func NewSupabaseStorage(supabaseURL, serviceRoleKey, bucket string) *SupabaseStorage {
	return &SupabaseStorage{
		supabaseURL:    strings.TrimRight(strings.TrimSpace(supabaseURL), "/"),
		serviceRoleKey: strings.TrimSpace(serviceRoleKey),
		bucket:         strings.TrimSpace(bucket),
		httpClient:     &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *SupabaseStorage) Configured() bool {
	return s != nil && s.supabaseURL != "" && s.serviceRoleKey != "" && s.bucket != ""
}

func (s *SupabaseStorage) Upload(ctx context.Context, objectPath, contentType string, data []byte) error {
	if !s.Configured() {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_not_configured", "visitor photo storage requires SUPABASE_SERVICE_ROLE_KEY on the API server")
	}
	objectPath = strings.TrimLeft(strings.TrimSpace(objectPath), "/")
	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.supabaseURL, s.bucket, objectPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceRoleKey)
	req.Header.Set("apikey", s.serviceRoleKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "true")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "storage_upload_failed", "failed to reach Supabase Storage")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return httpx.NewError(http.StatusBadGateway, "storage_upload_failed", fmt.Sprintf("storage upload returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	return nil
}

func (s *SupabaseStorage) CreateSignedURL(ctx context.Context, objectPath string, expiresInSeconds int) (string, error) {
	if !s.Configured() {
		return "", nil
	}
	objectPath = strings.TrimLeft(strings.TrimSpace(objectPath), "/")
	if objectPath == "" {
		return "", nil
	}
	if expiresInSeconds <= 0 {
		expiresInSeconds = 900
	}

	endpoint := fmt.Sprintf("%s/storage/v1/object/sign/%s/%s", s.supabaseURL, s.bucket, objectPath)
	payload, _ := json.Marshal(map[string]int{"expiresIn": expiresInSeconds})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceRoleKey)
	req.Header.Set("apikey", s.serviceRoleKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("storage sign returned status %d", resp.StatusCode)
	}

	var parsed struct {
		SignedURL string `json:"signedURL"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	u := strings.TrimSpace(parsed.SignedURL)
	if u == "" {
		return "", nil
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u, nil
	}
	if strings.HasPrefix(u, "/storage/v1/") {
		return s.supabaseURL + u, nil
	}
	if !strings.HasPrefix(u, "/") {
		u = "/" + u
	}
	return s.supabaseURL + "/storage/v1" + u, nil
}
