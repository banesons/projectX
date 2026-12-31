package gate

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"projectx/backend/internal/db"
	"projectx/backend/internal/db/sqlc"
)

// Repository defines persistence for the gate vertical.
type Repository interface {
	CreateSite(ctx context.Context, tenantID, actorID uuid.UUID, req CreateSiteRequest) (Site, error)
	UpdateSite(ctx context.Context, tenantID, actorID, siteID uuid.UUID, req UpdateSiteRequest) (Site, error)
	GetSite(ctx context.Context, tenantID, siteID uuid.UUID) (Site, error)
	ListSites(ctx context.Context, tenantID, actorID uuid.UUID) ([]Site, error)

	CreateGate(ctx context.Context, tenantID, actorID uuid.UUID, req CreateGateRequest, staticToken, qrSecret string) (Gate, error)
	GetGate(ctx context.Context, tenantID, gateID uuid.UUID) (Gate, error)
	GetGateByIDPublic(ctx context.Context, gateID uuid.UUID) (PublicGateInfo, error)
	GetGateByStaticTokenPublic(ctx context.Context, staticToken string) (PublicGateInfo, error)
	ListGatesBySite(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]Gate, error)

	CreateDestination(ctx context.Context, tenantID, actorID uuid.UUID, req CreateDestinationRequest) (Destination, error)
	GetDestination(ctx context.Context, tenantID, destinationID uuid.UUID) (Destination, error)
	ListDestinationsBySite(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]Destination, error)

	CreatePassWithEvent(ctx context.Context, tenantID, actorID uuid.UUID, p Pass, eventType string, notes *string) (Pass, error)
	CreatePassWithUnitsAndEvent(ctx context.Context, tenantID, actorID uuid.UUID, p Pass, unitIDs []uuid.UUID, notifyOnEntry bool, eventType string, notes *string) (Pass, error)
	GetPassByID(ctx context.Context, tenantID, passID uuid.UUID) (Pass, error)
	GetPassByIDPublic(ctx context.Context, passID uuid.UUID) (Pass, error)
	GetPassByCode(ctx context.Context, tenantID uuid.UUID, passCode string) (Pass, error)
	GetPassBySiteCode(ctx context.Context, tenantID, siteID uuid.UUID, passCode string) (Pass, error)
	GetPublicPassByID(ctx context.Context, passID uuid.UUID) (PublicPass, error)
	ListPasses(ctx context.Context, tenantID, actorID uuid.UUID, siteID *uuid.UUID, status, entryMode *string, unitID *uuid.UUID, limit, offset int32) ([]Pass, error)
	UpdatePassDecisionWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, status, eventType string, notes *string, meta json.RawMessage, now time.Time) (Pass, error)
	AtomicDecidePassWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, status, eventType string, notes *string, meta json.RawMessage, now time.Time) (Pass, error)
	MarkPassTimedOutWithEvent(ctx context.Context, tenantID, passID uuid.UUID, now time.Time) (Pass, error)
	UpdatePassCheckInWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, gateID *uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error)
	UpdatePassCheckOutWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, gateID *uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error)
	UpdatePassVisitorPhoto(ctx context.Context, tenantID, actorID, passID uuid.UUID, photoPath string) (Pass, error)
	SetPassUnits(ctx context.Context, tenantID, actorID, passID uuid.UUID, unitIDs []uuid.UUID, notifyOnEntry bool) ([]PassUnit, error)
	ListPassUnits(ctx context.Context, tenantID, passID uuid.UUID) ([]PassUnit, error)
	ListGateEvents(ctx context.Context, tenantID, actorID uuid.UUID, siteID, passID *uuid.UUID, limit, offset int32) ([]GateEvent, error)
	ListPassesBySiteWithUnitCode(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]SitePassSummaryItem, error)
	ListGateEventsBySiteSince(ctx context.Context, tenantID, actorID, siteID uuid.UUID, since time.Time) ([]GateEvent, error)

	// Geofence & Midnight Auto-Checkout
	UpdatePassGeofencePing(ctx context.Context, passID uuid.UUID, strikes int, now time.Time) (Pass, error)
	AutoCheckOutPassGeofenceWithEvent(ctx context.Context, passID uuid.UUID, strikes int, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error)
	ListCheckedInPassesWithSiteTZ(ctx context.Context) ([]CheckedInPassWithSiteTZ, error)
	AutoCheckOutPassMidnightWithEvent(ctx context.Context, tenantID, passID uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error)

	// Admin Visitor Data Export Requests
	CreateDataExportRequest(ctx context.Context, tenantID, userID uuid.UUID, fromDate, toDate time.Time, unitID *uuid.UUID, reason string) (DataExportRequest, error)
	ListDataExportRequestsByTenant(ctx context.Context, tenantID, actorID uuid.UUID, limit, offset int32) ([]DataExportRequest, error)
	ListAllDataExportRequests(ctx context.Context, superUserID uuid.UUID, status *string, limit, offset int32) ([]DataExportRequest, error)
	GetDataExportRequestByID(ctx context.Context, superUserID, requestID uuid.UUID) (DataExportRequest, error)
	DecideDataExportRequest(ctx context.Context, superUserID, requestID uuid.UUID, status string, notes *string, now time.Time) (DataExportRequest, error)
	MarkDataExportRequestFulfilled(ctx context.Context, superUserID, requestID uuid.UUID, now time.Time) (DataExportRequest, error)
	ListPassesForExport(ctx context.Context, superUserID, tenantID uuid.UUID, startUTC, endUTC time.Time, unitID *uuid.UUID) ([]ExportPassRow, error)
}

// PostgresRepository implements Repository using pgx + sqlc with tenant RLS transactions.
type PostgresRepository struct {
	store *db.Store
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(store *db.Store) *PostgresRepository {
	return &PostgresRepository{store: store}
}

func pgInt4FromPtr(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*v), Valid: true}
}

func intPtrFromPg(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func pgFloat8FromPtr(v *float64) pgtype.Float8 {
	if v == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *v, Valid: true}
}

func float8PtrFromPg(v pgtype.Float8) *float64 {
	if !v.Valid {
		return nil
	}
	n := v.Float64
	return &n
}

func mapSiteFields(
	siteID, tenantID uuid.UUID,
	name, code string,
	address pgtype.Text,
	timezone string,
	latitude, longitude pgtype.Float8,
	geofenceRadiusM int32,
	isActive bool,
	metadata json.RawMessage,
	createdAt, updatedAt time.Time,
) Site {
	return Site{
		SiteID:          siteID,
		TenantID:        tenantID,
		Name:            name,
		Code:            code,
		Address:         db.PtrFromText(address),
		Timezone:        timezone,
		Latitude:        float8PtrFromPg(latitude),
		Longitude:       float8PtrFromPg(longitude),
		GeofenceRadiusM: int(geofenceRadiusM),
		IsActive:        isActive,
		Metadata:        db.JSONBytes(metadata),
		CreatedAt:       createdAt,
		UpdatedAt:       updatedAt,
	}
}

