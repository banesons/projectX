# Project X — Multi-Vertical Operations Platform

A **backend-first**, multi-tenant web platform built to power multiple operational verticals on top of a single shared identity, tenancy, and spatial-unit core.

- **V1 Target:** Web only
- **Initial Verticals:**
  1. **Gate Management (Zero-OTP v2)** (dual static/dynamic Gate QR, 60s resident approval with manual-call fallback, 6-digit pre-approved codes, multi-unit frequent staff badges, guard check-in/check-out)
  2. **Restaurant Billing / POS** (outlets, menu, orders, KOTs, GST-compliant invoicing, split payments, credit notes)
- **Design Goal:** Adding a new vertical must only require a new Postgres schema and a new Go module—never altering the locked `core.users` contract.

---

## Tech Stack

| Layer | Technology | Role & Boundary |
| :--- | :--- | :--- |
| **Backend (Primary)** | **Go** (Modular Monolith) | Single source of truth for all domain logic, RBAC, tenant isolation, workflows, and APIs (`pgx` + `sqlc`). |
| **Database & Auth** | **Supabase** (PostgreSQL + Auth + Storage) | Managed Postgres, JWT Auth, and file storage. Go connects directly to Postgres and validates Supabase JWTs. |
| **Frontend (V1 Web)** | **SvelteKit** | Thin UI / BFF layer for web dashboards, guard/resident/cashier PWA screens, and public/SSR visitor flows. Must call the Go API—never mutate vertical tables directly via Supabase client SDK. |
| **API Testing** | **Postman Collection (v3 YAML)** | Living v3 YAML API contract under `postman/` (Local Mode compatible) updated alongside every backend endpoint. |
| **Notifications** | **Web Push (VAPID) + SSE** | Zero-cost real-time in-app SSE hub (`GET /api/v1/gate/notifications/stream`) + browser Web Push (`core.push_subscriptions`), with a pluggable `core.Notifier` interface for future WhatsApp/SMS adapters. |
| **Observability** | **Firebase Analytics + Performance Monitoring** | Client-side web telemetry (no-PII product events + page/route performance); Supabase remains the sole Auth & Postgres provider. |

---

## Engineering Workflow (Backend-First)

All coding agents and contributors must follow this strict **Backend-First** sequence for every feature:

1. **Database Migration First:** Define or update tables/indexes/RLS policies in `supabase/migrations/` (applied via Supabase MCP or CLI).
2. **Go Domain & API Next:** Implement the repository (`sqlc`/`pgx`), service logic, validation, and HTTP handlers in `backend/internal/core/` or `backend/internal/modules/<module>/`.
3. **Postman Collection Always in Sync (v3 YAML / Local Mode):** For every new or modified endpoint, immediately add/update the request, sample payload, auth header, and basic test assertions in:
   - `postman/collections/Project X API/<Folder>/<Request>.request.yaml`
   - `postman/environments/Project X - Local.environment.yaml`

   > **Note (Postman Local Mode v3 YAML):** Postman no longer supports JSON for collections and environments in Local Mode. All Postman assets in this repository use the **v3 YAML format** (`definition.yaml`, `*.request.yaml`, and `*.environment.yaml`) registered in `postman/.postman/resources.yaml`. Always add or edit v3 YAML files directly (never legacy `*.postman_collection.json` / `*.postman_environment.json` files), and validate changes with `make postman-lint`.
4. **Tests Before UI:** Verify endpoints via Go unit/integration tests and the Postman collection.
5. **SvelteKit UI Last:** Build frontend screens in `frontend/` consuming the verified Go API contracts.

---

## Locked Master Database Contract (`core.users`)

There is **one global master user table** shared across all tenants and verticals. Do **not** add vertical-specific columns or tenant roles to `core.users`.

