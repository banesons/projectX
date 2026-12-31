package core

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"projectx/backend/internal/httpx"
)

func generateInviteCode() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func (s *Service) authorizeUnitRoleAction(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID uuid.UUID, targetRole string) error {
	if isTenantAdminRole(actorRole, isSuperAdmin) {
		return nil
	}
	callerUM, err := s.repo.GetUnitMembership(ctx, tenantID, unitID, actorID)
	if err != nil || !callerUM.IsActive {
		return httpx.NewError(http.StatusForbidden, "insufficient_role", "you do not have unit management privileges for this unit")
	}
	switch callerUM.Role {
	case "member_admin":
		if targetRole != "" && targetRole != "member" && targetRole != "tenant_admin" {
			return httpx.NewError(http.StatusForbidden, "delegation_restricted", "member_admin can only invite member or tenant_admin roles")
		}
		return nil
	case "tenant_admin":
		if targetRole != "" && targetRole != "tenant" {
			return httpx.NewError(http.StatusForbidden, "delegation_restricted", "tenant_admin can only invite tenant role")
		}
		return nil
	default:
		return httpx.NewError(http.StatusForbidden, "insufficient_role", "your unit role cannot manage unit invites")
	}
}

// CreateUnitInvite creates a reusable, bounded self-onboarding link for a spatial unit.
func (s *Service) CreateUnitInvite(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID uuid.UUID, req CreateUnitInviteRequest) (UnitInvite, error) {
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	if !ValidUnitRoles[req.Role] {
		return UnitInvite{}, httpx.NewError(http.StatusBadRequest, "invalid_role", "role must be one of member_admin, member, tenant_admin, tenant")
	}
	if _, err := s.repo.GetUnitByID(ctx, tenantID, unitID); err != nil {
		return UnitInvite{}, err
	}
	if err := s.authorizeUnitRoleAction(ctx, tenantID, actorID, actorRole, isSuperAdmin, unitID, req.Role); err != nil {
		return UnitInvite{}, err
	}

	maxUses := req.MaxUses
	if maxUses == 0 {
		maxUses = 1
	}
	if maxUses < 1 || maxUses > 100 {
		return UnitInvite{}, httpx.NewError(http.StatusBadRequest, "invalid_max_uses", "max_uses must be between 1 and 100")
	}
	hours := req.ExpiresInHours
	if hours == 0 {
		hours = 168 // 7 days
	}
	if hours < 1 || hours > 720 {
		return UnitInvite{}, httpx.NewError(http.StatusBadRequest, "invalid_expiry", "expires_in_hours must be between 1 and 720")
	}

	code, err := generateInviteCode()
	if err != nil {
		return UnitInvite{}, err
	}
	expiresAt := time.Now().UTC().Add(time.Duration(hours) * time.Hour)

	inv, err := s.repo.CreateUnitInvite(ctx, tenantID, unitID, actorID, req.Role, code, maxUses, expiresAt)
	if err != nil {
		return UnitInvite{}, err
	}

	payload, _ := json.Marshal(map[string]any{"unit_id": unitID, "role": req.Role, "max_uses": maxUses})
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorID, "core", "unit_invite.created", "unit_invite", &inv.InviteID, payload, nil)
	return inv, nil
}

// ListUnitInvites lists invites for a spatial unit for authorized tenant/unit admins.
func (s *Service) ListUnitInvites(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID uuid.UUID) ([]UnitInvite, error) {
	if _, err := s.repo.GetUnitByID(ctx, tenantID, unitID); err != nil {
		return nil, err
	}
	if err := s.authorizeUnitRoleAction(ctx, tenantID, actorID, actorRole, isSuperAdmin, unitID, ""); err != nil {
		return nil, err
	}
	return s.repo.ListUnitInvites(ctx, tenantID, unitID)
}