func mapGate(g sqlc.GateGate) Gate {
	return Gate{
		GateID:            g.GateID,
		TenantID:          g.TenantID,
		SiteID:            g.SiteID,
		Name:              g.Name,
		Code:              g.Code,
		GateType:          g.GateType,
		QRMode:            g.QrMode,
		StaticQRToken:     db.StrFromText(g.StaticQrToken),
		StaticRequiresPIN: g.StaticRequiresPin,
		QRSecret:          g.QrSecret,
		IsActive:          g.IsActive,
		Metadata:          db.JSONBytes(g.Metadata),
		CreatedAt:         g.CreatedAt,
		UpdatedAt:         g.UpdatedAt,
	}
}

func mapPassFields(
	passID, tenantID, siteID uuid.UUID,
	destID, unitID, gateID *uuid.UUID,
	pollToken pgtype.Text,
	visitorUserID uuid.UUID,
	hostUserID *uuid.UUID,
	visitorName string,
	visitorMobile pgtype.Text,
	passCode, passType, entryMode, status string,
	purpose, vehicleNumber pgtype.Text,
	validFrom, validUntil time.Time,
	maxUses pgtype.Int4,
	usedCount int32,
	approvalExpiresAt *time.Time,
	schedule json.RawMessage,
	approvedBy *uuid.UUID,
	approvedAt, checkedInAt, checkedOutAt *time.Time,
	checkoutReason pgtype.Text,
	lastLocationAt *time.Time,
	outsideGeofenceStrikes int32,
	metadata json.RawMessage,
	createdBy *uuid.UUID,
	createdAt, updatedAt time.Time,
	visitorPhotoPath pgtype.Text,
) Pass {
	return Pass{
		PassID:                 passID,
		TenantID:               tenantID,
		SiteID:                 siteID,
		DestinationID:          destID,
		UnitID:                 unitID,
		GateID:                 gateID,
		PollToken:              db.PtrFromText(pollToken),
		VisitorUserID:          visitorUserID,
		HostUserID:             hostUserID,
		VisitorName:            visitorName,
		VisitorMobile:          db.PtrFromText(visitorMobile),
		PassCode:               passCode,
		PassType:               passType,
		EntryMode:              entryMode,
		Status:                 status,
		Purpose:                db.PtrFromText(purpose),
		VehicleNumber:          db.PtrFromText(vehicleNumber),
		ValidFrom:              validFrom,
		ValidUntil:             validUntil,
		MaxUses:                intPtrFromPg(maxUses),
		UsedCount:              int(usedCount),
		ApprovalExpiresAt:      approvalExpiresAt,
		Schedule:               db.JSONBytes(schedule),
		ApprovedBy:             approvedBy,
		ApprovedAt:             approvedAt,
		CheckedInAt:            checkedInAt,
		CheckedOutAt:           checkedOutAt,
		CheckoutReason:         db.PtrFromText(checkoutReason),
		LastLocationAt:         lastLocationAt,
		OutsideGeofenceStrikes: int(outsideGeofenceStrikes),
		VisitorPhotoPath:       db.PtrFromText(visitorPhotoPath),
		Metadata:               db.JSONBytes(metadata),
		CreatedBy:              createdBy,
		CreatedAt:              createdAt,
		UpdatedAt:              updatedAt,
	}
}

func mapGateEvent(e sqlc.GateGateEvent) GateEvent {
	return GateEvent{
		EventID:          e.EventID,
		TenantID:         e.TenantID,
		SiteID:           e.SiteID,
		GateID:           e.GateID,
		PassID:           e.PassID,
		DestinationID:    e.DestinationID,
		VisitorUserID:    e.VisitorUserID,
		GuardUserID:      e.GuardUserID,
		VisitorName:      e.VisitorName,
		VisitorMobile:    db.PtrFromText(e.VisitorMobile),
		EventType:        e.EventType,
		Notes:            db.PtrFromText(e.Notes),
		VisitorPhotoPath: db.PtrFromText(e.VisitorPhotoPath),
		Metadata:         db.JSONBytes(e.Metadata),
		OccurredAt:       e.OccurredAt,
		CreatedAt:        e.CreatedAt,
	}
}

