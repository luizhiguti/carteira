# 001 — Plano técnico

## Estratégia

Extração de texto **com coordenadas** e reconstrução das tabelas por
agrupamento espacial. Não usar extração de texto plano: a ordem de leitura de
PDF não respeita a estrutura visual e as células multi-linha viram lixo.

## Fase 0 — Spike (fazer primeiro, timebox 1 sessão)

> **Concluída: seguir em Go.** Ver `docs/adr/0005-extracao-de-pdf.md`. As
> seções do pipeline abaixo já incorporam o que o spike mostrou.

Antes de escrever qualquer código de produção, provar a hipótese central.

Escrever um `cmd/spike/main.go` descartável que:

1. Abre o PDF com `github.com/ledongthuc/pdf`.
2. Chama `page.Content()` e imprime cada `Text{X, Y, W, S, Font, FontSize}`.
3. Verifica: os fragmentos têm coordenadas confiáveis? Números aparecem
   inteiros (`1.100,59`) ou fragmentados (`1`, `.`, `100`, `,`, `59`)?
4. Tenta reconstruir a tabela de Ações (achada pelo título, não pela página).

**Critério de saída:** conseguir imprimir todas as linhas de Ações com as 5
colunas corretas — 16 no relatório real, 12 na fixture sintética. Se em 1 sessão isso não sair, ative o plano B e registre um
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

**Não usar `pdf.Page.Content()`.** Ela devolve `W = 0` em todo glifo dos dois
PDFs (só lê `/Widths`; a fixture usa Helvetica standard-14 sem larguras, o real
usa fontes Type0/Identity-H com larguras em `DescendantFonts[0] /W`), então os
glifos de um mesmo `Tj` colapsam no mesmo X. A extração reimplementa a máquina
de estado de texto sobre `pdf.Interpret`, com larguras reais (`/W` + `/DW` para
Type0, métricas AFM para standard-14), como no spike da Fase 0 (ADR 0005; o
código, já removido, está no histórico do git). O
fragmento é a **linha de um text object** (`BT…ET`), com `x0` e `x1` reais: no
real, cada linha de célula é um text object; na fixture, uma célula de duas
linhas é um text object quebrado por `T*`.

Atenção: o eixo Y em PDF cresce de baixo para cima. Normalize para
`yTop = pageHeight - y` logo na saída, para o resto do código raciocinar em
coordenadas de tela.

### groupIntoLines

Ordena por `yTop`, agrupa fragmentos cuja diferença de `yTop` é menor que
`0.3 * FontSize`. Dentro da linha, ordena por `X`. A ordem do content stream
não é a ordem visual (no real, o título da instituição vem depois das tabelas),
então a ordenação é obrigatória. Espaços dentro de uma célula já chegam como
glifos; não é preciso inferi-los por gap.

### detectSections

Âncoras textuais, não números de página — a paginação muda conforme a carteira.

| Âncora | Seção |
|---|---|
| `Visão do patrimônio` | resumo |
| `Distribuição por mercado` | mercados |
| `Renda Fixa Onshore` | emissores |
| `Carteira de Investimentos` + subtítulo | carteira |

O subtítulo abaixo de "Carteira de Investimentos" (`Renda Fixa`, `Renda Variável`,
`CriptoAtivos`, `Internacional`, `Conta Corrente`, `Fundos de Investimento`)
define o mercado. Dentro da página, títulos em negrito (`CDB`, `LCA`, `RDB`,
`Ações`, `Fundos Imobiliários`, `TESOURO DIRETO - NTN-B1`, `LTN`, `ETF`,
`Aluguel de Ações`, `Fundos de Investimento`) abrem sub-tabelas.

Uma seção pode atravessar páginas — o mesmo subtítulo repetido em páginas
consecutivas é continuação, não uma nova tabela.

### detectTables e limites de coluna

Localiza o título da seção e a faixa de cabeçalho abaixo dele; rótulos
empilhados (`Preço` / `Médio`) são fundidos quando se sobrepõem em X. Registra o
`X` inicial e final de cada rótulo.

**Coluna:** cada fragmento vai para a coluna cuja borda (esquerda, direita ou
centro) do rótulo está mais próxima da borda correspondente do fragmento. Não
usar o ponto médio entre rótulos: o alinhamento muda entre os PDFs (no real,
Quantidade é centralizada e Atualização à direita; na fixture, o contrário) e
o ponto médio erra palavras longas de nomes de ETF.

**Linha da tabela:** ancorada na célula da primeira coluna. Linhas seguintes
alinhadas à esquerda logo abaixo continuam a célula; as demais células da linha
vão para a faixa vertical da âncora mais próxima (ficam centralizadas contra
ela). Fim da tabela: linha `Total` ou título de seção em negrito.

Célula multi-linha (`Nome` … / `TICKER | EXCHANGE`, `Produto` / `Emissor`):
linhas em fonte normal formam o texto principal — nomes de ETF quebram em até
3 linhas —, e a última linha, em `FontSize` menor, é a secundária. Não supor
exatamente duas linhas.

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
  `make golden` regenera; revisar diff manualmente é obrigatório. O golden é o
  `Report` inteiro, na ordem dos campos, com cada decimal na escala em que foi
  lido (`11442.00`, `0.03185400000000`). Só é gravado se o relatório
  reconcilia. Roda em CI.
- **Golden dos relatórios reais** — `testdata/real*.pdf` →
  `testdata/real*.golden.json`, gerado pelo mesmo `make golden`, gitignored e
  bloqueado pelo hook. Regressão da extração fiel, só na máquina do autor;
  ausente, o teste pula. Divergência é relatada pelos caminhos JSON, nunca
  pelos valores.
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
