# 002 — Plano técnico

Etapa 5 do `PASSOS.md`: o banco. Migrations, seed, queries e `sqlc`. O serviço
de import (Etapa 6) e as visões agregadas da API (Etapa 7) ficam de fora — este
plano entrega o schema e as queries que eles vão consumir.

## Escopo

Entra:

- Migrations goose do schema do `spec.md`, uma tabela por arquivo, em ordem de
  dependência, cada uma com `Up` e `Down`.
- Migration de seed: uma account, três usuários, três carteiras, a fonte
  `AUVP_360`.
- Queries do caminho de import (lookup de duplicata, versionamento, inserts) e
  as leituras diretas de um snapshot (metadados, posições, aluguel, warnings,
  histórico).
- Pool `pgx` com `decimal.Decimal` registrado.
- Testes: lint de escopo sobre as queries e testes de integração contra
  Postgres.

Fica para depois:

- Repositório/serviço que orquestra a transação de import — Etapa 6
  (`internal/ingest/service.go`, regra "Import é serviço").
- Queries de agregação (`overview`, `top-assets`, `by-market`), `nearest`,
  `maturities` e `diff` — Etapa 7, junto com os contratos do `specs/003`, que
  ainda é rascunho.
- Usuários e sessão (login por e-mail, tabela de sessões) — Etapa 7.

## Migrations

`migrations/`, numeração sequencial (`00001_…`), uma tabela por arquivo:

```
00001_accounts.sql
00002_users.sql
00003_memberships.sql
00004_sources.sql
00005_portfolios.sql
00006_institutions.sql
00007_assets.sql
00008_snapshots.sql
00009_positions.sql
00010_stock_lending_contracts.sql
00011_import_warnings.sql
00012_seed.sql
```

O DDL é o do `spec.md`, sem acréscimo. `gen_random_uuid()` é nativo no
Postgres 13+: sem extensão. Cada `Down` faz `drop table` da sua tabela; a ordem
reversa do goose cuida das dependências.

### Seed

O repositório é público (ADR 0004): o seed não pode ter e-mail nem senha reais.

- UUIDs fixos, para o `Down` apagar exatamente o que o `Up` criou.
- Account `Família`; carteiras `Eu`, `Pai`, `Mãe` com cadência `MONTHLY`.
- Usuários com e-mail `eu@example.invalid`, `pai@example.invalid`,
  `mae@example.invalid` (`.invalid` é reservado, RFC 2606) e
  `password_hash = '!'` — nenhuma senha casa com ele, então ninguém loga até a
  Etapa 7 trazer um comando local que grava e-mail e hash reais direto no
  banco.
- Memberships: `eu` como `owner`, pai e mãe como `member` (papéis não são
  verificados no MVP).
- `sources`: `('AUVP_360', 'Visão 360° — BTG/AUVP Capital', 'auvp360', true)`.

## sqlc

`sqlc.yaml` já mapeia `numeric` → `decimal.Decimal`/`NullDecimal` e `uuid` →
`uuid.UUID`. Acrescenta:

- `date` e `timestamptz` → `time.Time` (anulável: `*time.Time`). O default do
  pgx/v5 é `pgtype.Date`, que vazaria tipo de infra para quem consome.
- `sql_driver: github.com/jackc/pgx/v5`, exigido por `:copyfrom`.
- `emit_empty_slices: true`: lista vazia serializa `[]`, não `null`.

### Pool

`internal/store/pool.go` — `NewPool(ctx, url)` com `AfterConnect` registrando
`pgx-shopspring-decimal`. Sem isso o pgx não sabe ler `numeric` para
`decimal.Decimal`.

## Queries

`internal/store/queries/`, um arquivo por área. Convenção: `account_id` é
sempre o primeiro parâmetro (`sqlc.arg(account_id)`), e o único jeito de
chegar a dado de cliente.

