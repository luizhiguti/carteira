-- +goose Up
-- Referência global, sem account_id (specs/002).
create table institutions (
  id   uuid primary key default gen_random_uuid(),
  slug text not null unique,   -- BTG_INVESTIMENTOS, NUBANK
  name text not null,
  is_offshore boolean not null default false
);

-- +goose Down
drop table institutions;
