package gate

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/httpx"
)

const dynamicBucketSeconds = int64(60)

func randomHex(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func generateSixDigitCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "482910"
	}
	return fmt.Sprintf("%06d", 100000+n.Int64())
}

func signDynamicMAC(gateID uuid.UUID, secret string, bucket int64) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%s:%d", gateID.String(), bucket)
	return mac.Sum(nil)[:16]
}

// SignDynamicGateToken produces an HMAC-SHA256 rotating gate QR token for the given bucket.
func SignDynamicGateToken(gateID uuid.UUID, secret string, bucket int64) string {
	sig := hex.EncodeToString(signDynamicMAC(gateID, secret, bucket))
	return fmt.Sprintf("dyn.%s.%d.%s", gateID.String(), bucket, sig)
}

// ComputeRotatingGatePIN derives a deterministic 4-digit PIN for the given 60s bucket.
func ComputeRotatingGatePIN(secret string, bucket int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "pin:%d", bucket)
	sum := mac.Sum(nil)
	val := binary.BigEndian.Uint32(sum[:4]) % 10000
	return fmt.Sprintf("%04d", val)
}

// VerifyRotatingGatePIN checks pin against the current and previous 60s buckets.
func VerifyRotatingGatePIN(secret, pin string, now time.Time) bool {
	pin = strings.TrimSpace(pin)
	if len(pin) != 4 {
		return false
	}
	cur := now.Unix() / dynamicBucketSeconds
	expectedCur := ComputeRotatingGatePIN(secret, cur)
	expectedPrev := ComputeRotatingGatePIN(secret, cur-1)
	return hmac.Equal([]byte(pin), []byte(expectedCur)) || hmac.Equal([]byte(pin), []byte(expectedPrev))
}

func parseDynamicGateToken(token string) (uuid.UUID, int64, []byte, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 4 || parts[0] != "dyn" {
		return uuid.Nil, 0, nil, httpx.NewError(http.StatusBadRequest, "invalid_qr_token", "malformed dynamic gate QR token")
	}
	gateID, err := uuid.Parse(parts[1])
	if err != nil {
		return uuid.Nil, 0, nil, httpx.NewError(http.StatusBadRequest, "invalid_qr_token", "invalid gate_id in QR token")
	}
	bucket, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return uuid.Nil, 0, nil, httpx.NewError(http.StatusBadRequest, "invalid_qr_token", "invalid bucket in QR token")
	}
	sig, err := hex.DecodeString(parts[3])
	if err != nil || len(sig) != 16 {
		return uuid.Nil, 0, nil, httpx.NewError(http.StatusBadRequest, "invalid_qr_token", "invalid signature in QR token")
	}
	return gateID, bucket, sig, nil
}
