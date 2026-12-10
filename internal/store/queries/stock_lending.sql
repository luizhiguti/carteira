-- Aluguel de ações: contrato, não posição. Só net_result entra em H4.

-- name: InsertStockLendingContracts :copyfrom
insert into stock_lending_contracts (
  account_id, snapshot_id, asset_id, institution_id, quantity, side,
  operation_date, maturity_date, annual_rate, reference_value,
  transfer_value, contracted_value, net_result
) values (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
);

-- name: ListStockLendingContracts :many
select c.id, c.quantity, c.side, c.operation_date, c.maturity_date,
       c.annual_rate, c.reference_value, c.transfer_value,
       c.contracted_value, c.net_result,
       a.id as asset_id, a.asset_key, a.ticker,
       i.id as institution_id, i.slug as institution_slug,
       i.name as institution_name
  from stock_lending_contracts c
  join assets a on a.id = c.asset_id
  join institutions i on i.id = c.institution_id
 where c.account_id = sqlc.arg(account_id)
   and c.snapshot_id = sqlc.arg(snapshot_id)
 order by c.operation_date, a.asset_key;
