-- +goose Up
create table portfolios (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  name           text not null,
  target_cadence text not null default 'MONTHLY',  -- DAILY | WEEKLY | MONTHLY | AD_HOC
  created_at     timestamptz not null default now(),
  unique (account_id, id)              -- alvo das FKs compostas (specs/002, Notas)
);

create index portfolios_account on portfolios (account_id);

-- +goose Down
drop table portfolios;