| Arquivo | Queries |
|---|---|
| `portfolios.sql` | `GetPortfolio(account_id, id)`, `ListPortfolios(account_id)` |
| `reference.sql` | `UpsertInstitution`, `UpsertAsset`, `GetSource` |
| `snapshots.sql` | `InsertSnapshot`, `GetSnapshot`, `GetSnapshotByFileHash`, `GetActiveSnapshotByDate`, `GetPreviousActiveSnapshot`, `SupersedeSnapshot`, `ListActiveSnapshots` |
| `positions.sql` | `InsertPositions` (`:copyfrom`), `ListPositions` (com ativo e instituição) |
| `stock_lending.sql` | `InsertStockLendingContracts` (`:copyfrom`), `ListStockLendingContracts` |
| `import_warnings.sql` | `InsertImportWarnings` (`:copyfrom`), `ListImportWarnings` |

Notas:

- `GetPortfolio` é a validação de membership da rota: `portfolio_id` de outra
  account não retorna linha, e a API traduz isso em 404.
- `GetSnapshotByFileHash` olha também os snapshots superseded: reenviar o
  arquivo que foi substituído continua sendo 409 (índice
  `snapshots_file_hash`).
- `GetPreviousActiveSnapshot` é o snapshot ativo de maior `reference_date`
  anterior ao novo — insumo do `unchanged_since`. Ordena por `reference_date`,
  nunca por `imported_at`.
- `ListActiveSnapshots` é a série histórica do spec: ativos, por
  `reference_date`, sem preenchimento.
- `UpsertAsset`/`UpsertInstitution` devolvem o id existente quando a chave já
  existe e **não** sobrescrevem atributos. Ponto aberto para a Etapa 6: o nome
  de um ETF pode mudar entre relatórios, e "primeiro import vence" depende da
  ordem de chegada — o spec exige que a ordem não importe.
- `:copyfrom` não tem `WHERE`; o `account_id` das linhas é garantido pelas FKs
  compostas contra o snapshot.

## Testes

### Lint de escopo (sem banco, roda sempre)

`internal/store/queries_test.go` lê cada `-- name:` de
`internal/store/queries/*.sql` (mitigação prevista no ADR 0003):

- Query que toca tabela de cliente (`accounts`, `memberships`, `portfolios`,
  `snapshots`, `positions`, `stock_lending_contracts`, `import_warnings`) tem
  `account_id` no `WHERE` — ou na lista de colunas, se for `INSERT`/`COPY`.
- Query com `sum(` tem `portfolio_id` ou `snapshot_id` no `WHERE` (carteiras
  nunca são somadas). Nenhuma query desta etapa agrega; a regra fica pronta
  para a Etapa 7.

### Integração (precisa de Postgres)

`internal/store/storetest` cria um banco descartável
(`carteira_test_<aleatório>`) a partir de `DATABASE_URL`, aplica as migrations
via `goose.NewProvider` e o derruba no fim. Sem `DATABASE_URL`, os testes fazem
`t.Skip`. Com `DATABASE_URL` definida e banco inacessível, falham: quem
configurou o banco quer saber que ele caiu.

Casos:

- Migrations sobem, descem até zero e sobem de novo.
- Seed: uma account, três carteiras, fonte `AUVP_360`.
- FK composta rejeita posição com `account_id` diferente do do snapshot, e
  snapshot com `account_id` diferente do da carteira.
- Índices únicos: segundo snapshot ativo na mesma data falha; o mesmo após
  `SupersedeSnapshot` entra. Mesmo `file_sha256` na mesma carteira falha.
- `decimal.Decimal` faz ida e volta sem perda: 14 casas em `quantity`, 8 em
  valores.
- Isolamento: com o `account_id` de outra account, toda leitura volta vazia.
- `ListActiveSnapshots` ordena por `reference_date` mesmo com inserts fora de
  ordem.

### CI

`.github/workflows/ci.yml` ganha um serviço `postgres:16` e `DATABASE_URL`,
para que os testes de integração rodem sempre no CI.
