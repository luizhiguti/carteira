-- Snapshots. Ordenação sempre por reference_date, nunca por imported_at
-- (specs/002, Ordem de chegada).

-- name: InsertSnapshot :one
insert into snapshots (
  account_id, portfolio_id, reference_date, generated_at, source_id,
  file_sha256, content_sha256, file_name, storage_key, total_gross,
  fx_rate, fx_rate_date, broker_account_masked, risk_profile, raw_text
) values (
  sqlc.arg(account_id), sqlc.arg(portfolio_id), sqlc.arg(reference_date),
  sqlc.narg(generated_at), sqlc.arg(source_id), sqlc.arg(file_sha256),
  sqlc.arg(content_sha256), sqlc.arg(file_name), sqlc.arg(storage_key),
  sqlc.arg(total_gross), sqlc.narg(fx_rate), sqlc.narg(fx_rate_date),
  sqlc.narg(broker_account_masked), sqlc.narg(risk_profile), sqlc.narg(raw_text)
)
returning id, imported_at;

-- name: GetSnapshot :one
-- Metadados, sem raw_text (pode passar de 1MB).
select id, account_id, portfolio_id, reference_date, generated_at, source_id,
       file_sha256, content_sha256, file_name, storage_key, total_gross,
       fx_rate, fx_rate_date, broker_account_masked, risk_profile,
       imported_at, superseded_at
  from snapshots
 where account_id = sqlc.arg(account_id)
   and id = sqlc.arg(id);

-- name: GetSnapshotByFileHash :one
-- Dedup de reenvio (409). Inclui superseded: reenviar o arquivo substituído
-- continua sendo duplicata (índice snapshots_file_hash).
select id, reference_date, superseded_at
  from snapshots
 where account_id = sqlc.arg(account_id)
   and portfolio_id = sqlc.arg(portfolio_id)
   and file_sha256 = sqlc.arg(file_sha256);

-- name: GetActiveSnapshotByDate :one
-- O snapshot que um import novo na mesma data substitui.
select id, content_sha256
  from snapshots
 where account_id = sqlc.arg(account_id)
   and portfolio_id = sqlc.arg(portfolio_id)
   and reference_date = sqlc.arg(reference_date)
   and superseded_at is null;

-- name: GetPreviousActiveSnapshot :one
-- O snapshot ativo imediatamente anterior a reference_date: insumo do
-- "unchanged_since" quando o content_sha256 bate.
select id, reference_date, content_sha256
  from snapshots
 where account_id = sqlc.arg(account_id)
   and portfolio_id = sqlc.arg(portfolio_id)
   and reference_date < sqlc.arg(reference_date)
   and superseded_at is null
 order by reference_date desc
 limit 1;

-- name: SupersedeSnapshot :execrows
-- Versionamento e soft delete. Zero linhas: não existe nesta account ou já
-- estava superseded.
update snapshots
   set superseded_at = now()
 where account_id = sqlc.arg(account_id)
   and id = sqlc.arg(id)
   and superseded_at is null;

-- name: ListActiveSnapshots :many
-- A série histórica: pontos reais, sem preenchimento de lacunas.
select id, reference_date, total_gross, content_sha256, imported_at
  from snapshots
 where account_id = sqlc.arg(account_id)
   and portfolio_id = sqlc.arg(portfolio_id)
   and superseded_at is null
 order by reference_date;
