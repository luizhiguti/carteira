.PHONY: help db-up db-down db-logs migrate migrate-down sqlc test golden spike api web dev

-include .env
export

help:
	@grep -E '^[a-zA-Z-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

db-up:      ## sobe o Postgres
	docker compose up -d db
	@until docker compose exec -T db pg_isready -U carteira -d carteira >/dev/null 2>&1; do sleep 1; done
	@echo "db pronto em localhost:5433"

db-down:    ## derruba o Postgres (mantém o volume)
	docker compose down

db-logs:
	docker compose logs -f db

migrate:    ## aplica migrations
	goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir migrations postgres "$(DATABASE_URL)" down

sqlc:       ## regenera as queries tipadas
	sqlc generate

test:       ## roda os testes
	go test ./... -race

golden:     ## regenera golden files (REVISE O DIFF)
	go test ./internal/ingest/... -update

spike:      ## roda o spike da Fase 0
	go run ./cmd/spike testdata/fixture-sintetica.pdf

api:        ## sobe a API
	go run ./cmd/api

web:        ## sobe o frontend
	cd web && npm run dev

dev: db-up  ## db + api (rode 'make web' noutro terminal)
	$(MAKE) api
