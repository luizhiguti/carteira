---
name: financial-integrity
description: >-
  Use this skill to audit code, SQL queries, and pull requests for financial
  precision, multi-tenant security isolation, and data privacy.
---

# Financial Integrity & Security Audit Runbook

Checklist de auditoria para garantir precisão matemática, isolamento contábil e proteção de dados no projeto Carteira.

## 1. Precisão Numérica e Tipos Monetários

- [ ] **Zero Float64:**
  - Em Go: Nenhuma struct de domínio, DTO ou cálculo intermediário usa `float32` ou `float64` para valores monetários. Use exclusivamente `decimal.Decimal` (`github.com/shopspring/decimal`).
  - No Postgres: Todas as colunas financeiras são declaradas como `numeric(20,8)`.
  - No TypeScript/Frontend: Valores monetários transitam na API como `string` decimal e são renderizados via `Intl.NumberFormat`.
- [ ] **Arredondamento e Câmbio:**
  - Valores internacionais em BRL usam a taxa explícita `fx_rate` registrada no snapshot.
  - Taxas percentuais e juros usam tipos decimais dedicados para evitar perda de precisão composta.

## 2. Isolamento de Tenancy & Segurança

- [ ] **Escopo de `account_id`:**
  - Toda query SQL que toca tabelas com dados de cliente **obrigatoriamente** filtra por `account_id = $1`.
  - O `account_id` é extraído do token/sessão autenticada pelo middleware, nunca aceito de parâmetros fornecidos pelo cliente (`req.body` ou query string).
  - Tentativas de acesso a recursos de outra conta retornam `HTTP 404 Not Found` (para não vazar a existência do ID).
- [ ] **Isolamento de Carteiras:**
  - Nenhuma consulta agrega dados entre carteiras diferentes.
  - Verifique que todo `SUM()`, `GROUP BY` ou relatório contém `portfolio_id = $2` na cláusula `WHERE`.

## 3. Proteção de Dados & Privacidade

- [ ] **Arquivos Locais e Gitignore:**
  - `testdata/real.pdf` e `*.local.md` devem estar rigorosamente no `.gitignore`.
  - Nenhum relatório de investimento real, número de conta BTG ou CPF deve constar em commits, issues, mocks ou testes.
- [ ] **Golden Tests Seguros:**
  - Testes que leem dados reais devem verificar a existência do arquivo e chamar `t.Skip()` caso ausente, sem falhar o build de outros desenvolvedores ou do CI.
