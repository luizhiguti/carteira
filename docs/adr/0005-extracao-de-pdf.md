# ADR 0005 — Extração de PDF em Go, com máquina de texto própria

**Status:** aceito · 2026-12

## Contexto

A Fase 0 (`specs/001-ingest-auvp360/plan.md`) é o portão do projeto: provar
que dá para reconstruir as tabelas do Visão 360° em Go com
`github.com/ledongthuc/pdf` antes de escrever código de produção, ou ativar o
plano B (sidecar Python com `pdfplumber`).

O spike rodou contra as duas fixtures: a sintética (ReportLab) e o relatório
real, que nunca sai da máquina do autor (ADR 0004).

### O que a biblioteca entrega

`Page.Content()` **não serve como está**. Ela devolve um `Text` por glifo com
`W = 0` em todos os glifos dos dois PDFs, porque `Font.Width()` só lê
`/FirstChar`, `/LastChar` e `/Widths`:

- a fixture usa Helvetica standard-14, que não traz `/Widths`;
- o relatório real usa fontes Type0 / Identity-H (subsets da Moderat), cujas
  larguras só existem em `DescendantFonts[0] /W` e `/DW`.

Sem largura, todos os glifos de um mesmo `Tj` caem no mesmo X. No PDF real, o
gerador (um renderizador HTML→PDF) emite um glifo por `Tj` seguido de
`Td <avanço> 0`, mas agrupa alguns glifos ao redor de espaços num só `Tj`. Daí
surgem buracos espúrios no meio de palavras (`Saldo b|ruto`), que uma
heurística de gap lê como fronteira de coluna.

Além disso, `Page.MediaBox()` está comentado na versão fixada da biblioteca.

### O que funciona

As primitivas exportadas bastam: `pdf.Interpret`, `Page.Font`,
`Font.Encoder().Decode` (ToUnicode/Identity-H decodifica corretamente,
acentos inclusos). O spike reimplementa a máquina de estado de texto
(`cm`, `q/Q`, `BT/ET`, `Tm`, `Td`, `TD`, `T*`, `Tc`, `Tw`, `Tz`, `Tf`, `Tj`,
`TJ`, `'`, `"`) com larguras reais (`/W` + `/DW` para Type0, métricas AFM para
Helvetica) e registra uma linha por text object.

## Respostas do portão

1. **Coordenadas confiáveis?** Sim, depois da máquina própria. Y é exato. X
   inicial e final de cada linha de célula batem com a borda do rótulo do
   cabeçalho dentro de 0,01pt em quase todas as colunas. Pelo `Content()`
   puro, não: o X final é desconhecido.
2. **Números inteiros ou fragmentados?** Na fixture, inteiros (um `Tj` por
   célula). No real, fragmentados glifo a glifo no content stream, mas cada
   linha de célula é um text object próprio, então a concatenação em ordem de
   emissão devolve o número inteiro, sem heurística de espaço.
3. **Tabela de Ações com 5 colunas?** Sim, nas duas fixtures, incluindo os
   Fundos Imobiliários, que usam o **mesmo cabeçalho** de Ações e são
   distinguidos pelo título da seção.
4. **Célula multi-linha do ETF?** Sim: nome em fonte normal (1 a 3 linhas,
   quebra de linha), `TICKER | EXCHANGE` em fonte menor embaixo.

## Evidência

Duas implementações independentes — a de Go acima e uma em `pdfplumber` —
foram comparadas célula a célula, em Ações, FIIs e ETF, nos dois PDFs:
**zero divergências**, incluindo cabeçalhos e totais.

- Fixture: todas as células iguais a `tools/gen-fixture/dados.json` formatado
  como `mkpdf.py` imprime. Linhas de controle de `PASSOS.md` exatas.
- Real: Σ(Saldo bruto) = Total impresso, ao centavo, em Ações e FIIs;
  Quantidade × Preço = Saldo bruto em todas as linhas.
- Real, ETF: Σ(Saldo) das linhas fica **1 centavo** acima do Total impresso.
  O Total impresso bate exatamente com o mercado "Internacional" e com a
  invariante H6. A soma das linhas erra os dois pelo mesmo centavo. É
  arredondamento por linha na fonte (quantidade fracionária, conversão
  USD→BRL), não erro de extração — e cabe na tolerância de R$ 0,05 do
  `specs/000-overview`. A tolerância está certa; não a apertar.

`make spike` reproduz as tabelas e a autoverificação.

