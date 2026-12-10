-- +goose Up
-- Seed do MVP: uma account, três usuários, três carteiras, a fonte AUVP_360.
--
-- Repositório público (ADR 0004): nada aqui é real. Os e-mails usam o TLD
-- reservado .invalid (RFC 2606) e password_hash '!' não casa com senha
-- nenhuma — ninguém loga até as credenciais reais serem gravadas localmente,
-- direto no banco (Etapa 7). UUIDs fixos para o Down apagar só o que o Up criou.
insert into accounts (id, name) values
  ('00000000-0000-4000-8000-000000000001', 'Família');

insert into users (id, email, name, password_hash) values
  ('00000000-0000-4000-8000-000000000011', 'eu@example.invalid',  'Eu',  '!'),
  ('00000000-0000-4000-8000-000000000012', 'pai@example.invalid', 'Pai', '!'),
  ('00000000-0000-4000-8000-000000000013', 'mae@example.invalid', 'Mãe', '!');

insert into memberships (account_id, user_id, role) values
  ('00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000011', 'owner'),
  ('00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000012', 'member'),
  ('00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000013', 'member');

insert into portfolios (id, account_id, name, target_cadence) values
  ('00000000-0000-4000-8000-000000000021', '00000000-0000-4000-8000-000000000001', 'Eu',  'MONTHLY'),
  ('00000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-000000000001', 'Pai', 'MONTHLY'),
  ('00000000-0000-4000-8000-000000000023', '00000000-0000-4000-8000-000000000001', 'Mãe', 'MONTHLY');

insert into sources (id, name, parser_id) values
  ('AUVP_360', 'Visão 360° — BTG/AUVP Capital', 'auvp360');

-- +goose Down
-- Só o que o Up criou. Se já houver snapshot importado, as FKs fazem o Down
-- falhar em vez de apagar dado — de propósito.
delete from sources where id = 'AUVP_360';
delete from portfolios where id in (
  '00000000-0000-4000-8000-000000000021',
  '00000000-0000-4000-8000-000000000022',
  '00000000-0000-4000-8000-000000000023');
delete from memberships
 where account_id = '00000000-0000-4000-8000-000000000001'
   and user_id in (
     '00000000-0000-4000-8000-000000000011',
     '00000000-0000-4000-8000-000000000012',
     '00000000-0000-4000-8000-000000000013');
delete from users where id in (
  '00000000-0000-4000-8000-000000000011',
  '00000000-0000-4000-8000-000000000012',
  '00000000-0000-4000-8000-000000000013');
delete from accounts where id = '00000000-0000-4000-8000-000000000001';
