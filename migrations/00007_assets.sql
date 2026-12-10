-- +goose Up
-- Referência global, sem account_id: asset_key é derivada deterministicamente,
-- então duas accounts com o mesmo ativo compartilham a linha (specs/002).
create table assets (
  id          uuid primary key default gen_random_uuid(),
  asset_key   text not null unique,
  ticker      text,
  name        text not null,
  market      text not null,   -- RENDA_FIXA, RENDA_VARIAVEL, INTERNACIONAL, CRIPTO, CONTA_CORRENTE, FUNDOS, TRANSITO
  asset_type  text not null,   -- ACAO, FII, ETF, CDB, LCA, RDB, TESOURO_DIRETO, FUNDO, CRIPTO, CONTA_CORRENTE
  currency    text not null default 'BRL',
  exchange    text,
  issuer      text,
  maturity    date,
  rate_text   text,            -- 'CDI', 'IPCA + 6,83%', '14,80% a.a.' — como veio
  created_at  timestamptz not null default now()
);

-- +goose Down
drop table assets;
