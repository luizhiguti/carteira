# GEMINI.md

Regras e convenções deste repositório para o Gemini / Antigravity. Leia antes de qualquer alteração.

## O que é

App de consolidação de carteira de investimentos alimentado por PDF do relatório "Visão 360°" (BTG/AUVP Capital).
Uso pessoal e familiar: 3 carteiras independentes (eu, pai, mãe). Não é um produto público — ainda.

## Fluxo de Trabalho: Spec Driven Development (SDD)

1. **Nunca comece a codar sem ler o spec da feature.** Os specs vivem em `specs/`.
2. Cada feature é descrita em um trio documental:
   - `spec.md`: O quê e por quê (requisitos funcionais, regras de negócio e invariantes).
   - `plan.md`: Como (arquitetura técnica, pipeline e heurísticas).
   - `tasks.md`: Checklist executável passo a passo.
     _Se o `plan.md` não existir, escreva antes de codar._
3. Ao concluir uma tarefa, marque-a em `tasks.md` no mesmo commit.
4. **Se o spec estiver ambíguo ou contraditório, pare e pergunte.** Não improvise regras financeiras ou contábeis.
5. Qualquer decisão arquitetural relevante que divirja ou complemente um spec deve ser registrada como ADR em `docs/adr/`.

---

## Stack Técnica

| Camada                   | Tecnologia                      | Detalhes                                                |
| :----------------------- | :------------------------------ | :------------------------------------------------------ |
| **Backend**              | Go 1.23+                        | `net/http` (stdlib routing), sem frameworks web pesados |
| **Database**             | PostgreSQL 16                   | Dockerizado na porta 5433                               |
| **Acesso a Dados**       | `pgx/v5` + `sqlc`               | Type-safe SQL gerado em compilação, sem ORM             |
| **Migrations**           | `goose`                         | SQL puro versionado em `migrations/` com Up/Down        |
| **Aritmética Monetária** | `shopspring/decimal`            | Precisão arbitrária; proibido usar `float64`            |
| **Frontend**             | Next.js 15 (App Router)         | TypeScript, Tailwind CSS, Recharts                      |
| **Testes**               | `testing` stdlib + Golden Files | Testes determinísticos com fixtures sintéticas          |

---

## Estrutura do Projeto

```
cmd/
  api/                    # Entrypoint da API HTTP
  pdfdump/                # Texto do PDF com dígitos mascarados (diagnóstico de layout)
internal/
  domain/                 # Entidades e regras puras (zero I/O, zero infra)
  ingest/                 # Interface SnapshotParser + orquestrador
  ingest/auvp360/         # Extrator e parser de PDF Visão 360°
  store/                  # Queries geradas pelo sqlc + repositórios
  api/                    # Handlers HTTP, DTOs, middlewares
  blobstore/              # Armazenamento do PDF original em disco
migrations/               # Scripts de migração SQL do goose
testdata/                 # PDFs de fixture sintética + golden JSON
tools/
  gen-fixture/            # Gerador de relatórios sintéticos (Python/ReportLab)
web/                      # Frontend Next.js
specs/                    # Especificações de requisitos (SDD)
docs/adr/                 # Architecture Decision Records
.agents/skills/           # Habilidades especializadas Antigravity
```

---

## Convenções de Código & Dados

### Go

- **Dinheiro NUNCA é `float32` ou `float64`.** Use `decimal.Decimal` em Go e `numeric(20,8)` no Postgres. Um float em valor monetário é bug crítico.
- **Erros contextualizados:** Sempre embrulhe erros com contexto: `fmt.Errorf("parse renda fixa: %w", err)`.
- **Pureza de domínio:** `internal/domain` não importa infraestrutura (`pgx`, `net/http`, etc.).
- **Handlers anêmicos:** Handler HTTP apenas decodifica requisição, chama o serviço de domínio e serializa resposta.
- **Testes espelhados:** `parser.go` $\rightarrow$ `parser_test.go`.
- **Sem pânicos:** Não use `panic` fora da função `main`.

### Dados & Finanças

- **Moeda base BRL:** Todo valor monetário é persistido em **BRL**, guardando a `fx_rate` e `fx_rate_date` do snapshot para reconstrução de USD quando aplicável.
- **Datas:** Use tipo `date` (sem timezone). Relatórios são diários.
- **`priced_at` por posição:** O PDF traz cotações D-1 para renda variável e D0 para as demais. Armazene exatamente como veio na fonte.

