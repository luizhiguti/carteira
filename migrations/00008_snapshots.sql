-- +goose Up
create table snapshots (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  portfolio_id   uuid not null,
  reference_date date not null,          -- campo "Atualização" do PDF
  generated_at   timestamptz,            -- "Gerado em" do PDF
  source_id      text not null references sources(id),
  file_sha256    text not null,          -- hash do arquivo; dedup de reenvio
  content_sha256 text not null,          -- hash das posições parseadas; detecta
                                         -- snapshots economicamente idênticos
  file_name      text not null,
  storage_key    text not null,          -- caminho do PDF original no Blobstore
  total_gross    numeric(20,8) not null,
  fx_rate        numeric(20,8),
  fx_rate_date   date,
  broker_account_masked text,            -- conta mascarada da capa do PDF
  risk_profile   text,
  raw_text       text,                   -- texto extraído, para debug
  imported_at    timestamptz not null default now(),
  superseded_at  timestamptz,
  unique (account_id, id),
  foreign key (account_id, portfolio_id) references portfolios (account_id, id)
);

create unique index snapshots_active_per_date
  on snapshots (portfolio_id, reference_date)
  where superseded_at is null;

create unique index snapshots_file_hash
  on snapshots (portfolio_id, file_sha256);

-- +goose Down
drop table snapshots;
