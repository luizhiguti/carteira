-- +goose Up
-- Aluguel de ações não é posição patrimonial: as ações emprestadas já estão em
-- positions. Só net_result entra na invariante H4 (specs/002).
create table stock_lending_contracts (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  snapshot_id    uuid not null,
  asset_id       uuid not null references assets(id),
  institution_id uuid not null references institutions(id),
  quantity       numeric(30,14) not null,
  side           text not null,          -- DOADOR, TOMADOR
  operation_date date not null,
  maturity_date  date not null,
  annual_rate    numeric(10,6),
  reference_value numeric(20,8),
  transfer_value numeric(20,8),          -- "Valor de repasse"
  contracted_value numeric(20,8),
  net_result     numeric(20,8) not null,
  foreign key (account_id, snapshot_id) references snapshots (account_id, id) on delete cascade
);

create index stock_lending_contracts_snapshot on stock_lending_contracts (snapshot_id);

-- +goose Down
drop table stock_lending_contracts;
