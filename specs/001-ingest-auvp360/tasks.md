# 001 — Tasks

## Fase 0 — Spike (bloqueia todo o resto)

- [x] `go mod init`, adicionar `ledongthuc/pdf` e `shopspring/decimal`
- [x] `cmd/spike/main.go`: imprimir todos os `Text` fragments com X/Y/FontSize
- [x] Confirmar se números vêm inteiros ou fragmentados
- [x] Reconstruir a tabela de Ações (16 linhas × 5 colunas) e imprimir
- [x] Reconstruir a tabela de ETF (célula multi-linha com ticker/exchange)
- [x] **Decisão:** seguir em Go ou ativar plano B (pdfplumber). Registrar ADR.
      → Go. Ver `docs/adr/0005-extracao-de-pdf.md`.

## Extração

- [x] `fragments.go` — extração + normalização do eixo Y
- [x] `lines.go` — agrupamento por Y, ordenação por X, inserção de espaços
- [x] Teste: linha de cabeçalho de Ações reconstruída corretamente
- [x] `numbers.go` — decimal pt-BR, datas curtas e longas, taxas
- [x] Fuzz test no parser de decimal
- [x] `sections.go` — âncoras textuais, continuação entre páginas
- [x] `tables.go` — detecção de cabeçalho e limites de coluna
- [x] Heurística de célula multi-linha por FontSize

## Schemas

- [x] `TableSchema` genérico + validação de cabeçalho
- [x] Ações e Fundos Imobiliários
- [x] ETF internacional (com preço médio e custo base)
- [x] CDB
- [x] Tesouro Direto (N tabelas sob o mesmo mercado)
- [x] CriptoAtivos (preservar 14 casas decimais)
- [x] Conta Corrente (onshore e internacional)
- [x] Aluguel de Ações
- [x] Metadados da capa: conta, perfil, período, geração
- [x] Rodapé de câmbio: `fx_rate` e `fx_rate_date`
- [x] LCA e RDB com o layout do CDB (lista fechada)
- [x] Tesouro com a série nua no título (`LTN`)
- [x] Fundos de Investimento (cabeçalho com rótulo empilhado sozinho no topo)
- [x] Testes do relatório real sobre todo `testdata/real*.pdf`

## Reconciliação

- [x] Páginas-resumo: mercados, instituições, emissores e classes onshore
      (insumo de H1, H2, H6–H10)
- [x] Conta corrente inferida de instituição sem tabela na carteira
- [x] `reconcile.go` com as 10 invariantes hard
- [x] 2 invariantes soft com log de warning
- [x] Tolerância configurável, default R$ 0,05
- [x] Erro descritivo: invariante, esperado, obtido, diferença
- [x] Fixtures sintéticas violando cada invariante

## Golden

- [x] Copiar PDF de referência para `testdata/` (a fixture sintética)
- [x] `make golden`
- [x] `.golden.json` revisado linha a linha contra o PDF (o da fixture; os dos
      relatórios reais, locais, são revisados pelo autor)
- [x] Teste de regressão no CI (`.github/workflows/ci.yml`)

## Persistência

- [x] Migrations (ver `specs/002-dominio-snapshot`)
- [x] `sqlc` configurado
- [ ] Insert de snapshot + posições em transação única
- [ ] `file_sha256` → 409 em duplicata
- [ ] Versionamento por `reference_date` com `superseded_at`

## API de upload

- [ ] `POST /api/portfolios/{id}/snapshots` multipart
- [ ] Limite de 10MB, validação de magic bytes de PDF
- [ ] 422 com lista de invariantes violadas quando reconciliação falha
- [ ] 201 com resumo do snapshot no sucesso