func (r *PostgresRepository) CreateSite(ctx context.Context, tenantID, actorID uuid.UUID, req CreateSiteRequest) (Site, error) {
	var out Site
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		s, err := q.CreateSite(ctx, sqlc.CreateSiteParams{
			TenantID:        tenantID,
			Name:            req.Name,
			Code:            req.Code,
			Address:         db.TextPtr(req.Address),
			Column5:         req.Timezone,
			Column6:         db.JSONBytes(req.Metadata),
			Latitude:        pgFloat8FromPtr(req.Latitude),
			Longitude:       pgFloat8FromPtr(req.Longitude),
			GeofenceRadiusM: int32(req.GeofenceRadiusM),
		})
		if err != nil {
			return err
		}
		out = mapSiteFields(s.SiteID, s.TenantID, s.Name, s.Code, s.Address, s.Timezone, s.Latitude, s.Longitude, s.GeofenceRadiusM, s.IsActive, s.Metadata, s.CreatedAt, s.UpdatedAt)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdateSite(ctx context.Context, tenantID, actorID, siteID uuid.UUID, req UpdateSiteRequest) (Site, error) {
	var out Site
	var radius pgtype.Int4
	if req.GeofenceRadiusM != nil {
		radius = pgtype.Int4{Int32: int32(*req.GeofenceRadiusM), Valid: true}
	}
	var active pgtype.Bool
	if req.IsActive != nil {
		active = pgtype.Bool{Bool: *req.IsActive, Valid: true}
	}
	setCoords := req.ClearLocation || (req.Latitude != nil && req.Longitude != nil)
	lat := pgFloat8FromPtr(req.Latitude)
	lng := pgFloat8FromPtr(req.Longitude)
	if req.ClearLocation {
		lat = pgtype.Float8{}
		lng = pgtype.Float8{}
	}
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		s, err := q.UpdateSite(ctx, sqlc.UpdateSiteParams{
			TenantID:        tenantID,
			SiteID:          siteID,
			Name:            req.Name,
			Address:         db.TextPtr(req.Address),
			Timezone:        req.Timezone,
			SetCoordinates:  setCoords,
			Latitude:        lat,
			Longitude:       lng,
			GeofenceRadiusM: radius.Int32,
			IsActive:        active,
		})
		if err != nil {
			return err
		}
		out = mapSiteFields(s.SiteID, s.TenantID, s.Name, s.Code, s.Address, s.Timezone, s.Latitude, s.Longitude, s.GeofenceRadiusM, s.IsActive, s.Metadata, s.CreatedAt, s.UpdatedAt)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetSite(ctx context.Context, tenantID, siteID uuid.UUID) (Site, error) {
	s, err := r.store.Queries.GetSite(ctx, sqlc.GetSiteParams{TenantID: tenantID, SiteID: siteID})
	if err != nil {
		return Site{}, err
	}
	return mapSiteFields(s.SiteID, s.TenantID, s.Name, s.Code, s.Address, s.Timezone, s.Latitude, s.Longitude, s.GeofenceRadiusM, s.IsActive, s.Metadata, s.CreatedAt, s.UpdatedAt), nil
}

func (r *PostgresRepository) ListSites(ctx context.Context, tenantID, actorID uuid.UUID) ([]Site, error) {
	var out []Site
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListSites(ctx, tenantID)
		if err != nil {
			return err
		}
		out = make([]Site, 0, len(rows))
		for _, s := range rows {
			out = append(out, mapSiteFields(s.SiteID, s.TenantID, s.Name, s.Code, s.Address, s.Timezone, s.Latitude, s.Longitude, s.GeofenceRadiusM, s.IsActive, s.Metadata, s.CreatedAt, s.UpdatedAt))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreateGate(ctx context.Context, tenantID, actorID uuid.UUID, req CreateGateRequest, staticToken, qrSecret string) (Gate, error) {
	var out Gate
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		g, err := q.CreateGate(ctx, sqlc.CreateGateParams{
			TenantID:          tenantID,
			SiteID:            req.SiteID,
			Name:              req.Name,
			Code:              req.Code,
			Column5:           req.GateType,
			Column6:           req.QRMode,
			StaticQrToken:     db.TextVal(staticToken),
			QrSecret:          qrSecret,
			StaticRequiresPin: req.StaticRequiresPIN,
			Column10:          db.JSONBytes(req.Metadata),
		})
		if err != nil {
			return err
		}
		out = mapGate(g)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetGate(ctx context.Context, tenantID, gateID uuid.UUID) (Gate, error) {
	g, err := r.store.Queries.GetGate(ctx, sqlc.GetGateParams{TenantID: tenantID, GateID: gateID})
	if err != nil {
		return Gate{}, err
	}
	return mapGate(g), nil
}

func (r *PostgresRepository) GetGateByIDPublic(ctx context.Context, gateID uuid.UUID) (PublicGateInfo, error) {
	g, err := r.store.Queries.GetGateByIDPublic(ctx, gateID)
	if err != nil {
		return PublicGateInfo{}, err
	}
	return PublicGateInfo{
		GateID:            g.GateID,
		TenantID:          g.TenantID,
		SiteID:            g.SiteID,
		GateName:          g.Name,
		GateCode:          g.Code,
		SiteName:          g.SiteName,
		SiteTimezone:      g.SiteTimezone,
		SiteLatitude:      float8PtrFromPg(g.SiteLatitude),
		SiteLongitude:     float8PtrFromPg(g.SiteLongitude),
		GeofenceRadiusM:   int(g.GeofenceRadiusM),
		TenantName:        g.TenantName,
		QRMode:            g.QrMode,
		StaticQRToken:     db.StrFromText(g.StaticQrToken),
		StaticRequiresPIN: g.StaticRequiresPin,
		QRSecret:          g.QrSecret,
	}, nil
}

func (r *PostgresRepository) GetGateByStaticTokenPublic(ctx context.Context, staticToken string) (PublicGateInfo, error) {
	g, err := r.store.Queries.GetGateByStaticTokenPublic(ctx, db.TextVal(staticToken))
	if err != nil {
		return PublicGateInfo{}, err
	}
	return PublicGateInfo{
		GateID:            g.GateID,
		TenantID:          g.TenantID,
		SiteID:            g.SiteID,
		GateName:          g.Name,
		GateCode:          g.Code,
		SiteName:          g.SiteName,
		SiteTimezone:      g.SiteTimezone,
		SiteLatitude:      float8PtrFromPg(g.SiteLatitude),
		SiteLongitude:     float8PtrFromPg(g.SiteLongitude),
		GeofenceRadiusM:   int(g.GeofenceRadiusM),
		TenantName:        g.TenantName,
		QRMode:            g.QrMode,
		StaticQRToken:     db.StrFromText(g.StaticQrToken),
		StaticRequiresPIN: g.StaticRequiresPin,
		QRSecret:          g.QrSecret,
	}, nil
}

func (r *PostgresRepository) ListGatesBySite(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]Gate, error) {
	var out []Gate
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListGatesBySite(ctx, sqlc.ListGatesBySiteParams{TenantID: tenantID, SiteID: siteID})
		if err != nil {
			return err
		}
		out = make([]Gate, 0, len(rows))
		for _, g := range rows {
			out = append(out, mapGate(g))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreateDestination(ctx context.Context, tenantID, actorID uuid.UUID, req CreateDestinationRequest) (Destination, error) {
	var out Destination
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		d, err := q.CreateDestination(ctx, sqlc.CreateDestinationParams{
			TenantID:   tenantID,
			SiteID:     req.SiteID,
			UnitID:     req.UnitID,
			Name:       req.Name,
			Code:       req.Code,
			Column6:    req.DestinationType,
			HostUserID: req.HostUserID,
			Column8:    db.JSONBytes(req.Metadata),
		})
		if err != nil {
			return err
		}
		out = Destination{
			DestinationID:   d.DestinationID,
			TenantID:        d.TenantID,
			SiteID:          d.SiteID,
			UnitID:          d.UnitID,
			Name:            d.Name,
			Code:            d.Code,
			DestinationType: d.DestinationType,
			HostUserID:      d.HostUserID,
			IsActive:        d.IsActive,
			Metadata:        db.JSONBytes(d.Metadata),
			CreatedAt:       d.CreatedAt,
			UpdatedAt:       d.UpdatedAt,
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetDestination(ctx context.Context, tenantID, destinationID uuid.UUID) (Destination, error) {
	d, err := r.store.Queries.GetDestination(ctx, sqlc.GetDestinationParams{TenantID: tenantID, DestinationID: destinationID})
	if err != nil {
		return Destination{}, err
	}
	return Destination{
		DestinationID:   d.DestinationID,
		TenantID:        d.TenantID,
		SiteID:          d.SiteID,
		UnitID:          d.UnitID,
		Name:            d.Name,
		Code:            d.Code,
		DestinationType: d.DestinationType,
		HostUserID:      d.HostUserID,
		IsActive:        d.IsActive,
		Metadata:        db.JSONBytes(d.Metadata),
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}, nil
}

func (r *PostgresRepository) ListDestinationsBySite(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]Destination, error) {
	var out []Destination
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListDestinationsBySite(ctx, sqlc.ListDestinationsBySiteParams{TenantID: tenantID, SiteID: siteID})
		if err != nil {
			return err
		}
		out = make([]Destination, 0, len(rows))
		for _, d := range rows {
			out = append(out, Destination{
				DestinationID:   d.DestinationID,
				TenantID:        d.TenantID,
				SiteID:          d.SiteID,
				UnitID:          d.UnitID,
				Name:            d.Name,
				Code:            d.Code,
				DestinationType: d.DestinationType,
				HostUserID:      d.HostUserID,
				IsActive:        d.IsActive,
				Metadata:        db.JSONBytes(d.Metadata),
				CreatedAt:       d.CreatedAt,
				UpdatedAt:       d.UpdatedAt,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreatePassWithEvent(ctx context.Context, tenantID, actorID uuid.UUID, p Pass, eventType string, notes *string) (Pass, error) {
	return r.CreatePassWithUnitsAndEvent(ctx, tenantID, actorID, p, nil, true, eventType, notes)
}

func (r *PostgresRepository) CreatePassWithUnitsAndEvent(ctx context.Context, tenantID, actorID uuid.UUID, p Pass, unitIDs []uuid.UUID, notifyOnEntry bool, eventType string, notes *string) (Pass, error) {
	var out Pass
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		var guardID *uuid.UUID
		if actorID != uuid.Nil {
			guardID = &actorID
		}
		created, err := q.CreatePass(ctx, sqlc.CreatePassParams{
			TenantID:          tenantID,
			SiteID:            p.SiteID,
			DestinationID:     p.DestinationID,
			UnitID:            p.UnitID,
			GateID:            p.GateID,
			PollToken:         db.TextPtr(p.PollToken),
			VisitorUserID:     p.VisitorUserID,
			HostUserID:        p.HostUserID,
			VisitorName:       p.VisitorName,
			VisitorMobile:     db.TextPtr(p.VisitorMobile),
			PassCode:          p.PassCode,
			PassType:          p.PassType,
			Column13:          p.EntryMode,
			Status:            p.Status,
			Purpose:           db.TextPtr(p.Purpose),
			VehicleNumber:     db.TextPtr(p.VehicleNumber),
			ValidFrom:         p.ValidFrom,
			ValidUntil:        p.ValidUntil,
			MaxUses:           pgInt4FromPtr(p.MaxUses),
			UsedCount:         int32(p.UsedCount),
			ApprovalExpiresAt: p.ApprovalExpiresAt,
			Column22:          db.JSONBytes(p.Schedule),
			ApprovedBy:        p.ApprovedBy,
			ApprovedAt:        p.ApprovedAt,
			Column25:          db.JSONBytes(p.Metadata),
			CreatedBy:         p.CreatedBy,
			VisitorPhotoPath:  db.TextPtr(p.VisitorPhotoPath),
		})
		if err != nil {
			return err
		}

		for _, uid := range unitIDs {
			if _, err := q.UpsertPassUnit(ctx, sqlc.UpsertPassUnitParams{
				PassID:        created.PassID,
				UnitID:        uid,
				TenantID:      tenantID,
				NotifyOnEntry: notifyOnEntry,
			}); err != nil {
				return err
			}
		}

		if _, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         tenantID,
			SiteID:           created.SiteID,
			GateID:           created.GateID,
			PassID:           &created.PassID,
			DestinationID:    created.DestinationID,
			VisitorUserID:    created.VisitorUserID,
			GuardUserID:      guardID,
			VisitorName:      created.VisitorName,
			VisitorMobile:    created.VisitorMobile,
			EventType:        eventType,
			Notes:            db.TextPtr(notes),
			Column12:         db.JSONBytes(p.Metadata),
			VisitorPhotoPath: created.VisitorPhotoPath,
		}); err != nil {
			return err
		}

		out = mapPassFields(
			created.PassID, created.TenantID, created.SiteID, created.DestinationID, created.UnitID, created.GateID, created.PollToken,
			created.VisitorUserID, created.HostUserID, created.VisitorName, created.VisitorMobile,
			created.PassCode, created.PassType, created.EntryMode, created.Status, created.Purpose, created.VehicleNumber,
			created.ValidFrom, created.ValidUntil, created.MaxUses, created.UsedCount, created.ApprovalExpiresAt, created.Schedule,
			created.ApprovedBy, created.ApprovedAt, created.CheckedInAt, created.CheckedOutAt,
			created.CheckoutReason, created.LastLocationAt, created.OutsideGeofenceStrikes,
			created.Metadata, created.CreatedBy, created.CreatedAt, created.UpdatedAt, created.VisitorPhotoPath,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetPassByID(ctx context.Context, tenantID, passID uuid.UUID) (Pass, error) {
	p, err := r.store.Queries.GetPassByID(ctx, sqlc.GetPassByIDParams{TenantID: tenantID, PassID: passID})
	if err != nil {
		return Pass{}, err
	}
	return mapPassFields(
		p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
		p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
		p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
		p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
		p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
		p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
		p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.VisitorPhotoPath,
	), nil
}

func (r *PostgresRepository) GetPassByIDPublic(ctx context.Context, passID uuid.UUID) (Pass, error) {
	p, err := r.store.Queries.GetPassByIDPublic(ctx, passID)
	if err != nil {
		return Pass{}, err
	}
	return mapPassFields(
		p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
		p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
		p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
		p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
		p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
		p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
		p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.VisitorPhotoPath,
	), nil
}

func (r *PostgresRepository) GetPassByCode(ctx context.Context, tenantID uuid.UUID, passCode string) (Pass, error) {
	p, err := r.store.Queries.GetPassByCode(ctx, sqlc.GetPassByCodeParams{TenantID: tenantID, PassCode: passCode})
	if err != nil {
		return Pass{}, err
	}
	return mapPassFields(
		p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
		p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
		p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
		p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
		p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
		p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
		p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.VisitorPhotoPath,
	), nil
}

func (r *PostgresRepository) GetPassBySiteCode(ctx context.Context, tenantID, siteID uuid.UUID, passCode string) (Pass, error) {
	p, err := r.store.Queries.GetPassBySiteCode(ctx, sqlc.GetPassBySiteCodeParams{
		TenantID: tenantID,
		SiteID:   siteID,
		PassCode: passCode,
	})
	if err != nil {
		return Pass{}, err
	}
	return mapPassFields(
		p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
		p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
		p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
		p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
		p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
		p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
		p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.VisitorPhotoPath,
	), nil
}

func (r *PostgresRepository) GetPublicPassByID(ctx context.Context, passID uuid.UUID) (PublicPass, error) {
	p, err := r.store.Queries.GetPublicPassByID(ctx, passID)
	if err != nil {
		return PublicPass{}, err
	}
	return PublicPass{
		PassID:          p.PassID,
		PassCode:        p.PassCode,
		PassType:        p.PassType,
		Status:          p.Status,
		VisitorName:     p.VisitorName,
		TenantName:      p.TenantName,
		SiteName:        p.SiteName,
		DestinationName: p.DestinationName,
		Purpose:         db.PtrFromText(p.Purpose),
		VehicleNumber:   db.PtrFromText(p.VehicleNumber),
		ValidFrom:       p.ValidFrom,
		ValidUntil:      p.ValidUntil,
		CheckedInAt:     p.CheckedInAt,
		CheckedOutAt:    p.CheckedOutAt,
	}, nil
}

func (r *PostgresRepository) ListPasses(ctx context.Context, tenantID, actorID uuid.UUID, siteID *uuid.UUID, status, entryMode *string, unitID *uuid.UUID, limit, offset int32) ([]Pass, error) {
	var out []Pass
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListPasses(ctx, sqlc.ListPassesParams{
			TenantID:  tenantID,
			Limit:     limit,
			Offset:    offset,
			SiteID:    siteID,
			Status:    db.TextPtr(status),
			EntryMode: db.TextPtr(entryMode),
			UnitID:    unitID,
		})
		if err != nil {
			return err
		}
		out = make([]Pass, 0, len(rows))
		for _, p := range rows {
			out = append(out, mapPassFields(
				p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
				p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
				p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
				p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
				p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
				p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
				p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.VisitorPhotoPath,
			))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdatePassDecisionWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, status, eventType string, notes *string, meta json.RawMessage, now time.Time) (Pass, error) {
	var out Pass
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.UpdatePassDecision(ctx, sqlc.UpdatePassDecisionParams{
			TenantID:   tenantID,
			PassID:     passID,
			Status:     status,
			ApprovedBy: &actorID,
			ApprovedAt: &now,
		})
		if err != nil {
			return err
		}
		if _, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         tenantID,
			SiteID:           updated.SiteID,
			GateID:           updated.GateID,
			PassID:           &updated.PassID,
			DestinationID:    updated.DestinationID,
			VisitorUserID:    updated.VisitorUserID,
			GuardUserID:      &actorID,
			VisitorName:      updated.VisitorName,
			VisitorMobile:    updated.VisitorMobile,
			EventType:        eventType,
			Notes:            db.TextPtr(notes),
			Column12:         db.JSONBytes(meta),
			Column13:         &now,
			VisitorPhotoPath: updated.VisitorPhotoPath,
		}); err != nil {
			return err
		}
		out = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) AtomicDecidePassWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, status, eventType string, notes *string, meta json.RawMessage, now time.Time) (Pass, error) {
	var out Pass
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.AtomicDecidePass(ctx, sqlc.AtomicDecidePassParams{
			TenantID:   tenantID,
			PassID:     passID,
			Status:     status,
			ApprovedBy: &actorID,
			ApprovedAt: &now,
		})
		if err != nil {
			return err
		}
		if _, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         tenantID,
			SiteID:           updated.SiteID,
			GateID:           updated.GateID,
			PassID:           &updated.PassID,
			DestinationID:    updated.DestinationID,
			VisitorUserID:    updated.VisitorUserID,
			GuardUserID:      &actorID,
			VisitorName:      updated.VisitorName,
			VisitorMobile:    updated.VisitorMobile,
			EventType:        eventType,
			Notes:            db.TextPtr(notes),
			Column12:         db.JSONBytes(meta),
			Column13:         &now,
			VisitorPhotoPath: updated.VisitorPhotoPath,
		}); err != nil {
			return err
		}
		out = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) MarkPassTimedOutWithEvent(ctx context.Context, tenantID, passID uuid.UUID, now time.Time) (Pass, error) {
	var out Pass
	err := r.store.WithTenantTx(ctx, tenantID, uuid.Nil, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.MarkPassTimedOut(ctx, sqlc.MarkPassTimedOutParams{
			PassID:            passID,
			ApprovalExpiresAt: &now,
		})
		if err != nil {
			return err
		}
		if _, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         updated.TenantID,
			SiteID:           updated.SiteID,
			GateID:           updated.GateID,
			PassID:           &updated.PassID,
			DestinationID:    updated.DestinationID,
			VisitorUserID:    updated.VisitorUserID,
			VisitorName:      updated.VisitorName,
			VisitorMobile:    updated.VisitorMobile,
			EventType:        "timed_out",
			Notes:            db.TextVal("Approval request timed out after 60s"),
			Column12:         json.RawMessage(`{}`),
			Column13:         &now,
			VisitorPhotoPath: updated.VisitorPhotoPath,
		}); err != nil {
			return err
		}
		out = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdatePassCheckInWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, gateID *uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error) {
	var outPass Pass
	var outEvent GateEvent
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.UpdatePassCheckIn(ctx, sqlc.UpdatePassCheckInParams{
			TenantID:    tenantID,
			PassID:      passID,
			CheckedInAt: &now,
		})
		if err != nil {
			return err
		}
		var guardID *uuid.UUID
		if actorID != uuid.Nil {
			guardID = &actorID
		}
		ev, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         tenantID,
			SiteID:           updated.SiteID,
			GateID:           gateID,
			PassID:           &updated.PassID,
			DestinationID:    updated.DestinationID,
			VisitorUserID:    updated.VisitorUserID,
			GuardUserID:      guardID,
			VisitorName:      updated.VisitorName,
			VisitorMobile:    updated.VisitorMobile,
			EventType:        "checked_in",
			Notes:            db.TextPtr(notes),
			Column12:         db.JSONBytes(meta),
			Column13:         &now,
			VisitorPhotoPath: updated.VisitorPhotoPath,
		})
		if err != nil {
			return err
		}
		outPass = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		outEvent = mapGateEvent(ev)
		return nil
	})
	return outPass, outEvent, err
}

func (r *PostgresRepository) UpdatePassCheckOutWithEvent(ctx context.Context, tenantID, actorID, passID uuid.UUID, gateID *uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error) {
	var outPass Pass
	var outEvent GateEvent
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.UpdatePassCheckOut(ctx, sqlc.UpdatePassCheckOutParams{
			TenantID:     tenantID,
			PassID:       passID,
			CheckedOutAt: &now,
			Column4:      "guard_manual",
		})
		if err != nil {
			return err
		}
		ev, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         tenantID,
			SiteID:           updated.SiteID,
			GateID:           gateID,
			PassID:           &updated.PassID,
			DestinationID:    updated.DestinationID,
			VisitorUserID:    updated.VisitorUserID,
			GuardUserID:      &actorID,
			VisitorName:      updated.VisitorName,
			VisitorMobile:    updated.VisitorMobile,
			EventType:        "checked_out",
			Notes:            db.TextPtr(notes),
			Column12:         db.JSONBytes(meta),
			Column13:         &now,
			VisitorPhotoPath: updated.VisitorPhotoPath,
		})
		if err != nil {
			return err
		}
		outPass = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		outEvent = mapGateEvent(ev)
		return nil
	})
	return outPass, outEvent, err
}

