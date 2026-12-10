-- Warnings de invariantes soft (S1, S2) e anomalias da fonte.

-- name: InsertImportWarnings :copyfrom
insert into import_warnings (account_id, snapshot_id, code, message)
values ($1, $2, $3, $4);

-- name: ListImportWarnings :many
select id, code, message
  from import_warnings
 where account_id = sqlc.arg(account_id)
   and snapshot_id = sqlc.arg(snapshot_id)
 order by code, id;
