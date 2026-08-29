# PASSOS.md — do zero ao primeiro import

Ordem importa. A Etapa 3 é um portão: se ela falhar, o plano muda antes de você
ter escrito código que seria jogado fora.

---

## Etapa 0 — Repo com os specs, antes de qualquer código

```bash
mkdir carteira && cd carteira
git init
```

Copie para dentro: `CLAUDE.md`, `PASSOS.md`, `specs/`, `docs/`, `bootstrap.sh`,
`docker-compose.yml`, `Makefile`, `sqlc.yaml`, `.gitignore`, `.env.example`,
`.vscode/`.

```bash
git add -A && git commit -m "specs: definição inicial do MVP"
```

**Commite os specs antes do código.** É o que faz o Claude Code tratá-los como
contrato em vez de sugestão — e o que te dá um diff legível quando um spec mudar.

---

## Etapa 1 — Backend

Pré-requisitos: Go (1.24+), Docker, Node 20+.

```bash
bash bootstrap.sh github.com/SEU_USUARIO/carteira
```

Depois, duas coisas manuais:

1. A fixture sintética já vem no repo, em `testdata/fixture-sintetica.pdf`.
   Copie **também** o seu relatório real para `testdata/real.pdf` — ele é
   gitignored e nunca sai da sua máquina.
2. Confirme que `$(go env GOPATH)/bin` está no `PATH` (goose e sqlc vivem lá).

```bash
make db-up          # Postgres em localhost:5433
git add -A && git commit -m "chore: bootstrap do backend"
```

> **Sobre commitar o PDF:** ele contém patrimônio real. Vale commitar, porque é
> a fixture do golden test e o repo é privado. Se um dia virar público ou SaaS,
> troque por um PDF com valores adulterados — e anote que a fixture mudou,
> senão o golden test quebra sem motivo aparente.

---

## Etapa 2 — Frontend

```bash
npx create-next-app@latest web --ts --tailwind --app --eslint \
  --no-src-dir --import-alias "@/*" --yes
```

Se aparecer prompt sobre bundler ou Turbopack, aceite o default.

```bash
cd web && npm i recharts && cd ..
git add -A && git commit -m "chore: bootstrap do frontend"
```

Não escreva tela nenhuma agora. O frontend só faz sentido depois que existir
API, e a API só depois que o parser funcionar.

---

## Etapa 3 — PORTÃO: o spike de PDF

Abra o repo no VSCode e rode o Claude Code da raiz, para ele carregar o
`CLAUDE.md`.

**Prompt:**

> Leia `specs/001-ingest-auvp360/plan.md`, seção "Fase 0 — Spike".
> Implemente `cmd/spike/main.go` conforme descrito ali. É código descartável:
> não precisa de teste, nem de estrutura, nem de tratamento de erro elegante.
>
> O objetivo é responder três perguntas, imprimindo evidência no stdout:
> 1. Os fragmentos de texto vêm com coordenadas X/Y confiáveis?
> 2. Os números vêm inteiros (`1.100,59`) ou fragmentados (`1` `.` `100` `,` `59`)?
> 3. Dá para reconstruir a tabela de Ações da carteira de Renda Variável com as
>    5 colunas separadas corretamente?
>
> Use `testdata/fixture-sintetica.pdf`. Não escreva nada em
> `internal/ingest/` ainda.

```bash
make spike
```

**Critério de saída:** as 12 linhas de Ações impressas com ticker, quantidade,
preço, saldo bruto e data em colunas certas. Linhas de controle na fixture
sintética: `PETR4 | 300,00 | 38,14 | 11.442,00 | 11/03/26` e
`ITSA4 | 800,00 | 10,55 | 8.440,00`.

Rode contra os dois PDFs — o sintético e o seu real (`testdata/real.pdf`). O
sintético é gerado por ReportLab e é o caso fácil; o real é o que revela como
o gerador do BTG emite texto, que é o que de fato importa. **Se só o sintético
passar, o spike não passou.**

Depois, o teste mais duro: a tabela de ETF, que tem célula de duas linhas
(nome em cima, `SPHQ | NYSE ARCA` embaixo em fonte menor).

**Se passar:** siga para a Etapa 4.