```sql
CREATE SCHEMA IF NOT EXISTS core;

CREATE TABLE core.users (
    user_id       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    auth_user_id  UUID UNIQUE REFERENCES auth.users(id), -- NULL for walk-in guests/customers; non-NULL for registered users
    user_name     TEXT NOT NULL,
    user_mobile   TEXT,
    user_email    TEXT,

    is_active     BOOLEAN NOT NULL DEFAULT true,   -- false = globally disabled/blocked
    is_verified   BOOLEAN NOT NULL DEFAULT false,  -- true = mobile/email verified via OTP/link

    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_user_contact CHECK (user_mobile IS NOT NULL OR user_email IS NOT NULL)
);

CREATE UNIQUE INDEX uq_users_mobile ON core.users (user_mobile) WHERE user_mobile IS NOT NULL;
CREATE UNIQUE INDEX uq_users_email  ON core.users (lower(user_email)) WHERE user_email IS NOT NULL;
```

### Identity Rules
- **JSON Field Mapping (API Contract):** `user_id`, `user_name`, `user_mobile`, `user_email`, `isActive` (`is_active`), `isVerified` (`is_verified`), and computed `accountType` (`"registered"` when `auth_user_id IS NOT NULL`, `"guest"` when `NULL`).
- **Foreign Keys:** Always reference `core.users(user_id)`. Never use `user_mobile` or `user_email` as foreign keys.
- **Guest-to-User Upgrade:** When an existing walk-in customer/visitor (`auth_user_id IS NULL`) signs up and verifies via OTP, update the existing row (`auth_user_id`, `is_verified = true`) instead of creating a duplicate.
- **Zero-OTP Gate Safety:** Never set `core.users.is_verified = true` from a gate QR scan or 6-digit pass code; walk-in visitors remain `Guest` (`is_verified = false`), while entry approval lives on `gate.passes`.
- **Historical Snapshots:** Gate logs and restaurant invoices must snapshot `user_name` and `user_mobile` at transaction time so future profile edits never mutate historical records.
- **Workspace Address & GPS Inheritance:** Workspaces (`core.tenants`) store structured address (`address_line1`, `address_line2`, `city`, `state`, `pincode`) and default geofence location (`latitude`, `longitude`, `geofence_radius_m`). New `gate.sites` automatically inherit address, GPS coordinates, and radius unless overridden, and new `pos.outlets` inherit formatted workspace address.
- **Per-Tenant & Per-Unit Roles:** Store tenant roles (`owner`, `admin`, `manager`, `guard`, `host`, `cashier`, `kitchen`, `viewer`) in `core.tenant_memberships`, and reusable spatial unit roles (`member_admin`, `member`, `tenant_admin`, `tenant`) in `core.unit_memberships`.

---

## Multi-Vertical Postgres Schema Layout

Isolate each domain in its own Postgres schema within the shared Supabase database (all tenant tables enforce RLS + `core.is_super_admin()` bypass):

- **`core.*`** — `users`, `platform_admins`, `tenants`, `tenant_memberships`, `tenant_modules`, `units`, `unit_memberships`, `unit_invites`, `push_subscriptions`, `audit_logs`, `idempotency_keys`
- **`gate.*`** — `sites` (with geofence coordinates & radius), `gates`, `destinations`, `passes` (with `checkout_reason`, `last_location_at`, `outside_geofence_strikes`, `visitor_photo_path`), `pass_units`, `gate_events`, `data_export_requests`
- **`pos.*`** — `outlets`, `tables`, `menu_categories`, `menu_items` (with `variants` & `modifier_groups`), `orders` (with nullable `table_id`), `kots`, `order_items`, `invoices`, `invoice_items`, `payments`

