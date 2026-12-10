-- Dados de referência globais: institutions e assets não têm account_id
-- (specs/002) e são as duas únicas exceções ao escopo. sources é o registro
-- de parsers, sem dado de cliente.

-- name: UpsertInstitution :one
-- Devolve o id da instituição, criando-a se não existe. Não sobrescreve
-- atributos de uma linha existente.
insert into institutions (slug, name, is_offshore)
values (sqlc.arg(slug), sqlc.arg(name), sqlc.arg(is_offshore))
on conflict (slug) do update set slug = excluded.slug
returning id;

-- name: UpsertAsset :one
-- Devolve o id do ativo pela asset_key, criando-o se não existe. Não
-- sobrescreve atributos: ver ponto aberto em specs/002/plan.md.
insert into assets (
  asset_key, ticker, name, market, asset_type, currency,
  exchange, issuer, maturity, rate_text
) values (
  sqlc.arg(asset_key), sqlc.narg(ticker), sqlc.arg(name), sqlc.arg(market),
  sqlc.arg(asset_type), sqlc.arg(currency), sqlc.narg(exchange),
  sqlc.narg(issuer), sqlc.narg(maturity), sqlc.narg(rate_text)
)
on conflict (asset_key) do update set asset_key = excluded.asset_key
returning id;

-- name: GetSource :one
select id, name, parser_id, enabled
  from sources
 where id = sqlc.arg(id);
