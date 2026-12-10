-- Carteiras. account_id vem da sessão, nunca do cliente (specs/003).

-- name: GetPortfolio :one
-- Validação da rota: portfolio_id de outra account não retorna linha, e a
-- API responde 404, nunca 403.
select id, account_id, name, target_cadence, created_at
  from portfolios
 where account_id = sqlc.arg(account_id)
   and id = sqlc.arg(id);

-- name: ListPortfolios :many
-- Lista para o seletor: só id, nome e cadência, nunca valores.
select id, name, target_cadence
  from portfolios
 where account_id = sqlc.arg(account_id)
 order by created_at, name;