### Zero-OTP / Geofence-Hardened Gate Architecture
- **Dual Static & Dynamic Gate QR:** Every `gate.gates` row supports `qr_mode` (`static`, `dynamic`, `both`) with an opaque `static_qr_token` for printed A4 gate posters and a server-only `qr_secret` for 60s HMAC-SHA256 rotating dynamic QRs (verified with a 60s grace window) plus an optional rotating 4-digit Gate PIN (`static_requires_pin`). Both QR codes encode a full clickable `<origin>/gate/scan?token=...` URL.
- **Anti-Spam 3-Step Gate Verification (`/gate/scan`):**
  - `GET /api/v1/public/gate/scan?token=...` returns only `{ gate_id, site_id, tenant_name, site_name, gate_name, gate_mode, qr_mode, static_requires_pin, geofence_required, geofence_radius_m }` — unit/flat lists are strictly hidden before Step 1 verification.
  - **Step 1 (Mandatory GPS + Mobile OTP):** `POST /api/v1/public/gate/otp/request` and `POST /api/v1/public/gate/otp/verify` enforce browser GPS coordinates within `site.geofence_radius_m` (`403 location_required` / `outside_gate_geofence`; optional `GATE_BYPASS_GEOFENCE=false` env flag for off-site dev) and verify OTP via pluggable `OTPProvider` (static dev OTP `121212`, rate-limited 5 failed tries/min, keeping `core.users.is_verified = false`). Only on success does `otp/verify` issue a signed `visitor_session_token` and return the non-vacant `units` list (plus `existing_name` / `is_returning_visitor` prefill).
  - **Steps 2–3:** Details (`Delivery`, `Visitor`, `Cab`, `Service`) + optional client-compressed live selfie upload (`POST /api/v1/public/gate/requests/photo`, JPEG/WEBP <= 500 KB into private `visitor-photos` bucket, returned via 15-min signed URLs to authorized occupants/guards) -> Flat selection -> `POST /api/v1/public/gate/requests` (enforcing valid `visitor_session_token` + GPS re-check).
- **Unit Self-Onboarding Invites (`/join/[code]`):** Authorized unit managers (`owner`/`admin`, `member_admin`, `tenant_admin` honoring role delegation) generate single- or multi-use invite links (`POST /api/v1/core/units/{unit_id}/invites`). Invitees preview non-PII flat metadata (`GET /api/v1/public/invites/{code}`), sign in/up inline, and atomically redeem (`POST /api/v1/core/invites/{code}/redeem`).
- **Guard Shift Handover Summary:** `GET /api/v1/gate/sites/{site_id}/summary` provides guards (and Super Admin, blocked `403` for non-super Society Admins) with live premises KPIs (`currently_inside_count`, `pending_approvals_count`, `today_checkins_count`, `today_checkouts_count`, `auto_checkouts_today`) and active on-premises visitor durations + 1-tap check-out.
- **Occupancy-Aware Notification Routing:** `core.ResolveUnitApprovalRecipients` inspects `core.units.occupancy_mode`:
  - `owner` → notifies active `member_admin` + `member` rows (`can_approve = true`, `notify_enabled = true`).
  - `tenant` → notifies **only** active `tenant_admin` + `tenant` rows (owners are excluded while rented).
  - `vacant` → blocks public visitor self-requests (`409 unit_vacant`).
- **60s Approval + Manual-Call Fallback + Atomic Decide:** Public QR visitor requests (`POST /api/v1/public/gate/requests`) set `approval_expires_at = now() + 60s`. Polling transitions expired pending requests to `timed_out` with `fallback_action: "call_member_for_manual_allow"`. Any authorized unit occupant can approve/reject via atomic `POST /api/v1/gate/passes/{pass_id}/decide` (works on both `pending` and `timed_out`; concurrent second responders receive `409 Conflict`).
- **6-Digit Pre-Approved Temp Codes & Multi-Unit Frequent Staff:**
  - Residents generate single-use 6-digit numeric codes (`POST /api/v1/gate/passes/preapprove`), redeemable via QR (`POST /api/v1/public/gate/redeem-code`) or the Guard Desk keypad (`POST /api/v1/gate/passes/verify-code`).
  - Regular staff (maids, cooks, drivers) receive reusable 6-digit passes (`POST /api/v1/gate/passes/frequent-staff`) linked to multiple flats via `gate.pass_units` with day/time `schedule` validation and non-blocking arrival notifications.
- **Strict Gate Privacy & Approval Isolation:**
  - Super Admins and Society/Workspace Admins (`owner`, `admin`, `manager`) receive `403 approval_restricted_to_occupants` if they attempt to approve/reject a unit's visitor pass unless they are personally an active authorized occupant of that unit or the pass's `host_user_id` (`can_decide = true`).
  - Society/Workspace Admins (non-Super Admin) receive `403 visitor_logs_restricted_request_export` on direct tenant visitor log listings and must submit an audited **Visitor Data Export Request** (`POST/GET /api/v1/gate/export-requests`) reviewed and fulfilled as CSV by Platform Super Admin (`GET/POST/download /api/v1/admin/gate-export-requests`).
