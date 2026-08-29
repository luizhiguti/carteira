# 001 — Plano técnico

## Estratégia

Extração de texto **com coordenadas** e reconstrução das tabelas por
agrupamento espacial. Não usar extração de texto plano: a ordem de leitura de
PDF não respeita a estrutura visual e as células multi-linha viram lixo.

## Fase 0 — Spike (fazer primeiro, timebox 1 sessão)

Antes de escrever qualquer código de produção, provar a hipótese central.

Escrever um `cmd/spike/main.go` descartável que:

1. Abre o PDF com `github.com/ledongthuc/pdf`.
2. Chama `page.Content()` e imprime cada `Text{X, Y, W, S, Font, FontSize}`.
3. Verifica: os fragmentos têm coordenadas confiáveis? Números aparecem
   inteiros (`1.100,59`) ou fragmentados (`1`, `.`, `100`, `,`, `59`)?
4. Tenta reconstruir a tabela de Ações da página 12.

**Critério de saída:** conseguir imprimir as 16 linhas de Ações com as 5
colunas corretas. Se em 1 sessão isso não sair, ative o plano B e registre um
ADR.

**Plano B:** sidecar Python com `pdfplumber` (`extract_tables()` resolve isso
quase sozinho), exposto como binário chamado via `os/exec` ou HTTP local. Custa
um runtime extra no deploy, mas destrava o projeto. Não é derrota — é escolher
onde gastar o orçamento de complexidade.

**Plano C (fallback de runtime, não de desenvolvimento):** quando o parser
determinístico falhar reconciliação, oferecer extração via Claude API com
output estruturado. Não-determinístico, então só entra atrás de confirmação
explícita do usuário e sempre passa pela mesma reconciliação. Fase 3.

## Pipeline

```
PDF bytes
  → extractFragments()    // []Fragment{Page, X, Y, W, H, Text, FontSize}
  → groupIntoLines()      // clusteriza por Y (tolerância ~2pt)
  → detectSections()      // âncoras textuais → intervalos de páginas
  → detectTables()        // cabeçalho de tabela → limites de coluna via X
  → parseRows()           // schema por tipo de tabela → structs tipadas
  → buildSnapshot()       // monta o agregado
  → reconcile()           // invariantes hard e soft
  → persist()             // transação única
```

### extractFragments

`pdf.Page.Content().Text` já devolve `X`, `Y`, `W`, `S`, `Font`, `FontSize`.
Atenção: o eixo Y em PDF cresce de baixo para cima. Normalize para
`yTop = pageHeight - y` logo na saída, para o resto do código raciocinar em
coordenadas de tela.

### groupIntoLines

Ordena por `yTop`, agrupa fragmentos cuja diferença de `yTop` é menor que
`0.3 * FontSize`. Dentro da linha, ordena por `X` e concatena inserindo espaço
quando o gap entre o fim de um fragmento e o início do próximo excede
`0.25 * FontSize`.

### detectSections

Âncoras textuais, não números de página — a paginação muda conforme a carteira.

| Âncora | Seção |
|---|---|
| `Visão do patrimônio` | resumo |
| `Distribuição por mercado` | mercados |
| `Renda Fixa Onshore` | emissores |
| `Carteira de Investimentos` + subtítulo | carteira |

O subtítulo abaixo de "Carteira de Investimentos" (`Renda Fixa`, `Renda Variável`,
`CriptoAtivos`, `Internacional`, `Conta Corrente`) define o mercado. Dentro da
página, títulos em negrito (`CDB`, `Ações`, `Fundos Imobiliários`,
`TESOURO DIRETO - NTN-B1`, `ETF`, `Aluguel de Ações`) abrem sub-tabelas.

Uma seção pode atravessar páginas — o mesmo subtítulo repetido em páginas
consecutivas é continuação, não uma nova tabela.

### detectTables e limites de coluna

Localiza a linha de cabeçalho, registra o `X` inicial e final de cada rótulo.
Colunas numéricas são alinhadas à direita, colunas de texto à esquerda —
então o limite de coluna é o ponto médio entre o fim de um rótulo e o começo do
próximo. Célula multi-linha: uma linha de dados é composta por todos os
fragmentos entre dois separadores horizontais (ou entre linhas cujo primeiro
fragmento está na coluna 1 com fonte de tamanho normal).

Heurística para célula de duas linhas (`Produto` / `Emissor`, `Nome` / `TICKER | EXCHANGE`):
a segunda linha tem `FontSize` menor que a primeira. Use isso.

### parseRows

Um `TableSchema` por tipo: nome das colunas esperadas, tipo de cada uma,
função de parse. Se o cabeçalho detectado não bater com o schema, erro imediato
— é assim que se descobre que o BTG mudou o layout.

### Parsing de números pt-BR

`1.100,5919` → `decimal.Decimal`. Regra: remove `.`, troca `,` por `.`.
Rejeite qualquer string que sobre com caractere não numérico. Nunca use
`strconv.ParseFloat` como intermediário.

Datas: `dd/mm/aaaa` e `dd/mm/aa`. Para o formato curto, século = 2000 sempre.

## Idempotência

`file_sha256` guardado no snapshot. Upload do mesmo arquivo → 409 com link
para o snapshot existente. Arquivo diferente na mesma `reference_date` →
versiona: o anterior recebe `superseded_at` e o novo vira ativo.

## Testes

- **Golden file** — `testdata/fixture-sintetica.pdf` → `.golden.json`.
  `make golden` regenera; revisar diff manualmente é obrigatório.
- **Unitários** por função de parse (números pt-BR, datas, taxas, tickers).
- **Reconciliação** com fixtures sintéticas onde a invariante é violada de
  propósito, verificando que o import falha com o erro certo.
- **Fuzz** no parser de decimal.

Cada PDF novo que o usuário importar na vida real e falhar vira fixture nova.

## Estrutura

```
internal/ingest/
  parser.go              interface SnapshotParser
  auvp360/
    parser.go            orquestra o pipeline
    fragments.go         extração + normalização de coordenadas
    lines.go             agrupamento em linhas
    sections.go          detecção de seções
    tables.go            detecção de tabela e colunas
    schemas.go           TableSchema por tipo
    numbers.go           decimal pt-BR, datas, taxas
    reconcile.go         invariantes
```
