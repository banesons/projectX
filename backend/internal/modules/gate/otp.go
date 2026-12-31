package gate

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/httpx"
)

const (
	defaultStaticOTP          = "121212"
	visitorSessionTTL         = 15 * time.Minute
	otpExpiresInSeconds       = 300
)

// OTPProvider abstracts visitor mobile OTP dispatch and verification behind a swappable boundary.
type OTPProvider interface {
	Mode() string
	SendOTP(ctx context.Context, g PublicGateInfo, mobile string) error
	VerifyOTP(ctx context.Context, g PublicGateInfo, mobile, otp string) (bool, error)
}

// StaticOTPProvider verifies the deterministic dev OTP (121212) without altering core.users.is_verified.
type StaticOTPProvider struct{}

func (StaticOTPProvider) Mode() string { return "static" }

func (StaticOTPProvider) SendOTP(_ context.Context, _ PublicGateInfo, _ string) error {
	return nil
}

func (StaticOTPProvider) VerifyOTP(_ context.Context, _ PublicGateInfo, _, otp string) (bool, error) {
	cleaned := strings.TrimSpace(otp)
	return subtle.ConstantTimeCompare([]byte(cleaned), []byte(defaultStaticOTP)) == 1, nil
}

func signVisitorSessionMAC(gateID uuid.UUID, secret string, exp int64, mobileB64 string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "vst:%s:%d:%s", gateID.String(), exp, mobileB64)
	return mac.Sum(nil)[:16]
}

// SignVisitorSessionToken issues a short-lived HMAC token bound to a verified gate & mobile number.
func SignVisitorSessionToken(gateID uuid.UUID, secret, mobile string, expiresAt time.Time) string {
	exp := expiresAt.UTC().Unix()
	mobileB64 := base64.RawURLEncoding.EncodeToString([]byte(mobile))
	sig := hex.EncodeToString(signVisitorSessionMAC(gateID, secret, exp, mobileB64))
	return fmt.Sprintf("vst.%s.%d.%s.%s", gateID.String(), exp, mobileB64, sig)
}

func parseVisitorSessionToken(token string) (gateID uuid.UUID, exp int64, mobileB64, mobile string, sig []byte, err error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 5 || parts[0] != "vst" {
		return uuid.Nil, 0, "", "", nil, httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "visitor_session_token is invalid")
	}
	gateID, err = uuid.Parse(parts[1])
	if err != nil {
		return uuid.Nil, 0, "", "", nil, httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "invalid gate in visitor_session_token")
	}
	exp, err = strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return uuid.Nil, 0, "", "", nil, httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "invalid expiry in visitor_session_token")
	}
	rawMob, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(rawMob) == 0 {
		return uuid.Nil, 0, "", "", nil, httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "invalid mobile in visitor_session_token")
	}
	sig, err = hex.DecodeString(parts[4])
	if err != nil || len(sig) != 16 {
		return uuid.Nil, 0, "", "", nil, httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "invalid signature in visitor_session_token")
	}
	return gateID, exp, parts[3], string(rawMob), sig, nil
}

// VerifyVisitorSessionToken validates signature, gate binding, and TTL of visitor_session_token.
func VerifyVisitorSessionToken(secret, token string, expectedGateID uuid.UUID, now time.Time) (string, error) {
	gateID, exp, mobileB64, mobile, gotSig, err := parseVisitorSessionToken(token)
	if err != nil {
		return "", err
	}
	if gateID != expectedGateID {
		return "", httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "visitor session does not match this gate")
	}
	if now.UTC().Unix() > exp {
		return "", httpx.NewError(http.StatusUnauthorized, "expired_visitor_session", "visitor verification session expired; please re-verify OTP")
	}
	expectedSig := signVisitorSessionMAC(gateID, secret, exp, mobileB64)
	if !hmac.Equal(gotSig, expectedSig) {
		return "", httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "visitor_session_token signature is invalid")
	}
	return mobile, nil
}

