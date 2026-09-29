---
name: fintech-ux
description: >-
  Use this skill when designing, reviewing, or implementing user interfaces,
  components, and data visualizations for the investment portfolio frontend.
---

# Fintech UI/UX Design System & Guidelines

Diretrizes de interface e experiência de usuário especializadas para visualização de patrimônio e investimentos.

## 1. Tipografia e Numerais

- **Alinhamento Numérico:**
  - Valores monetários em tabelas e listas **sempre** usam alinhamento à direita (`text-right`).
  - Use `tabular-nums` ou fonte monoespaçada (`font-mono`) em valores financeiros para garantir que colunas de números alinhem verticalmente sem saltos.
- **Formatação Monetária pt-BR:**
  - Todo valor em BRL deve ser formatado com `Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })`.
  - Exemplo: `R$ 11.442,00`.
  - Proibido usar concatenações manuais como `"R$ " + value.toFixed(2)`.
- **Percentuais:**
  - Formatados com `Intl.NumberFormat('pt-BR', { style: 'percent', minimumFractionDigits: 2, maximumFractionDigits: 2 })`.
  - Exemplo: `12,34%`.

## 2. Semântica de Cores e Acessibilidade

- **Rentabilidade e Variação (P&L):**
  - **Positivo:** Tons de esmeralda/verde acessíveis (`text-emerald-600 dark:text-emerald-400`).
  - **Negativo:** Tons de vermelho equilibrados (`text-rose-600 dark:text-rose-400`).
  - **Neutro / Estável:** Cinza suave (`text-muted-foreground`).
  - **Nunca dependa apenas de cor:** Sempre inclua o sinal explícito (`+` ou `-`) e, quando relevante, ícone indicador (`ArrowUpRight`, `ArrowDownRight`).

## 3. Estado de Carteira Ativa

- **Contexto Ubíquo:**
  - O seletor da carteira ativa (ex: "Eu", "Pai", "Mãe") deve estar visível em todas as telas, no cabeçalho ou barra de navegação superior.
  - O usuário nunca deve ter dúvida sobre qual carteira está sendo exibida.
  - Nunca ofereça opção de "Todas as carteiras" ou "Visão consolidada" (regra estrita do produto).

## 4. Visualizações e Gráficos (Recharts)

- **Eixo Temporal Real:**
  - Como os uploads do PDF são irregulares, o eixo temporal deve refletir o espaçamento real de datas (não assumir intervalos equidistantes).
  - Nunca interpole dados entre snapshots distantes de forma contínua sem indicar que houve salto temporal.
- **Tooltips:**
  - Customizados para exibir data de referência, valor exato formatado em BRL e composição percentual.

## 5. Estados Vazios e Erros

- **Zero Snapshots:**
  - Se a carteira ativa não possui nenhum snapshot, a tela deve exibir uma chamada clara para a ação de upload: *"Nenhum relatório importado para esta carteira. Faça o upload do PDF Visão 360° para começar."*
- **Falha de Reconciliação:**
  - Apresente mensagens de erro claras exibindo qual invariante falhou, valor esperado vs. valor obtido, e a diferença calculada.
