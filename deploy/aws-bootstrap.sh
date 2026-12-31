#!/usr/bin/env bash
set -euo pipefail

# Idempotent production/staging bootstrap script for AWS Mumbai (ap-south-1)
# Supports Ubuntu 22.04/24.04 and Amazon Linux 2023 (linux/amd64 and linux/arm64).
# Usage:
#   API_DOMAIN=api.yourdomain.com ./deploy/aws-bootstrap.sh

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
cd "${REPO_ROOT}"

if ! command -v docker >/dev/null 2>&1; then
  echo "Error: Docker is not installed." >&2
  echo "  Ubuntu:       sudo apt-get update && sudo apt-get install -y docker.io docker-compose-plugin && sudo systemctl enable --now docker" >&2
  echo "  Amazon Linux: sudo dnf install -y docker docker-compose-plugin && sudo systemctl enable --now docker" >&2
  exit 1
fi

if ! docker compose version >/dev/null 2>&1; then
  echo "Error: 'docker compose' plugin is missing. Install docker-compose-plugin and retry." >&2
  exit 1
fi

if ! docker info >/dev/null 2>&1; then
  echo "Error: Docker daemon is not accessible for user '$(whoami)'. Run with sudo or add user to the docker group." >&2
  exit 1
fi

if [[ ! -f "backend/.env" ]]; then
  echo "Error: backend/.env not found. Copy backend/.env.example -> backend/.env and set DATABASE_URL, SUPABASE_*, CORS_ORIGINS, and VAPID_*." >&2
  exit 1
fi

if [[ -z "${API_DOMAIN:-}" ]]; then
  echo "Error: API_DOMAIN is required (e.g. API_DOMAIN=api.yourdomain.com ./deploy/aws-bootstrap.sh)." >&2
  exit 1
fi

echo "==> Building and starting Project X API + Caddy (${API_DOMAIN})..."
API_DOMAIN="${API_DOMAIN}" docker compose -f deploy/docker-compose.prod.yml up -d --build

echo "==> Waiting for internal API healthcheck (/healthz)..."
for i in $(seq 1 24); do
  if docker compose -f deploy/docker-compose.prod.yml exec -T api wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1; then
    break
  fi
  sleep 2
done

echo "==> Internal API readiness:"
docker compose -f deploy/docker-compose.prod.yml exec -T api wget -qO- http://127.0.0.1:8080/healthz && echo ""
docker compose -f deploy/docker-compose.prod.yml exec -T api wget -qO- http://127.0.0.1:8080/readyz && echo ""

echo "==> Verifying public HTTPS endpoint (${API_DOMAIN})..."
if curl -fsS "https://${API_DOMAIN}/healthz" >/dev/null 2>&1 && curl -fsS "https://${API_DOMAIN}/readyz" >/dev/null 2>&1; then
  echo "Public HTTPS healthy: https://${API_DOMAIN}/healthz & /readyz"
else
  echo "Warning: https://${API_DOMAIN}/healthz not yet reachable (DNS propagation or Caddy ACME certificate issuance may still be in progress)."
  echo "Check Caddy logs with: docker compose -f deploy/docker-compose.prod.yml logs -f caddy"
fi
