-- +goose Up
-- Registro de fontes de import. Hoje só AUVP_360; cada fonte carrega o id do
-- seu parser e o conjunto de invariantes que valem para ela.
create table sources (
  id         text primary key,        -- AUVP_360
  name       text not null,
  parser_id  text not null,
  enabled    boolean not null default true
);

-- +goose Down
drop table sources;
