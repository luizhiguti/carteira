# 003 — API de consulta

> Rascunho. Revisar contratos antes de implementar.

## Convenções

- REST sobre JSON, `net/http` do stdlib com roteamento por método e path.
- Valores monetários serializados como **string decimal** (`"158830.60"`),
  nunca `number` — JSON number é float64 e perde precisão.
- Percentuais são calculados no backend e enviados como string com 4 casas.
- Datas em ISO 8601 (`2026-08-07`).
- Auth por cookie `HttpOnly` com sessão em Postgres. Três usuários; JWT e
  refresh token são complexidade sem retorno aqui.
- Autorização em duas etapas, sempre nessa ordem: a sessão resolve o
  `account_id` do usuário via `memberships`; o `portfolio_id` da rota é
  validado como pertencente àquela account. Um `portfolio_id` de outra account
  retorna **404**, nunca 403 — 403 confirma que o recurso existe.
- O `account_id` **nunca** vem do cliente. Nem em query string, nem em header,
  nem em body. Vem sempre da sessão.
- Papéis (`owner`, `member`) existem no schema mas não são verificados no MVP:
  todo membro pode tudo dentro da sua account.

## Endpoints

### Snapshots

```
POST   /api/portfolios/{pid}/snapshots        upload multipart, 1..N PDFs
GET    /api/portfolios/{pid}/snapshots        lista (data, total, importado em)
GET    /api/snapshots/{sid}                   metadados + warnings
DELETE /api/snapshots/{sid}                   soft delete via superseded_at
```

O upload aceita **múltiplos arquivos na mesma requisição**. Backfill de um ano
de PDFs de uma vez é caso normal — quem começa a usar hoje pode ter arquivos
guardados, e quem sobe mensalmente pode acumular.

Cada arquivo é processado de forma independente e transacionalmente isolada:
um falhar não impede os outros. A resposta é **207** com um resultado por
arquivo. Ordem de envio é irrelevante — snapshots são chaveados por
`reference_date`, e subir março depois de junho produz o mesmo estado final.

Por arquivo: **201** com resumo, **409** se o `file_sha256` já existe,
**422** com a lista de invariantes violadas se a reconciliação falhar. Quando
o `content_sha256` bate com o snapshot anterior, ainda é **201**, mas com
`"unchanged_since": "2026-08-06"` no corpo — é observação válida, não erro.

Exemplo de falha de reconciliação:

```json
{
  "error": "reconciliation_failed",
  "violations": [
    {
      "rule": "H4",
      "description": "Σ(ações) + Σ(FIIs) + Σ(aluguel) = mercado Renda Variável",
      "expected": "60256.00",
      "actual": "60255.74",
      "difference": "0.26"
    }
  ]
}
```

### Visões da carteira

Todo endpoint abaixo opera sobre **uma** carteira. `{pid}` é obrigatório.

```
GET /api/portfolios/{pid}/overview?date=latest
    → total, por mercado, por instituição, por classe, por liquidez
    → cada grupo com valor e percentual

GET /api/portfolios/{pid}/positions?date=latest&market=&institution=&q=
    → posições achatadas, com % do patrimônio total

GET /api/portfolios/{pid}/top-assets?date=latest&limit=10
    → ranking por gross_value cruzando mercados

GET /api/portfolios/{pid}/history
    → [{ reference_date, total_gross, unchanged }], ordenado por reference_date,
      sem preenchimento de lacunas

GET /api/portfolios/{pid}/nearest?date=2026-07-07
    → snapshot mais próximo da data pedida, com o desvio real em dias

GET /api/portfolios/{pid}/history/by-market
    → mesma série, quebrada por mercado, para gráfico de área empilhada

GET /api/portfolios/{pid}/maturities?within_days=365
    → renda fixa ordenada por vencimento

GET /api/snapshots/{a}/diff/{b}
    → { added[], removed[], quantity_changed[], price_only[] }

GET /api/portfolios
    → carteiras que o usuário pode acessar, para o seletor
```

Não existe endpoint que agregue mais de uma carteira. `GET /api/portfolios`
devolve a lista para o seletor, sem valores — só id e nome. Diff entre
snapshots de carteiras diferentes retorna **400**.

`date=latest` é o default em toda visão. Aceitar também `date=2026-08-07`.

## Regras

- `overview` e `positions` nunca inventam número: se o snapshot não tem uma
  dimensão (ex.: carteira sem cripto), o grupo simplesmente não aparece.
- `top-assets` soma posições do mesmo `asset_id` em instituições diferentes.
- `history` com um único ponto retorna um único ponto. O front lida com isso.
- **Comparação com "N dias atrás" nunca assume que existe snapshot naquela
  data.** Usa `nearest` e devolve o desvio: pedir 30 dias e receber um snapshot
  de 34 dias atrás é o normal. A resposta carrega `actual_days` e a UI mostra
  esse número, não o pedido. Sem snapshot dentro de uma janela razoável
  (2× a cadência declarada), a comparação simplesmente não é oferecida.
- Nada é anualizado no MVP. Amostragem irregular não sustenta taxa anualizada,
  e um número errado com aparência de precisão é pior que número nenhum.
- Ordenação sempre por `reference_date`, nunca por `imported_at`.
- Toda resposta de visão inclui `reference_date` e `stale_days` (dias desde a
  última atualização) — é o que alimenta o badge de cadência.

## Fora de escopo no MVP

Paginação (nenhuma carteira aqui passa de ~50 posições), rate limiting,
webhooks, versionamento de API.
