-- +goose Up
-- Limite de tenancy (ADR 0003). Hoje existe uma só.
create table accounts (
  id         uuid primary key default gen_random_uuid(),
  name       text not null,
  created_at timestamptz not null default now()
);

-- +goose Down
drop table accounts;
