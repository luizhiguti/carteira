-- +goose Up
create table positions (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  snapshot_id    uuid not null,
  asset_id       uuid not null references assets(id),
  institution_id uuid not null references institutions(id),
  quantity       numeric(30,14) not null,
  price          numeric(20,8),
  gross_value    numeric(20,8) not null,
  net_value      numeric(20,8),
  avg_price      numeric(20,8),          -- só ETF internacional
  cost_basis     numeric(20,8),          -- ETF internacional e cripto
  liquidity_band text,                   -- D0_D1, D2_D5, ACIMA_5_ANOS, TRANSITO
  strategy       text,                   -- PRE_FIXADO, INFLACAO, POS_FIXADO, RENDA_VARIAVEL, ALTERNATIVO
  priced_at      date not null,          -- coluna "Atualização" da linha
  redemption_text text,                  -- prazo de resgate do fundo como impresso: 'D+1'
  inferred       boolean not null default false, -- conta corrente sem tabela no PDF, valor do resumo (specs/000)
  foreign key (account_id, snapshot_id) references snapshots (account_id, id) on delete cascade
);

create index positions_snapshot on positions (snapshot_id);
create index positions_asset on positions (asset_id);
create index positions_account on positions (account_id);

-- +goose Down
drop table positions;