---

## Regras Inegociáveis (Guarda-Corpos de Engenharia)

1. **Nunca publique alterações automaticamente:**
   - Nunca execute `git push`, `git commit --no-verify`, `gh pr create`.
   - Prepare os commits localmente e aguarde a revisão humana. Se pedirem push, forneça o comando para execução manual.
2. **Zero segredos e zero dados financeiros reais no Git:**
   - Senhas, tokens e connection strings devem residir exclusivamente em `.env` (gitignored).
   - Relatórios reais do BTG pertencem a `testdata/real.pdf` (gitignored). Nunca commite dados reais em fixtures, specs, comentários ou mensagens de commit.
   - Golden tests devem chamar `t.Skip()` caso o arquivo de teste não exista localmente; nunca contorne isso commitando dados pessoais.
3. **Escopo obrigatório de `account_id`:**
   - Toda query sobre tabela com dados de cliente **deve** incluir `account_id` no `WHERE`.
   - O `account_id` vem sempre do contexto de sessão do usuário autenticado, nunca de parâmetros do cliente.
   - Ativos (`assets`) e instituições (`institutions`) são referências globais e constituem as únicas exceções.
4. **Isolamento absoluto de carteiras:**
   - Carteiras **nunca** são somadas ou consolidadas.
   - Todo cálculo de patrimônio é estritamente escopado por `portfolio_id`. Qualquer `SUM` sem filtro de carteira é considerado bug.
5. **Ingestão é serviço, não handler:**
   - A orquestração do parse, reconciliação, resolução de ativos e persistência reside em `internal/ingest/service.go`.
   - O handler HTTP apenas recebe multipart e devolve o status code.
6. **`internal/ingest` desacoplado de banco de dados:**
   - O pacote de extração recebe `io.Reader` ou bytes e retorna structs puras. Não conhece conexões SQL nem repositórios.
7. **Reconciliação obrigatória (Invariantes H1 a H9):**
   - Se os totais parseados divergirem dos totais consolidados no PDF além da tolerância de **R$ 0,05**, o import falha por inteiro e nada é gravado no banco.

---

## Ferramentas e Comandos (Shell-Agnostic)

O repositório suporta nativamente tanto **PowerShell** quanto **Bash / Git Bash**:

| Ação                         | Git Bash (Makefile) | Windows PowerShell (`task.ps1`) |
| :--------------------------- | :------------------ | :------------------------------ |
| **Inicialização**            | `bash bootstrap.sh` | `.\bootstrap.ps1`               |
| **Subir Banco**              | `make db-up`        | `.\task.ps1 db-up`              |
| **Derrubar Banco**           | `make db-down`      | `.\task.ps1 db-down`            |
| **Logs do Banco**            | `make db-logs`      | `.\task.ps1 db-logs`            |
| **Aplicar Migrations**       | `make migrate`      | `.\task.ps1 migrate`            |
| **Rollback Migration**       | `make migrate-down` | `.\task.ps1 migrate-down`       |
| **Gerar Queries (sqlc)**     | `make sqlc`         | `.\task.ps1 sqlc`               |
| **Executar Testes**          | `make test`         | `.\task.ps1 test`               |
| **Atualizar Golden Files**   | `make golden`       | `.\task.ps1 golden`             |
| **Inspecionar PDF (mascarado)** | `make pdfdump PDF=…` | `.\task.ps1 pdfdump … arquivo.pdf` |
| **Subir API Backend**        | `make api`          | `.\task.ps1 api`                |
| **Subir Frontend Web**       | `make web`          | `.\task.ps1 web`                |
| **Ambiente de Dev (DB+API)** | `make dev`          | `.\task.ps1 dev`                |

---

## Habilidades Antigravity Disponíveis (`.agents/skills/`)

- `sdd-workflow`: Checklist e governança para condução rigorosa de cada fase (Spec $\rightarrow$ Plan $\rightarrow$ Tasks $\rightarrow$ ADR).
- `fintech-ux`: Diretrizes de UI/UX financeiro (números tabulares, formatação pt-BR, paletas de rentabilidade, zero-states).
- `pdf-reconciler`: Procedimentos de extração de coordenadas de PDF e validação matemática de invariantes $H1-H10$.
- `financial-integrity`: Linter mental e checklist de auditoria (zero float, isolamento multi-tenant, pureza contábil).
