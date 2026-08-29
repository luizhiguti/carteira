# CLAUDE.md

Regras deste repositório. Leia antes de qualquer alteração.

## O que é

App de consolidação de carteira de investimentos alimentado por PDF do
relatório "Visão 360°" (BTG/AUVP Capital). Uso pessoal e familiar: 3 carteiras
independentes (eu, pai, mãe). Não é um produto público — ainda.

## Fluxo de trabalho (Spec Driven Development)

1. **Nunca comece a codar sem ler o spec da feature.** Os specs vivem em `specs/`.
2. Cada feature tem `spec.md` (o quê e por quê), `plan.md` (como) e `tasks.md`
   (checklist executável). Se o `plan.md` não existe, escreva antes de codar.
3. Ao concluir uma task, marque no `tasks.md` no mesmo commit.
4. **Se o spec estiver ambíguo ou errado, pare e pergunte.** Não improvise
   regra de negócio.
5. Decisão arquitetural que contradiz um spec vira ADR em `docs/adr/`.

## Stack

| Camada    | Escolha                                    |
|-----------|--------------------------------------------|
| Backend   | Go 1.23+, `net/http` (roteamento stdlib)   |
| DB        | PostgreSQL 16                              |
| Acesso DB | `pgx/v5` + `sqlc` (sem ORM)                |
| Migrations| `goose`                                    |
| Decimal   | `shopspring/decimal`                       |
| Frontend  | Next.js (App Router) + TypeScript + Tailwind |
| Testes    | `testing` stdlib + golden files            |

## Estrutura

```
cmd/api/                  entrypoint HTTP
internal/domain/          entidades e regras puras, zero I/O
internal/ingest/          interface SnapshotParser
internal/ingest/auvp360/  parser do PDF Visão 360°
internal/store/           queries geradas pelo sqlc + repositórios
internal/api/             handlers, DTOs, middleware
migrations/               SQL do goose
testdata/                 PDFs de fixture + golden JSON
web/                      Next.js
specs/                    specs SDD
docs/adr/                 decisões arquiteturais
```

## Convenções Go

- **Dinheiro nunca é `float64`.** Use `decimal.Decimal` em Go e `numeric(20,8)`
  no Postgres. Um `float64` em valor monetário é bug, não estilo.
- Erros sempre embrulhados com contexto: `fmt.Errorf("parse renda fixa: %w", err)`.
- `internal/domain` não importa nada de infra (sem `pgx`, sem `net/http`).
- Handler não contém regra de negócio — só decodifica, chama serviço, serializa.
- Nome de arquivo de teste espelha o testado: `parser.go` → `parser_test.go`.
- Não use `panic` fora de `main`.

## Convenções de dados

- Todo valor monetário persistido em **BRL**, com a `fx_rate` do snapshot
  guardada para permitir reconstruir o valor original em USD.
- Datas em `date` (sem timezone). O PDF é diário, hora não importa.
- Toda posição carrega sua própria `priced_at` — o PDF traz preços D-1 para
  renda variável e D0 para o resto. Não normalize isso, guarde como veio.

## Regras inegociáveis

**Nunca execute `git push`, `git commit --no-verify`, `gh pr create` ou
qualquer comando que publique.** Prepare o commit e pare. Quem publica é o
autor, revisando o diff antes. Isto vale mesmo quando o autor pedir — se
pedirem push, responda com o comando para ele rodar.

**Nunca escreva segredo em arquivo versionado.** Senha, token, chave de API,
string de conexão com credencial real, secret de sessão. Tudo em `.env`, que é
gitignored, com placeholder em `.env.example`.

**Dado financeiro real nunca entra no repositório.** Nem em fixture, nem em
exemplo de spec, nem em comentário, nem em mensagem de commit, nem em teste.
Valores em documentação são inventados e marcados como tais. Se precisar de um
número real para conferir algo, use um arquivo `*.local.md`, que é gitignored.

O golden test lê `testdata/*.pdf`, que **não** está versionado: se o arquivo não
existir, o teste faz `t.Skip`, não falha. Nunca "resolva" isso commitando o PDF.

**Toda query com dado de cliente é escopada por `account_id`.** Sem exceção,
inclusive em job, script de migração e query ad hoc. O repositório recebe o
`AccountID` como primeiro argumento e nunca o deriva de um parâmetro de rota
sem antes validar a membership. `assets` e `institutions` são referência
global e ficam de fora — são as duas únicas.

**Import é serviço, não handler.** Toda a orquestração — parse, reconciliação,
resolução de ativos, persistência — vive numa função de serviço que recebe
bytes e devolve resultado. O handler HTTP só decodifica multipart e serializa.
Isso existe para que ingestão por e-mail, pasta observada ou CLI reusem
exatamente o mesmo caminho, sem duplicar regra.

**`internal/ingest` não conhece persistência.** Nada de `pgx`, `store`,
`context` com conexão, nem `account_id`. Entrada: bytes do PDF. Saída: struct
com o snapshot parseado. Esse pacote precisa continuar extraível como
biblioteca ou serviço independente.

**Carteiras nunca são somadas.** Toda query agrega dentro de uma carteira —
por instituição, mercado ou classe. Nenhuma query, endpoint, tela ou export
combina valores de carteiras diferentes. Se você escreveu um `SUM` sem
`portfolio_id` no `WHERE`, é bug. Isso é regra de produto, não performance:
ver Não-objetivos em `specs/000-overview/spec.md`.

**Import que falha reconciliação não entra no banco.** As invariantes estão em
`specs/000-overview/spec.md`. Se os totais parseados não batem com os totais
impressos no PDF, o import falha inteiro com erro descritivo. Nunca importe
parcial, nunca "corrija" um valor para fechar a conta, nunca silencie o erro.

## Comandos

```bash
make dev        # docker compose up + api + web
make test       # go test ./... && npm test
make migrate    # goose up
make sqlc       # regenera queries
make golden     # regenera golden files (revise o diff!)
```
