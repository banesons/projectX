.PHONY: be-run be-test be-test-integration fe-dev fe-check postman-lint db-seed-demo

be-run:
	cd backend && go run ./cmd/api

be-test:
	cd backend && go test -v ./... && go vet ./... && go build ./...

be-test-integration:
	cd backend && go test -v -tags=integration ./internal/integration/...

fe-dev:
	cd frontend && npm run dev

fe-check:
	cd frontend && npm run check && npm run build

postman-lint:
	@python3 -c "import os, yaml; files=[os.path.join(r,f) for r,_,fs in os.walk('postman') for f in fs]; bad=[p for p in files if p.endswith('.json')]; assert not bad, f'Legacy JSON not supported: {bad}'; yfiles=[p for p in files if p.endswith(('.yaml','.yml'))]; docs={p: yaml.safe_load(open(p, encoding='utf-8')) for p in yfiles}; assert all(isinstance(d, dict) for d in docs.values()); defs=[p for p,d in docs.items() if os.path.basename(p)=='definition.yaml']; reqs=[p for p,d in docs.items() if p.endswith('.request.yaml')]; envs=[p for p,d in docs.items() if p.endswith('.environment.yaml')]; assert all(d.get('\$$kind')=='collection' for d in (docs[p] for p in defs)); assert all(d.get('\$$kind')=='http-request' and d.get('method') and d.get('url') and isinstance(d.get('order'), (int, float)) for d in (docs[p] for p in reqs)); assert all(d.get('name') and isinstance(d.get('values'), list) for d in (docs[p] for p in envs)); assert defs and reqs and envs, f'Missing v3 files: defs={len(defs)} reqs={len(reqs)} envs={len(envs)}'; print(f'Postman v3 YAML valid ({len(defs)} definitions, {len(reqs)} requests, {len(envs)} environments)')"

db-seed-demo:
	@if [ -f backend/.env ]; then set -a; . ./backend/.env; set +a; fi; \
	psql "$$DATABASE_URL" -v ON_ERROR_STOP=1 -f supabase/seed_demo.sql