**Se travar em uma sessão:** pare. Ative o plano B do `plan.md` (sidecar Python
com `pdfplumber`) e peça ao Claude Code para escrever
`docs/adr/0004-extracao-de-pdf.md` registrando o que falhou e por quê. Não
insista — isso é decisão de arquitetura, não teimosia.

---

## Etapa 4 — Parser de verdade

**Prompt:**

> Leia `specs/001-ingest-auvp360/{spec,plan,tasks}.md` e `CLAUDE.md`.
> Execute as tasks da seção "Extração" do `tasks.md`, na ordem, marcando cada
> uma conforme concluir.
>
> Comece por `numbers.go` (decimal pt-BR, datas, taxas) com testes, porque tudo
> depende dele. Só depois `fragments.go` e `lines.go`.
>
> Não avance para "Schemas" ainda. Pare quando as tasks de "Extração"
> estiverem todas marcadas e `make test` passar.

Depois, uma sessão por bloco do `tasks.md`: **Schemas** → **Reconciliação** →
**Golden**.

O bloco de Reconciliação é o mais importante do projeto. Ao terminá-lo, quebre
um número no PDF de propósito (ou nas fixtures sintéticas) e confirme que o
import falha nomeando a invariante violada, com esperado × obtido.

Ao fim da Etapa 4 você tem: PDF entra, struct validada sai, zero banco de dados.
Apague `cmd/spike/`.

---

## Etapa 5 — Banco

**Prompt:**

> Leia `specs/002-dominio-snapshot/spec.md`.
> Gere as migrations goose em `migrations/`, na ordem de dependência, uma
> migration por arquivo com `-- +goose Up` e `-- +goose Down`.
> Depois escreva as queries em `internal/store/queries/` e rode `sqlc generate`.
>
> Atenção ao `CLAUDE.md`: `numeric` mapeia para `decimal.Decimal`, e toda query
> sobre tabela com dado de cliente recebe `account_id` no `WHERE`.
>
> Inclua uma migration de seed com uma account, três usuários, três carteiras e
> a fonte `AUVP_360`.

```bash
make migrate && make sqlc && make test
```

---

## Etapa 6 — Import de ponta a ponta

**Prompt:**

> Leia `specs/003-api-consulta/spec.md`, seção Snapshots, e a regra
> "Import é serviço, não handler" do `CLAUDE.md`.
>
> Implemente:
> 1. `internal/blobstore` — interface + implementação em filesystem local
> 2. `internal/ingest/service.go` — orquestra parse, reconciliação, resolução
>    de ativos, blobstore e persistência, em transação única
> 3. `POST /api/portfolios/{pid}/snapshots` — multipart, 1..N arquivos,
>    resposta 207 com resultado por arquivo
>
> O serviço recebe bytes e devolve resultado. O handler só decodifica e
> serializa.

**Marco:** `curl` subindo o PDF, `psql` mostrando as 38 posições, o arquivo em
`storage/`. Reenviar o mesmo arquivo devolve 409. É aqui que o projeto deixa de
ser hipótese.

---

## Etapa 7 — API de leitura

**Prompt:**

> Leia `specs/003-api-consulta/spec.md` inteiro. Implemente auth por sessão em
> cookie e os endpoints de leitura: `overview`, `positions`, `top-assets`,
> `history`, `nearest`, `maturities`, `diff`, `portfolios`.
>
> Regras que não podem escapar: valor monetário serializa como string;
> `account_id` vem sempre da sessão, nunca do cliente; recurso de outra account
> retorna 404, não 403.

---

## Etapa 8 — Frontend

**Prompt:**

> Leia `specs/004-web/spec.md`. Implemente as telas na ordem: Importar, Home,
> Posições, Comparar, Detalhe do ativo.
>
> Server Components para leitura, Client Components só onde há interação.
> `Intl.NumberFormat` em pt-BR. A carteira ativa aparece em toda tela.
>
> Faça Importar primeiro — sem ela não há dado para as outras mostrarem.

---

## Ritmo

Uma etapa por sessão de Claude Code, com commit no fim. Duas coisas para não
fazer:

**Não peça duas etapas de uma vez.** Contexto longo é onde o Claude Code começa
a inventar regra que não está no spec.

**Quando o spec estiver errado, corrija o spec primeiro** e commite essa
correção separada do código. Spec desatualizado é pior que spec nenhum: nas
próximas sessões ele vai ser lido como verdade.