// RevokeUnitInvite disables an invite link while enforcing role delegation.
func (s *Service) RevokeUnitInvite(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, inviteID uuid.UUID) (UnitInvite, error) {
	inv, err := s.repo.GetUnitInviteByID(ctx, tenantID, inviteID)
	if err != nil {
		return UnitInvite{}, err
	}
	if err := s.authorizeUnitRoleAction(ctx, tenantID, actorID, actorRole, isSuperAdmin, inv.UnitID, inv.Role); err != nil {
		return UnitInvite{}, err
	}
	revoked, err := s.repo.RevokeUnitInvite(ctx, tenantID, inviteID)
	if err != nil {
		return UnitInvite{}, err
	}
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorID, "core", "unit_invite.revoked", "unit_invite", &inviteID, json.RawMessage(`{}`), nil)
	return revoked, nil
}

// GetPublicUnitInvite validates an invite code without authentication and returns non-PII unit metadata.
func (s *Service) GetPublicUnitInvite(ctx context.Context, code string) (PublicUnitInvite, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return PublicUnitInvite{}, httpx.NewError(http.StatusBadRequest, "missing_invite_code", "invite code is required")
	}
	rec, err := s.repo.GetUnitInvitePublicByCode(ctx, code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublicUnitInvite{}, httpx.NewError(http.StatusNotFound, "invite_not_found", "invite link is invalid or not found")
		}
		return PublicUnitInvite{}, err
	}
	if err := validatePublicInviteRecord(rec, time.Now().UTC()); err != nil {
		return PublicUnitInvite{}, err
	}
	return PublicUnitInvite{
		TenantName: rec.TenantName,
		UnitCode:   rec.UnitCode,
		BlockTower: rec.BlockTower,
		Floor:      rec.Floor,
		Role:       rec.Role,
		ExpiresAt:  rec.ExpiresAt,
	}, nil
}

func validatePublicInviteRecord(rec PublicUnitInviteRecord, now time.Time) error {
	if !rec.TenantIsActive || !rec.UnitIsActive || !rec.IsActive {
		return httpx.NewError(http.StatusGone, "invite_inactive", "this invite link has been revoked or is no longer active")
	}
	if !rec.ExpiresAt.After(now) {
		return httpx.NewError(http.StatusGone, "invite_expired", "this invite link has expired")
	}
	if rec.UsedCount >= rec.MaxUses {
		return httpx.NewError(http.StatusConflict, "invite_exhausted", "this invite link has reached its maximum uses")
	}
	return nil
}

// RedeemUnitInvite atomically consumes one invite use and grants the user tenant + unit membership.
func (s *Service) RedeemUnitInvite(ctx context.Context, userID uuid.UUID, code string) (RedeemUnitInviteResponse, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return RedeemUnitInviteResponse{}, httpx.NewError(http.StatusBadRequest, "missing_invite_code", "invite code is required")
	}
	rec, err := s.repo.GetUnitInvitePublicByCode(ctx, code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RedeemUnitInviteResponse{}, httpx.NewError(http.StatusNotFound, "invite_not_found", "invite link is invalid or not found")
		}
		return RedeemUnitInviteResponse{}, err
	}
	now := time.Now().UTC()
	if err := validatePublicInviteRecord(rec, now); err != nil {
		return RedeemUnitInviteResponse{}, err
	}

	inv, um, err := s.repo.RedeemUnitInviteAtomic(ctx, userID, code, now)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RedeemUnitInviteResponse{}, httpx.NewError(http.StatusConflict, "invite_unavailable", "invite link is expired, inactive, or already fully used")
		}
		return RedeemUnitInviteResponse{}, err
	}

	payload, _ := json.Marshal(map[string]any{"unit_id": inv.UnitID, "role": inv.Role, "invite_code": code})
	_, _ = s.repo.InsertAuditLog(ctx, &inv.TenantID, &userID, "core", "unit_invite.redeemed", "unit_invite", &inv.InviteID, payload, nil)

	return RedeemUnitInviteResponse{
		Invite:     inv,
		Membership: um,
		TenantID:   inv.TenantID,
		UnitCode:   rec.UnitCode,
	}, nil
}