## Decisão

**Seguir em Go.** O plano B não é ativado.

`internal/ingest/auvp360/fragments.go` nasce da máquina de texto do spike, não
de `Page.Content()`:

- unidade: linha de text object, com X inicial e final calculados por largura
  real de glifo;
- coluna: atribuída pela borda mais próxima do rótulo do cabeçalho (esquerda,
  direita ou centro). O alinhamento muda entre os PDFs: no real, Quantidade é
  centralizada e Atualização alinhada à direita; na fixture, o contrário;
- linha da tabela: ancorada na célula da primeira coluna; as outras células
  são centralizadas verticalmente contra ela.

## Plano B avaliado, não adotado

`pdfplumber.extract_tables()` **não** resolve sozinho, ao contrário do que o
`plan.md` supunha. Com a estratégia `lines` acerta o texto das células do PDF
real (aproveita os retângulos de fundo das células), mas junta Ações e FIIs
numa tabela só, cria uma coluna fantasma e põe o Total fora da coluna. Na
fixture, falha em ETF nas duas estratégias. Para chegar ao mesmo resultado foi
preciso código próprio em nível de palavra (~200 linhas, contra ~960 da
extração em Go — o pdfminer já resolve larguras). É a vantagem real do plano
B, mas não compensa um segundo runtime no deploy quando o Go já passa. Fica
como oráculo de verificação, não como caminho.

## Consequências

Positivas: uma linguagem, um binário; a extração é determinística e
verificável pela reconciliação; o spike já cobre o caso difícil (fonte Type0).

Negativas e riscos para a Etapa 4:

- Depende de detalhes da biblioteca: `pdf.Interpret` e o decoder de ToUnicode.
  Se a biblioteca não aguentar um PDF futuro, a máquina de texto é o ponto de
  troca.
- Assume Identity-H com código de 2 bytes nas fontes Type0. Outra CMap
  falharia — alto, pela reconciliação, não em silêncio.
- Se o gerador do BTG passar a pôr várias células num mesmo text object, a
  unidade "linha de text object" deixa de bastar. As larguras reais permitem
  cair para agrupamento por glifo, então a mitigação existe.
- Tabela que atravessa página não aparece em nenhuma das fixtures. Lógica de
  continuação existe no spike, só testada com página cortada artificialmente.
- Limiares (faixa de cabeçalho, distância entre linhas de uma célula) foram
  calibrados em dois PDFs. Cada PDF real que falhar vira fixture nova.

## Divergências encontradas

Registradas aqui; os specs não foram alterados junto com este ADR. Depois:
o item 1 e, do item 5, os cabeçalhos com `<br/>`, o layout de CDB e Tesouro
(coluna Atualização, cabeçalho e células multi-linha como no real) e o de
Aluguel de Ações (as 10 colunas) foram corrigidos no gerador da fixture; os
itens 2 a 4, em `specs/001-ingest-auvp360/{spec,plan}.md`. Continua em aberto:
alinhamentos de Ações e ETF diferentes do real.

1. **Fixture com números fora de pt-BR.** `mkpdf.py` imprime Quantidade do ETF
   (`18.40`) e Preço de CDB e Tesouro (`2418.7715`) sem formatação pt-BR. A
   regra do `plan.md` ("remove `.`, troca `,`") os leria 100× a 10.000× maiores,
   e nenhuma invariante H cobre essas colunas: o golden file gravaria o erro.
   O PDF real usa pt-BR nessas colunas. O spike acusa o problema na
   autoverificação da fixture.
2. **ETF "Exchange" não é coluna.** `spec.md` lista `Ativo · Exchange` como
   duas colunas; os dois PDFs imprimem uma coluna com rótulo empilhado.
3. **Multi-linha.** O `plan.md` supõe célula de duas linhas; nomes de ETF
   quebram em até três linhas antes da linha do ticker. O ponto médio entre
   rótulos como limite de coluna também erra palavras longas de nomes.
4. **Página da tabela de Ações.** O `plan.md` cita a página 12; no relatório
   real, Ações está em outra página (o ETF ocupa a 12). Âncoras textuais, não
   página, como o próprio `plan.md` manda.
5. **Fixture não representativa em layout:** cabeçalhos com `<br/>` literal,
   alinhamentos diferentes do real, CDB e Tesouro sem a coluna Atualização, e
   Aluguel de Ações com 8 das 10 colunas listadas no `spec.md`.