- **Automatic Checkouts (`auto_midnight` & `auto_geofence`):**
  - A background worker checks out `checked_in` passes from prior local days based on `gate.sites.timezone` (`checkout_reason = 'auto_midnight'`).
  - The public visitor pass screen (`/gate/scan`) optionally reports geolocation pings (`POST /api/v1/public/gate/requests/{pass_id}/location`); 2 consecutive accurate readings (`accuracy_m <= 100`) outside `site.geofence_radius_m` automatically check out the pass (`checkout_reason = 'auto_geofence'`) and notify Guard Desk via SSE.
- **Notifications vs. Telemetry Boundary:**
  - **Web Push (VAPID) + SSE:** `core.SSEHub` and `core.WebPushNotifier` deliver real-time gate alerts and can be verified in one click via `POST /api/v1/core/push-subscriptions/test` (without Firebase Cloud Messaging).
  - **Firebase Analytics + Performance Monitoring:** Strictly used in `frontend/src/lib/firebase.ts` for client-side, no-PII telemetry (`trackEvent(...)`) and browser performance tracing.

### Restaurant Billing Financial Integrity & Floor Operations
- Store all monetary values as integer minor units (`BIGINT` paise—never `FLOAT`/`REAL`).
- Finalized GST invoices are immutable; cancellations/refunds create credit notes rather than `UPDATE`/`DELETE`.
- Maintain gap-free sequential invoice numbering per tenant per financial year.
- Enforce `Idempotency-Key` headers on order/bill/payment creation endpoints to prevent duplicate billing on flaky Wi-Fi.
- **Floor & Table Map (`pos.tables`):** Tables grouped by `floor_section` track live occupancy (`free`, `occupied`, `ready`) from active orders/KOTs and enforce duplicate-table protection unless overridden.
- **Variants & Modifiers:** Item variant pricing (`Half`/`Full`) and modifier add-ons (`price_delta_paise`) are resolved strictly in integer paise in Go and snapshotted onto `pos.order_items`.
- **Live KDS SSE + Reports:** `/api/v1/pos/kots/stream` broadcasts `kot_created`/`kot_updated` events to `/pos/kitchen`; `/api/v1/pos/outlets/{outlet_id}/z-report` and `/gstr1-export` provide integer-paise daily Z-Report reconciliation and CA-ready GSTR-1 CSV downloads.
- **Offline Outbox Queue & Role-Aware Overview:** `posOfflineQueue.ts` queues failed offline order/KOT POSTs in IndexedDB (with `localStorage` fallback) and replays them sequentially in FIFO order on reconnect with their original `Idempotency-Key`. `GET /api/v1/core/dashboard` powers the executive overview on `/` (with privacy-safe Gate aggregates), while operators (`guard`, `kitchen`, `cashier`, `viewer` with units) auto-route to their primary desk (bypassable via `?stay=1`).

