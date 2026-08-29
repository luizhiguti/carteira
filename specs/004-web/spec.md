# 004 — Frontend

> Rascunho. Revisar antes de implementar.

## Stack

Next.js App Router, TypeScript, Tailwind. Server Components para leitura,
Client Components só onde há interação. Gráficos com Recharts. Sem biblioteca
de estado global — `fetch` no server e `useState` local dão conta.

## Princípio de design

O app compete com um PDF. Precisa fazer no primeiro import algo que o PDF nunca
faz, senão o usuário volta pro PDF. As três coisas: ranking cruzando mercados,
uma tabela única pesquisável no lugar de 8 páginas soltas, e vencimentos de
renda fixa reunidos. Diff entre datas é a quarta, mas só vale a partir do
segundo import.

## Contexto de carteira

Carteiras nunca se misturam. Toda tela exibe a carteira ativa de forma
inequívoca — nome no cabeçalho, presente em qualquer scroll. A troca é
explícita, por um seletor, nunca automática.

O risco real aqui é o usuário importar o PDF do pai na própria carteira. A tela
de import repete o nome da carteira de destino ao lado do botão de confirmar,
e o resultado do import mostra em qual carteira o snapshot entrou.

## Telas

### 1. Home (`/`)

- Patrimônio total, grande, com `reference_date`
- Badge de frescor calibrado pela cadência declarada da carteira: "há 12 dias"
  é alerta para quem declarou semanal e normal para quem declarou mensal
- Gráfico de linha do histórico, com escala temporal real. Pontos consecutivos
  de conteúdo idêntico são colapsados. Com 1 ponto, um estado vazio honesto:
  "seu histórico começa aqui — importe de novo daqui a algumas semanas"
- Cards de alocação por mercado
- Top 10 ativos por % do patrimônio total
- Alertas: caixa parado acima de 10%, concentração de ativo único acima de 15%,
  vencimento de renda fixa nos próximos 90 dias

### 2. Posições (`/positions`)

Tabela única com todas as posições, filtro por mercado/instituição e busca por
ticker. Colunas: ativo, mercado, instituição, quantidade, preço, valor, % do
total, preço em. Ordenável. É a tela que substitui folhear 8 páginas do PDF.

### 3. Detalhe do ativo (`/assets/{key}`)

Evolução da quantidade e do valor ao longo dos snapshots. Sem rentabilidade —
o dado não existe no MVP e inventar número é pior que não mostrar nada.

### 4. Importar (`/import`)

Drag and drop de **um ou vários PDFs**, escolha da carteira, feedback por
arquivo. Backfill de um ano de uma vez precisa ser confortável: uma lista com
status por arquivo, não um spinner único que some no fim.

Estados por arquivo: importado, já existia, sem mudança desde a data anterior,
falhou reconciliação. Quando falha, mostrar a tabela de violações com esperado
× obtido — nunca um "erro ao processar" genérico.

A carteira de destino aparece ao lado do botão de confirmar e no resultado.

### 5. Comparar (`/compare`)

Dois seletores de data, diff em quatro grupos. Padrão: último contra o anterior.

## Regras de exibição

- Moeda em `pt-BR` via `Intl.NumberFormat`. Sempre 2 casas.
- Quantidade de cripto com até 8 casas, sem zeros à direita.
- Percentual com 2 casas.
- Vencimento além de 2070 recebe um ícone de alerta com tooltip explicando que
  a data veio assim da fonte.
- Nada de skeleton falso: se está carregando, é porque está carregando.
