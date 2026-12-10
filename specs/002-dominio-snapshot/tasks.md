# 002 — Tasks

## Migrations

- [x] `00001`–`00011`: uma tabela por arquivo, DDL do `spec.md`, `Up` e `Down`
- [x] `00012_seed.sql`: account, 3 usuários placeholder, 3 carteiras, `AUVP_360`
- [x] `make migrate` sobe; `make migrate-down` até zero e sobe de novo

## sqlc

- [x] `sqlc.yaml`: `date`/`timestamptz` → `time.Time`, `sql_driver`, slices vazias
- [x] `internal/store/pool.go` com `pgx-shopspring-decimal` no `AfterConnect`
- [x] Queries: portfolios, reference, snapshots, positions, stock_lending,
      import_warnings
- [x] `make sqlc` sem erro; código gerado versionado

## Testes

- [x] Lint de escopo: `account_id` em toda query de tabela de cliente, `sum`
      só com `portfolio_id`/`snapshot_id`
- [x] Harness `storetest`: banco descartável, migrations via goose, skip sem
      `DATABASE_URL`
- [x] Migrations: up → down até zero → up
- [x] Seed presente
- [x] FK composta rejeita `account_id` inconsistente
- [x] Índices únicos: ativo por data, hash de arquivo, supersede libera a data
- [x] Ida e volta de `decimal.Decimal` sem perda (14 e 8 casas)
- [x] Isolamento: outra account não lê nada
- [x] Histórico por `reference_date` com inserts fora de ordem
- [x] CI com serviço `postgres:16` (roda no primeiro push)