func (r *PostgresRepository) SetPassUnits(ctx context.Context, tenantID, actorID, passID uuid.UUID, unitIDs []uuid.UUID, notifyOnEntry bool) ([]PassUnit, error) {
	var out []PassUnit
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		if len(unitIDs) == 0 {
			if err := q.DeleteAllPassUnits(ctx, sqlc.DeleteAllPassUnitsParams{TenantID: tenantID, PassID: passID}); err != nil {
				return err
			}
		} else {
			if err := q.DeletePassUnitsNotIn(ctx, sqlc.DeletePassUnitsNotInParams{
				TenantID: tenantID,
				PassID:   passID,
				UnitIds:  unitIDs,
			}); err != nil {
				return err
			}
			for _, uid := range unitIDs {
				if _, err := q.UpsertPassUnit(ctx, sqlc.UpsertPassUnitParams{
					PassID:        passID,
					UnitID:        uid,
					TenantID:      tenantID,
					NotifyOnEntry: notifyOnEntry,
				}); err != nil {
					return err
				}
			}
		}
		rows, err := q.ListPassUnits(ctx, sqlc.ListPassUnitsParams{TenantID: tenantID, PassID: passID})
		if err != nil {
			return err
		}
		out = make([]PassUnit, 0, len(rows))
		for _, row := range rows {
			out = append(out, PassUnit{
				PassID:        row.PassID,
				UnitID:        row.UnitID,
				TenantID:      row.TenantID,
				NotifyOnEntry: row.NotifyOnEntry,
				BlockTower:    row.BlockTower,
				Floor:         row.Floor,
				UnitCode:      row.UnitCode,
				UnitName:      row.UnitName,
				OccupancyMode: row.OccupancyMode,
				CreatedAt:     row.CreatedAt,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListPassUnits(ctx context.Context, tenantID, passID uuid.UUID) ([]PassUnit, error) {
	rows, err := r.store.Queries.ListPassUnits(ctx, sqlc.ListPassUnitsParams{TenantID: tenantID, PassID: passID})
	if err != nil {
		return nil, err
	}
	out := make([]PassUnit, 0, len(rows))
	for _, row := range rows {
		out = append(out, PassUnit{
			PassID:        row.PassID,
			UnitID:        row.UnitID,
			TenantID:      row.TenantID,
			NotifyOnEntry: row.NotifyOnEntry,
			BlockTower:    row.BlockTower,
			Floor:         row.Floor,
			UnitCode:      row.UnitCode,
			UnitName:      row.UnitName,
			OccupancyMode: row.OccupancyMode,
			CreatedAt:     row.CreatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) ListGateEvents(ctx context.Context, tenantID, actorID uuid.UUID, siteID, passID *uuid.UUID, limit, offset int32) ([]GateEvent, error) {
	var out []GateEvent
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListGateEvents(ctx, sqlc.ListGateEventsParams{
			TenantID: tenantID,
			Limit:    limit,
			Offset:   offset,
			SiteID:   siteID,
			PassID:   passID,
		})
		if err != nil {
			return err
		}
		out = make([]GateEvent, 0, len(rows))
		for _, e := range rows {
			out = append(out, mapGateEvent(e))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdatePassGeofencePing(ctx context.Context, passID uuid.UUID, strikes int, now time.Time) (Pass, error) {
	p, err := r.GetPassByIDPublic(ctx, passID)
	if err != nil {
		return Pass{}, err
	}
	var out Pass
	err = r.store.WithTenantTx(ctx, p.TenantID, uuid.Nil, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.UpdatePassGeofencePing(ctx, sqlc.UpdatePassGeofencePingParams{
			PassID:                 passID,
			LastLocationAt:         &now,
			OutsideGeofenceStrikes: int32(strikes),
		})
		if err != nil {
			return err
		}
		out = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) AutoCheckOutPassGeofenceWithEvent(ctx context.Context, passID uuid.UUID, strikes int, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error) {
	p, err := r.GetPassByIDPublic(ctx, passID)
	if err != nil {
		return Pass{}, GateEvent{}, err
	}
	var outPass Pass
	var outEvent GateEvent
	err = r.store.WithTenantTx(ctx, p.TenantID, uuid.Nil, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.AutoCheckOutPassGeofence(ctx, sqlc.AutoCheckOutPassGeofenceParams{
			PassID:                 passID,
			CheckedOutAt:           &now,
			OutsideGeofenceStrikes: int32(strikes),
		})
		if err != nil {
			return err
		}
		ev, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         updated.TenantID,
			SiteID:           updated.SiteID,
			GateID:           updated.GateID,
			PassID:           &updated.PassID,
			DestinationID:    updated.DestinationID,
			VisitorUserID:    updated.VisitorUserID,
			VisitorName:      updated.VisitorName,
			VisitorMobile:    updated.VisitorMobile,
			EventType:        "checked_out",
			Notes:            db.TextPtr(notes),
			Column12:         db.JSONBytes(meta),
			Column13:         &now,
			VisitorPhotoPath: updated.VisitorPhotoPath,
		})
		if err != nil {
			return err
		}
		outPass = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		outEvent = mapGateEvent(ev)
		return nil
	})
	return outPass, outEvent, err
}

func (r *PostgresRepository) ListCheckedInPassesWithSiteTZ(ctx context.Context) ([]CheckedInPassWithSiteTZ, error) {
	rows, err := r.store.Queries.ListCheckedInPassesWithSiteTZ(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CheckedInPassWithSiteTZ, 0, len(rows))
	for _, p := range rows {
		out = append(out, CheckedInPassWithSiteTZ{
			Pass: mapPassFields(
				p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
				p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
				p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
				p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
				p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
				p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
				p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.VisitorPhotoPath,
			),
			SiteTimezone: p.SiteTimezone,
		})
	}
	return out, nil
}

func (r *PostgresRepository) AutoCheckOutPassMidnightWithEvent(ctx context.Context, tenantID, passID uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (Pass, GateEvent, error) {
	var outPass Pass
	var outEvent GateEvent
	err := r.store.WithTenantTx(ctx, tenantID, uuid.Nil, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.AutoCheckOutPassMidnight(ctx, sqlc.AutoCheckOutPassMidnightParams{
			PassID:       passID,
			CheckedOutAt: &now,
		})
		if err != nil {
			return err
		}
		ev, err := q.InsertGateEvent(ctx, sqlc.InsertGateEventParams{
			TenantID:         updated.TenantID,
			SiteID:           updated.SiteID,
			GateID:           updated.GateID,
			PassID:           &updated.PassID,
			DestinationID:    updated.DestinationID,
			VisitorUserID:    updated.VisitorUserID,
			VisitorName:      updated.VisitorName,
			VisitorMobile:    updated.VisitorMobile,
			EventType:        "checked_out",
			Notes:            db.TextPtr(notes),
			Column12:         db.JSONBytes(meta),
			Column13:         &now,
			VisitorPhotoPath: updated.VisitorPhotoPath,
		})
		if err != nil {
			return err
		}
		outPass = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		outEvent = mapGateEvent(ev)
		return nil
	})
	return outPass, outEvent, err
}

func (r *PostgresRepository) CreateDataExportRequest(ctx context.Context, tenantID, userID uuid.UUID, fromDate, toDate time.Time, unitID *uuid.UUID, reason string) (DataExportRequest, error) {
	var out DataExportRequest
	err := r.store.WithTenantTx(ctx, tenantID, userID, func(q *sqlc.Queries, _ pgx.Tx) error {
		row, err := q.CreateDataExportRequest(ctx, sqlc.CreateDataExportRequestParams{
			TenantID:          tenantID,
			RequestedByUserID: userID,
			FromDate:          pgtype.Date{Time: fromDate, Valid: true},
			ToDate:            pgtype.Date{Time: toDate, Valid: true},
			UnitID:            unitID,
			Reason:            reason,
		})
		if err != nil {
			return err
		}
		out = DataExportRequest{
			RequestID:         row.RequestID,
			TenantID:          row.TenantID,
			RequestedByUserID: row.RequestedByUserID,
			FromDate:          row.FromDate.Time.Format("2006-01-02"),
			ToDate:            row.ToDate.Time.Format("2006-01-02"),
			UnitID:            row.UnitID,
			Reason:            row.Reason,
			Status:            row.Status,
			ReviewedByUserID:  row.ReviewedByUserID,
			ReviewedAt:        row.ReviewedAt,
			ReviewNotes:       db.PtrFromText(row.ReviewNotes),
			CreatedAt:         row.CreatedAt,
			UpdatedAt:         row.UpdatedAt,
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListDataExportRequestsByTenant(ctx context.Context, tenantID, actorID uuid.UUID, limit, offset int32) ([]DataExportRequest, error) {
	var out []DataExportRequest
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListDataExportRequestsByTenant(ctx, sqlc.ListDataExportRequestsByTenantParams{
			TenantID: tenantID,
			Limit:    limit,
			Offset:   offset,
		})
		if err != nil {
			return err
		}
		out = make([]DataExportRequest, 0, len(rows))
		for _, row := range rows {
			out = append(out, DataExportRequest{
				RequestID:         row.RequestID,
				TenantID:          row.TenantID,
				TenantName:        row.TenantName,
				RequestedByUserID: row.RequestedByUserID,
				RequestedByName:   row.RequestedByName,
				FromDate:          row.FromDate.Time.Format("2006-01-02"),
				ToDate:            row.ToDate.Time.Format("2006-01-02"),
				UnitID:            row.UnitID,
				UnitCode:          row.UnitCode,
				Reason:            row.Reason,
				Status:            row.Status,
				ReviewedByUserID:  row.ReviewedByUserID,
				ReviewedAt:        row.ReviewedAt,
				ReviewNotes:       db.PtrFromText(row.ReviewNotes),
				CreatedAt:         row.CreatedAt,
				UpdatedAt:         row.UpdatedAt,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListAllDataExportRequests(ctx context.Context, superUserID uuid.UUID, status *string, limit, offset int32) ([]DataExportRequest, error) {
	var out []DataExportRequest
	err := r.store.WithTenantTx(ctx, uuid.Nil, superUserID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListAllDataExportRequests(ctx, sqlc.ListAllDataExportRequestsParams{
			Limit:  limit,
			Offset: offset,
			Status: db.TextPtr(status),
		})
		if err != nil {
			return err
		}
		out = make([]DataExportRequest, 0, len(rows))
		for _, row := range rows {
			out = append(out, DataExportRequest{
				RequestID:         row.RequestID,
				TenantID:          row.TenantID,
				TenantName:        row.TenantName,
				RequestedByUserID: row.RequestedByUserID,
				RequestedByName:   row.RequestedByName,
				FromDate:          row.FromDate.Time.Format("2006-01-02"),
				ToDate:            row.ToDate.Time.Format("2006-01-02"),
				UnitID:            row.UnitID,
				UnitCode:          row.UnitCode,
				Reason:            row.Reason,
				Status:            row.Status,
				ReviewedByUserID:  row.ReviewedByUserID,
				ReviewedAt:        row.ReviewedAt,
				ReviewNotes:       db.PtrFromText(row.ReviewNotes),
				CreatedAt:         row.CreatedAt,
				UpdatedAt:         row.UpdatedAt,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetDataExportRequestByID(ctx context.Context, superUserID, requestID uuid.UUID) (DataExportRequest, error) {
	var out DataExportRequest
	err := r.store.WithTenantTx(ctx, uuid.Nil, superUserID, func(q *sqlc.Queries, _ pgx.Tx) error {
		row, err := q.GetDataExportRequestByID(ctx, requestID)
		if err != nil {
			return err
		}
		out = DataExportRequest{
			RequestID:         row.RequestID,
			TenantID:          row.TenantID,
			TenantName:        row.TenantName,
			TenantTimezone:    row.TenantTimezone,
			RequestedByUserID: row.RequestedByUserID,
			RequestedByName:   row.RequestedByName,
			FromDate:          row.FromDate.Time.Format("2006-01-02"),
			ToDate:            row.ToDate.Time.Format("2006-01-02"),
			UnitID:            row.UnitID,
			UnitCode:          row.UnitCode,
			Reason:            row.Reason,
			Status:            row.Status,
			ReviewedByUserID:  row.ReviewedByUserID,
			ReviewedAt:        row.ReviewedAt,
			ReviewNotes:       db.PtrFromText(row.ReviewNotes),
			CreatedAt:         row.CreatedAt,
			UpdatedAt:         row.UpdatedAt,
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) DecideDataExportRequest(ctx context.Context, superUserID, requestID uuid.UUID, status string, notes *string, now time.Time) (DataExportRequest, error) {
	var out DataExportRequest
	err := r.store.WithTenantTx(ctx, uuid.Nil, superUserID, func(q *sqlc.Queries, _ pgx.Tx) error {
		row, err := q.DecideDataExportRequest(ctx, sqlc.DecideDataExportRequestParams{
			RequestID:        requestID,
			Status:           status,
			ReviewedByUserID: &superUserID,
			ReviewedAt:       &now,
			ReviewNotes:      db.TextPtr(notes),
		})
		if err != nil {
			return err
		}
		out = DataExportRequest{
			RequestID:         row.RequestID,
			TenantID:          row.TenantID,
			RequestedByUserID: row.RequestedByUserID,
			FromDate:          row.FromDate.Time.Format("2006-01-02"),
			ToDate:            row.ToDate.Time.Format("2006-01-02"),
			UnitID:            row.UnitID,
			Reason:            row.Reason,
			Status:            row.Status,
			ReviewedByUserID:  row.ReviewedByUserID,
			ReviewedAt:        row.ReviewedAt,
			ReviewNotes:       db.PtrFromText(row.ReviewNotes),
			CreatedAt:         row.CreatedAt,
			UpdatedAt:         row.UpdatedAt,
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) MarkDataExportRequestFulfilled(ctx context.Context, superUserID, requestID uuid.UUID, now time.Time) (DataExportRequest, error) {
	var out DataExportRequest
	err := r.store.WithTenantTx(ctx, uuid.Nil, superUserID, func(q *sqlc.Queries, _ pgx.Tx) error {
		row, err := q.MarkDataExportRequestFulfilled(ctx, sqlc.MarkDataExportRequestFulfilledParams{
			RequestID:        requestID,
			ReviewedByUserID: &superUserID,
			ReviewedAt:       &now,
		})
		if err != nil {
			return err
		}
		out = DataExportRequest{
			RequestID:         row.RequestID,
			TenantID:          row.TenantID,
			RequestedByUserID: row.RequestedByUserID,
			FromDate:          row.FromDate.Time.Format("2006-01-02"),
			ToDate:            row.ToDate.Time.Format("2006-01-02"),
			UnitID:            row.UnitID,
			Reason:            row.Reason,
			Status:            row.Status,
			ReviewedByUserID:  row.ReviewedByUserID,
			ReviewedAt:        row.ReviewedAt,
			ReviewNotes:       db.PtrFromText(row.ReviewNotes),
			CreatedAt:         row.CreatedAt,
			UpdatedAt:         row.UpdatedAt,
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListPassesForExport(ctx context.Context, superUserID, tenantID uuid.UUID, startUTC, endUTC time.Time, unitID *uuid.UUID) ([]ExportPassRow, error) {
	var out []ExportPassRow
	err := r.store.WithTenantTx(ctx, tenantID, superUserID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListPassesForExport(ctx, sqlc.ListPassesForExportParams{
			TenantID:    tenantID,
			CreatedAt:   startUTC,
			CreatedAt_2: endUTC,
			UnitID:      unitID,
		})
		if err != nil {
			return err
		}
		out = make([]ExportPassRow, 0, len(rows))
		for _, p := range rows {
			out = append(out, ExportPassRow{
				Pass: mapPassFields(
					p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
					p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
					p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
					p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
					p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
					p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
					p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, pgtype.Text{},
				),
				UnitCode: p.UnitCode,
				SiteName: p.SiteName,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdatePassVisitorPhoto(ctx context.Context, tenantID, actorID, passID uuid.UUID, photoPath string) (Pass, error) {
	var out Pass
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		updated, err := q.UpdatePassVisitorPhoto(ctx, sqlc.UpdatePassVisitorPhotoParams{
			TenantID:         tenantID,
			PassID:           passID,
			VisitorPhotoPath: db.TextVal(photoPath),
		})
		if err != nil {
			return err
		}
		out = mapPassFields(
			updated.PassID, updated.TenantID, updated.SiteID, updated.DestinationID, updated.UnitID, updated.GateID, updated.PollToken,
			updated.VisitorUserID, updated.HostUserID, updated.VisitorName, updated.VisitorMobile,
			updated.PassCode, updated.PassType, updated.EntryMode, updated.Status, updated.Purpose, updated.VehicleNumber,
			updated.ValidFrom, updated.ValidUntil, updated.MaxUses, updated.UsedCount, updated.ApprovalExpiresAt, updated.Schedule,
			updated.ApprovedBy, updated.ApprovedAt, updated.CheckedInAt, updated.CheckedOutAt,
			updated.CheckoutReason, updated.LastLocationAt, updated.OutsideGeofenceStrikes,
			updated.Metadata, updated.CreatedBy, updated.CreatedAt, updated.UpdatedAt, updated.VisitorPhotoPath,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListPassesBySiteWithUnitCode(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]SitePassSummaryItem, error) {
	var out []SitePassSummaryItem
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListPassesBySiteWithUnitCode(ctx, sqlc.ListPassesBySiteWithUnitCodeParams{
			TenantID: tenantID,
			SiteID:   siteID,
		})
		if err != nil {
			return err
		}
		out = make([]SitePassSummaryItem, 0, len(rows))
		for _, p := range rows {
			out = append(out, SitePassSummaryItem{
				Pass: mapPassFields(
					p.PassID, p.TenantID, p.SiteID, p.DestinationID, p.UnitID, p.GateID, p.PollToken,
					p.VisitorUserID, p.HostUserID, p.VisitorName, p.VisitorMobile,
					p.PassCode, p.PassType, p.EntryMode, p.Status, p.Purpose, p.VehicleNumber,
					p.ValidFrom, p.ValidUntil, p.MaxUses, p.UsedCount, p.ApprovalExpiresAt, p.Schedule,
					p.ApprovedBy, p.ApprovedAt, p.CheckedInAt, p.CheckedOutAt,
					p.CheckoutReason, p.LastLocationAt, p.OutsideGeofenceStrikes,
					p.Metadata, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.VisitorPhotoPath,
				),
				UnitCode: p.UnitCode,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListGateEventsBySiteSince(ctx context.Context, tenantID, actorID, siteID uuid.UUID, since time.Time) ([]GateEvent, error) {
	var out []GateEvent
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListGateEventsBySiteSince(ctx, sqlc.ListGateEventsBySiteSinceParams{
			TenantID:   tenantID,
			SiteID:     siteID,
			OccurredAt: since,
		})
		if err != nil {
			return err
		}
		out = make([]GateEvent, 0, len(rows))
		for _, e := range rows {
			out = append(out, mapGateEvent(e))
		}
		return nil
	})
	return out, err
}
