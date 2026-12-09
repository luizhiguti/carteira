---
name: pdf-reconciler
description: >-
  Use this skill when implementing, debugging, or testing PDF spatial extraction,
  table reconstruction, and financial reconciliation invariants (H1-H10).
---

# PDF Spatial Extraction & Reconciliation Runbook

Guia técnico para extração espacial determinística do relatório Visão 360° e verificação contábil de integridade.

## 1. Pipeline de Extração Espacial

O PDF do Visão 360° não possui ordem de leitura linear confiável. Tabelas e células multi-linha só podem ser reconstruídas espacialmente:

```
PDF Bytes
   │
   ▼
[ledongthuc/pdf] ──> Extrai Text{X, Y, W, H, S, Font, FontSize}
   │
   ▼
[Normalização Y] ──> yTop = pageHeight - y (converte para coordenadas de tela)
   │
   ▼
[Agrupamento de Linhas] ──> Clusteriza por yTop (tolerância < 0.3 * FontSize)
   │
   ▼
[Ordenação X & Espaçamento] ──> Ordena horizontalmente e insere espaço se gap > 0.25 * FontSize
   │
   ▼
[Detecção de Seções] ──> Âncoras textuais ("Visão do patrimônio", "Distribuição por mercado", etc.)
   │
   ▼
[Limites de Colunas] ──> Baseados nos pontos médios entre os rótulos de cabeçalho
   │
   ▼
[Células Multi-linha] ──> Sub-linhas detectadas pela heurística de FontSize menor (ex: ticker abaixo do nome)
```

## 2. Invariantes de Reconciliação

Tolerância máxima permitida para absorver arredondamentos: **R$ 0,05**.

### Invariantes Hard (Falha bloqueia o import no banco de dados)

| ID | Invariante | Descrição |
| :--- | :--- | :--- |
| **H1** | $\Sigma(\text{mercados}) = \text{Total Patrimônio}$ | Soma de todos os mercados bate com o patrimônio consolidado da capa. |
| **H2** | $\Sigma(\text{instituições}) = \text{Total Patrimônio}$ | Soma das custódias por instituição bate com o patrimônio consolidado. |
| **H3** | $\Sigma(\text{CDB, LCA, RDB}) + \Sigma(\text{Tesouro Direto}) = \text{Mercado Renda Fixa}$ | Soma dos ativos de renda fixa bate com o total do mercado. |
| **H4** | $\Sigma(\text{ações}) + \Sigma(\text{FIIs}) + \text{Aluguel Líquido} = \text{Mercado RV}$ | Soma de renda variável onshore fecha com o mercado. |
| **H5** | $\Sigma(\text{cripto}) = \text{Mercado CriptoAtivos}$ | Total de criptoativos bate com o mercado. |
| **H6** | $\Sigma(\text{ETFs Internacionais}) + \text{CC Internacional} = \text{BTG Internacional}$ | Ativos internacionais e saldo em USD batem com a instituição offshore. |
| **H7** | $\Sigma(\text{contas correntes}) = \text{Mercado Conta Corrente}$ | Saldo de todas as contas correntes fecha com o total do mercado. |
| **H8** | $\Sigma(\text{RF por emissor}) = \text{Mercado Renda Fixa}$ | Visão por emissor bate com total de renda fixa. |
| **H9** | $\Sigma(\text{Classes Onshore}) = \Sigma(\text{Instituições Onshore}) - \text{CC} - \text{Trânsito}$ | Conciliação entre classes de investimento e custódias onshore líquidas. |
| **H10** | $\Sigma(\text{fundos}) = \text{Mercado Fundos}$ | Total dos fundos de investimento bate com o mercado ("Fundos" no resumo). |

### Invariantes Soft (Apenas emitem log de warning, não impedem import)

- **S1:** Liquidez Onshore total = $\Sigma(\text{instituições onshore})$ (anomalia comum da fonte em contas internacionais).
- **S2:** $\Sigma(\text{percentuais}) = 100\%$ (arredondamento a 2 casas decimais raramente soma 100,00%).

## 3. Diagnóstico de layout com `pdfdump`

O spike da Fase 0 foi removido ao fim da Etapa 4 (`PASSOS.md`); o resultado dele está em `docs/adr/0005-extracao-de-pdf.md`.
Quando um relatório real novo falha o parse (tabela não suportada, cabeçalho mudou), inspecione
o layout com `go run ./cmd/pdfdump [-lines] [-page N] arquivo.pdf`:
1. Dígitos saem mascarados por padrão; nunca use `-raw` com relatório real.
2. `-lines` mostra o que o parser vê: `[x0-x1 tamanho *negrito]"texto"` por linha.
3. Não grave a saída em arquivo dentro do repo; a máscara cobre dígitos, não nomes.
