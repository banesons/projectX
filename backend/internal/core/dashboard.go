package core

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// GetWorkspaceDashboard aggregates live operational KPIs strictly for modules enabled on the active tenant.
// Gate metrics are non-PII aggregate counts only to preserve resident/visitor log privacy.
func (s *Service) GetWorkspaceDashboard(ctx context.Context, tenantID, actorID uuid.UUID) (WorkspaceDashboardResponse, error) {
	tenant, err := s.repo.GetTenantByID(ctx, tenantID)
	if err != nil {
		return WorkspaceDashboardResponse{}, err
	}

	tzName := strings.TrimSpace(tenant.Timezone)
	if tzName == "" {
		tzName = "Asia/Kolkata"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		if tzName == "Asia/Kolkata" {
			loc = time.FixedZone("IST", 5*3600+30*60)
		} else {
			loc = time.UTC
			tzName = "UTC"
		}
	}

	now := time.Now().UTC()
	nowLocal := now.In(loc)
	y, m, d := nowLocal.Date()
	dayStartLocal := time.Date(y, m, d, 0, 0, 0, 0, loc)
	fromUTC := dayStartLocal.UTC()
	toUTC := dayStartLocal.AddDate(0, 0, 1).UTC()

	mods, err := s.repo.ListTenantModules(ctx, tenantID)
	if err != nil {
		return WorkspaceDashboardResponse{}, err
	}

	enabledMap := make(map[string]bool)
	enabledList := make([]string, 0, len(mods))
	for _, mod := range mods {
		if mod.IsEnabled {
			enabledMap[mod.ModuleKey] = true
			enabledList = append(enabledList, mod.ModuleKey)
		}
	}
	sort.Strings(enabledList)

	coreSummary, err := s.repo.GetCoreDashboardSummary(ctx, tenantID, actorID, now)
	if err != nil {
		return WorkspaceDashboardResponse{}, err
	}

	resp := WorkspaceDashboardResponse{
		TenantID:       tenantID,
		Date:           nowLocal.Format("2006-01-02"),
		Timezone:       tzName,
		EnabledModules: enabledList,
		Core:           coreSummary,
	}

	if enabledMap["gate"] {
		gateSummary, err := s.repo.GetGateDashboardSummary(ctx, tenantID, actorID, fromUTC, toUTC, now)
		if err != nil {
			return WorkspaceDashboardResponse{}, err
		}
		resp.Gate = &gateSummary
	}

	if enabledMap["pos"] {
		posSummary, err := s.repo.GetPOSDashboardSummary(ctx, tenantID, actorID, fromUTC, toUTC)
		if err != nil {
			return WorkspaceDashboardResponse{}, err
		}
		resp.POS = &posSummary
	}

	return resp, nil
}
