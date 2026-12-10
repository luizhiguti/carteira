-- Posições. Imutáveis: correção é um import novo (specs/002).

-- name: InsertPositions :copyfrom
-- Sem WHERE: o account_id de cada linha é conferido pela FK composta contra
-- o snapshot.
insert into positions (
  account_id, snapshot_id, asset_id, institution_id, quantity, price,
  gross_value, net_value, avg_price, cost_basis, liquidity_band, strategy,
  priced_at, redemption_text, inferred
) values (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
);

-- name: ListPositions :many
select p.id, p.quantity, p.price, p.gross_value, p.net_value, p.avg_price,
       p.cost_basis, p.liquidity_band, p.strategy, p.priced_at,
       p.redemption_text, p.inferred,
       a.id as asset_id, a.asset_key, a.ticker, a.name as asset_name,
       a.market, a.asset_type, a.currency, a.exchange, a.issuer,
       a.maturity, a.rate_text,
       i.id as institution_id, i.slug as institution_slug,
       i.name as institution_name, i.is_offshore
  from positions p
  join assets a on a.id = p.asset_id
  join institutions i on i.id = p.institution_id
 where p.account_id = sqlc.arg(account_id)
   and p.snapshot_id = sqlc.arg(snapshot_id)
 order by p.gross_value desc, a.asset_key, i.slug;
