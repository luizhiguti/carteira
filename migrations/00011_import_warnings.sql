-- +goose Up
create table import_warnings (
  id          uuid primary key default gen_random_uuid(),
  account_id  uuid not null references accounts(id),
  snapshot_id uuid not null,
  code        text not null,             -- S1, S2, IMPLAUSIBLE_MATURITY
  message     text not null,
  foreign key (account_id, snapshot_id) references snapshots (account_id, id) on delete cascade
);

create index import_warnings_snapshot on import_warnings (snapshot_id);

-- +goose Down
drop table import_warnings;