### Design Language System (DLS) & Single-File i18n
- **Authoritative UI Spec:** See [`docs/DESIGN_SYSTEM.md`](docs/DESIGN_SYSTEM.md) for full typography, color, spacing, component, and localization rules.
- **Visual Direction:** Swiss-editorial minimalism inspired by [Tennis Club Website Profile](https://dribbble.com/shots/25237599-Tennis-Club-Website-Profile) — **`Arimo`** primary typeface (oversized tight-tracked display/page headings, inline dark-to-muted ink contrast) + **`IBM Plex Mono`** for codes/currency/receipts, pure white `#FFFFFF` canvases with hairline `1px` borders, generous whitespace (`4px` spacing grid), near-black `#0A0A0B` primary actions, and restrained clay terracotta `#E85D2A` accents (with a `compact` density mode for high-frequency POS/KDS/Guard desks).
- **DLS Folder (`frontend/src/lib/dls/`):** Centralized design tokens (`tokens.ts`, `tokens.css`), reusable Svelte 5 primitives (`PageHeader`, `Section`, `Card`, `Button`, `Badge`, `StatMetric`, `Input`, `Select`, `Textarea`, `Tabs`, `EmptyState`, `Modal`, `Drawer`, `DataTable`), and an internal `/dls` showcase route.
- **Single-File Copy (`frontend/src/lib/i18n/en.ts`):** All user-facing UI strings live in one strongly-typed locale dictionary accessed via `t(key, params?)` (`frontend/src/lib/i18n/index.ts`) so future languages (e.g., `hi.ts`, `mr.ts`) are a 1-file drop-in with zero hardcoded strings in `.svelte` templates.

---

## Repository Structure

```text
projectX/
├── .github/workflows/ci.yml     # CI: Go test/vet/build, SvelteKit check/build, Postman lint
├── Makefile
├── Makefile.mobile              # 1-command local/LAN/HTTPS-tunnel mobile testing runner
├── README.md
├── render.yaml                  # Optional Render Free blueprint for backend/Dockerfile
├── deploy/
│   ├── aws-bootstrap.sh         # Idempotent Ubuntu/Amazon Linux Docker+Caddy setup (ap-south-1)
│   ├── Caddyfile                # Auto-HTTPS reverse proxy with SSE flush_interval -1
│   └── docker-compose.prod.yml  # 1-command AWS Lightsail/EC2 Mumbai production stack
├── backend/                     # Go modular monolith (build first)
│   ├── Dockerfile               # Multi-stage Alpine image (CGO_ENABLED=0, non-root, tzdata)
│   ├── cmd/api/main.go          # HTTP server entrypoint
│   ├── internal/
│   │   ├── config/              # Env loading (Supabase + VAPID)
│   │   ├── db/                  # pgx pool, helpers & sqlc generated queries
│   │   ├── middleware/          # Supabase JWT auth, tenant context, idempotency
│   │   ├── core/                # Identity, tenants, units, unit memberships, invites, bulk import, notifier
│   │   ├── storage/             # Private Supabase Storage client + signed URL generator
│   │   └── modules/
│   │       ├── gate/            # Gate management + Zero-OTP v2 (QR, rate limit, codes, staff)
│   │       └── pos/             # Restaurant billing / GST POS module
│   └── go.mod
├── supabase/
│   └── migrations/              # Ordered SQL migrations (core, gate, pos)
├── postman/
│   ├── .postman/resources.yaml          # Postman Local Mode workspace manifest
│   ├── collections/Project X API/       # v3 YAML collection (.resources/definition.yaml + *.request.yaml)
│   └── environments/
│       └── Project X - Local.environment.yaml
└── frontend/                    # SvelteKit PWA + static SPA
    ├── static/
    │   ├── _headers             # Content-Type/no-cache rules for manifest & service workers
    │   ├── manifest.webmanifest # Standalone PWA manifest for iOS/Android Home Screen install
    │   ├── icons/               # PNG icons (192, 512, maskable-512, apple-touch-icon 180)
    │   ├── sw-push.js           # Service worker for VAPID Web Push notifications
    │   └── firebase-messaging-sw.js
    └── src/
        ├── lib/
        │   ├── api/             # Typed Go API client & DTOs (auto same-origin fallback)
        │   ├── components/      # AuthView, NotificationNudge, TenantLocationFields, ThermalReceipt, UserStatusBadge
        │   ├── firebase.ts      # SSR-safe Firebase Analytics + Performance helper
        │   ├── location.ts      # Decimal & Google Maps DMS coordinate parser + address/GPS helpers
        │   ├── notifications.ts # Shared browser Notification + Web Push (VAPID) store
        │   ├── posOfflineQueue.ts # IndexedDB/localStorage POS outbox queue with FIFO Idempotency-Key replay
        │   ├── url.ts           # Origin & scannable Gate QR URL builder
        │   └── stores/          # Session & active tenant store
        └── routes/
            ├── admin/           # Super Admin console
            ├── core/            # Core settings, memberships, Web Push test, /core/units bulk import & invites
            ├── gate/            # Passes, /gate/resident, /gate/guard, /gate/setup, public /gate/scan
            ├── join/[code]/     # Public self-onboarding unit invite link landing & auto-redemption
            ├── pass/[id]/       # Public QR pass card (SPA)
            └── pos/             # Floor/Order/KOT desk, /pos/kitchen (KDS SSE), /pos/invoices, /pos/reports (Z-Report & GSTR-1), /pos/setup
```

---

## Staging Launch Checklist & Deployment Guide

### 1. Push Code to a GitHub Repository
```bash
git remote add origin git@github.com:<your-org>/projectX.git
git push -u origin main
```
GitHub Actions (`.github/workflows/ci.yml`) automatically runs backend Go tests, SvelteKit `check` + `build`, and `make postman-lint` on pushes and PRs to `main`.

### 2. Frontend + PWA — Cloudflare Pages (`frontend/`)
Built as an installable standalone PWA + static SPA using `@sveltejs/adapter-static` (`fallback: 'index.html'`, zero Workers/Functions quota consumed) with `Content-Type: application/manifest+json` and `Cache-Control: no-cache` headers on `/manifest.webmanifest`, `/sw-push.js`, and `/firebase-messaging-sw.js` (`frontend/static/_headers`).

- **Root directory:** `frontend`
- **Build command:** `npm run build`
- **Build output directory:** `build`
- **Environment variables (Production & Preview):**
  - `PUBLIC_API_BASE_URL=https://api.yourdomain.com`
  - `PUBLIC_APP_URL=https://projectx.pages.dev` *(optional override; auto-falls back to `window.location.origin`)*
  - `PUBLIC_SUPABASE_URL=https://<supabase-project-ref>.supabase.co`
  - `PUBLIC_SUPABASE_PUBLISHABLE_KEY=<supabase-publishable-key>`
  - Optional (Firebase telemetry / FCM): `PUBLIC_FIREBASE_API_KEY`, `PUBLIC_FIREBASE_AUTH_DOMAIN`, `PUBLIC_FIREBASE_PROJECT_ID`, `PUBLIC_FIREBASE_STORAGE_BUCKET`, `PUBLIC_FIREBASE_MESSAGING_SENDER_ID`, `PUBLIC_FIREBASE_APP_ID`, `PUBLIC_FIREBASE_MEASUREMENT_ID`, `PUBLIC_FIREBASE_VAPID_KEY`

### 3. Backend — AWS Mumbai (`ap-south-1` Lightsail / EC2 + Caddy) or Render
`backend/Dockerfile` builds multi-arch static binaries (`linux/amd64` and `linux/arm64` for AWS Graviton `t4g.micro`).
1. Point your API domain's DNS `A` record to the instance IP and allow ports `80` and `443`.
2. Create `backend/.env` from `backend/.env.example` with production `DATABASE_URL` (Supabase pooler port `6543` auto-enables simple protocol), `SUPABASE_*`, `VAPID_*`, `GATE_BYPASS_GEOFENCE=false`, and comma-separated `CORS_ORIGINS`:
   ```env
   CORS_ORIGINS=https://projectx.pages.dev,http://localhost:5173
   ```
3. Run the idempotent AWS bootstrap script:
   ```bash
   API_DOMAIN=api.yourdomain.com ./deploy/aws-bootstrap.sh
   ```
- **Alternative (Render Free staging via `render.yaml`):** Connect the GitHub repo in Render → **New → Blueprint** using `render.yaml` (`backend/Dockerfile`, `/healthz` health check) and fill in `CORS_ORIGINS` (`https://projectx.pages.dev`), `DATABASE_URL`, `SUPABASE_*`, and `VAPID_*`.

### 4. Supabase Auth Redirect Allowlist
In **Supabase Dashboard → Authentication → URL Configuration**:
- Set **Site URL** to `https://projectx.pages.dev` (your Cloudflare Pages URL).
- Add `https://projectx.pages.dev/**` (and `http://localhost:5173/**` for local dev) under **Redirect URLs**.

---

## Local Quickstart

### 1. Environment Variables
Configure `backend/.env` (copy from `backend/.env.example`, never commit secrets):

```env
PORT=8080
ENV=development
SUPABASE_PROJECT_REF=<supabase-project-ref>
SUPABASE_URL=https://<supabase-project-ref>.supabase.co
SUPABASE_PUBLISHABLE_KEY=<supabase-publishable-key>
SUPABASE_SERVICE_ROLE_KEY=<supabase-service-role-key-for-private-visitor-photos>
SUPABASE_JWT_SECRET=<copy-from-supabase-dashboard-jwt-settings>
DATABASE_URL=postgresql://postgres:<db-password>@db.<supabase-project-ref>.supabase.co:5432/postgres
CORS_ALLOWED_ORIGINS=http://localhost:5173

# Web Push (VAPID) — generate with `npx web-push generate-vapid-keys`
VAPID_PUBLIC_KEY=<vapid-public-key>
VAPID_PRIVATE_KEY=<vapid-private-key>
VAPID_SUBJECT=mailto:admin@projectx.local
GATE_BYPASS_GEOFENCE=false
```

Configure `frontend/.env` (copy from `frontend/.env.example`, never commit secrets):

```env
PUBLIC_API_BASE_URL=http://localhost:8080
# Optional public origin override for scannable Gate QR links (leave blank to auto-use window.location.origin)
PUBLIC_APP_URL=
PUBLIC_SUPABASE_URL=https://<supabase-project-ref>.supabase.co
PUBLIC_SUPABASE_PUBLISHABLE_KEY=<supabase-publishable-key>

PUBLIC_FIREBASE_API_KEY=<firebase-api-key>
PUBLIC_FIREBASE_AUTH_DOMAIN=<project>.firebaseapp.com
PUBLIC_FIREBASE_PROJECT_ID=<project-id>
PUBLIC_FIREBASE_STORAGE_BUCKET=<project>.firebasestorage.app
PUBLIC_FIREBASE_MESSAGING_SENDER_ID=<sender-id>
PUBLIC_FIREBASE_APP_ID=<web-app-id>
PUBLIC_FIREBASE_MEASUREMENT_ID=G-XXXXXXXXXX
PUBLIC_FIREBASE_VAPID_KEY=<firebase-web-push-certificate-key>
```

### 2. Makefile Targets
- `make be-run` — Start the Go API server on `:8080`
- `make be-test` — Run Go unit tests, `go vet`, and `go build`
- `make be-test-integration` — Run live Postgres integration tests (`-tags=integration`)
- `make fe-dev` — Start SvelteKit dev server on `:5173`
- `make fe-check` — Run `svelte-check` and `vite build`
- `cd frontend && npm test` — Run frontend unit tests (`location.test.ts`, `posOfflineQueue.test.ts`)
- `make postman-lint` — Validate Postman v3 YAML collection & environment files
- `make db-seed-demo` — Wipe & seed demo data (`supabase/seed_demo.sql`)

### 3. One-Command Mobile Testing (`Makefile.mobile`)
Vite proxies `/api`, `/v1`, `/healthz`, and `/readyz` to `http://127.0.0.1:8080`, and the frontend client automatically falls back to same-origin requests when opened from a LAN IP or tunnel domain:
- `make -f Makefile.mobile tunnel` *(Recommended for real phone GPS geofence + Web Push + QR scanning)* — Starts Go API (`:8080`), SvelteKit (`:5173`), and `cloudflared tunnel --url http://localhost:5173` in one terminal and prints the live `https://*.trycloudflare.com` URL (open `<tunnel>/gate/guard` on laptop, then scan the QR with your phone camera). Requires `brew install cloudflared`.
- `make -f Makefile.mobile lan` — Detects your Mac Wi-Fi LAN IP (`en0`/`en1`), starts Go API + SvelteKit on `0.0.0.0:5173`, and prints clickable `http://<LAN_IP>:5173` links.
- `make -f Makefile.mobile dev` — Starts both Go API (`:8080`) and SvelteKit (`:5173`) together in one terminal for desktop dev.

---

## Supabase Setup

Create a Supabase project (PostgreSQL 15+), apply the SQL migrations (`core`, `gate`, `pos`), and populate `SUPABASE_PROJECT_REF`, `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY`, `SUPABASE_SERVICE_ROLE_KEY`, `SUPABASE_JWT_SECRET`, and `DATABASE_URL` in your local `.env` files.

---

## License

Licensed under the [MIT License](LICENSE).
