-- +goose Up
create table memberships (
  account_id uuid not null references accounts(id),
  user_id    uuid not null references users(id),
  role       text not null default 'member',   -- owner | member
  created_at timestamptz not null default now(),
  primary key (account_id, user_id)
);

-- +goose Down
drop table memberships;
