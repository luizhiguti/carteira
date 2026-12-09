# 001 — Ingestão do PDF Visão 360°

## Objetivo

Transformar o PDF do relatório Visão 360° num snapshot
estruturado, validado e persistido. É o coração do produto e o maior risco
técnico.

## Entrada

PDF gerado pelo app do BTG/AUVP Capital. Documento nativo (texto vetorial, não
digitalizado). Layout de referência: `testdata/fixture-sintetica.pdf`.

Duas fixtures, com papéis distintos (ver ADR 0004):

| Arquivo | Versionado | Papel |
|---|---|---|
| `testdata/fixture-sintetica.pdf` | sim | Dados fictícios, gerado por `tools/gen-fixture`. Roda em CI. Cobre seções, schemas e as dez invariantes hard. Não reproduz a emissão de texto do gerador do BTG. |
| `testdata/real*.pdf` | **não** | Relatórios reais, um por carteira (`real.pdf`, `real-mother.pdf`…). Único teste fiel de extração. Roda só na máquina do autor, um subteste por arquivo; o teste faz `t.Skip` se não houver nenhum. |

Nunca commitar o PDF real para "consertar" um teste pulado.

## Seções a extrair

Nem toda seção vira posição. Algumas servem só para reconciliação.

| Seção do PDF | Uso |
|---|---|
| Capa (conta, perfil, período, data de geração) | Metadados do snapshot |
| Visão do patrimônio — total | Reconciliação (H1, H2) |
| Visão do patrimônio — por instituição | Ignorar: repete a página Instituições, com nomes truncados |
| Visão do patrimônio — por mercado | Ignorar: repete Distribuição por mercado |
| Rodapé de câmbio | `fx_rate` + `fx_rate_date` do snapshot |
| Instituições | Reconciliação (H2, H6, H9) + dimensão |
| Distribuição por mercado | Reconciliação (H1, H3–H5, H7, H8, H10) + dimensão |
| Liquidez Onshore (agregada) | Dimensão de liquidez |
| Liquidez Onshore (por instituição) | Reconciliação soft (S1) |
| Classes de ativos Onshore (agregada) | Reconciliação (H9) + dimensão de classe |
| Classes de ativos Onshore (por instituição) | Não lida: soma igual à da agregada, e a coluna Mercados ocupa várias linhas |
| Renda Fixa Onshore — por emissor | Reconciliação (H8) |
| Carteira — Conta Corrente | **Posições** |
| Carteira — Internacional (Conta Corrente) | **Posições** |
| Carteira — Internacional (ETF) | **Posições** |
| Carteira — Renda Fixa (CDB, LCA, RDB) | **Posições** |
| Carteira — Renda Fixa (Tesouro Direto, N tabelas; `LTN` sem prefixo) | **Posições** |
| Carteira — Fundos de Investimento | **Posições** |
| Carteira — Renda Variável (Ações) | **Posições** |
| Carteira — Renda Variável (Fundos Imobiliários) | **Posições** |
| Carteira — Renda Variável (Aluguel de Ações) | **Posições** (tipo especial) |
| Carteira — CriptoAtivos | **Posições** |
| Disclaimer, Fale Conosco, Índice | Ignorar |

## Colunas por tipo de tabela

Cada tipo tem shape próprio. O parser precisa de um schema por tabela.

**Ações / Fundos Imobiliários** — `Ação · Quantidade · Preço · Saldo bruto · Atualização`
Sem preço médio, sem custo. Deliberado: é limitação da fonte. As duas tabelas
têm **o mesmo cabeçalho** e podem dividir a página: quem as distingue é o
título da seção em negrito acima de cada uma.

**ETF internacional** — `Ativo/Exchange · Quantidade · Preço · Preço Médio · Custo base · Saldo · Atualização`
Única tabela com custo. `Ativo/Exchange` é **uma** coluna com rótulo empilhado
(o mesmo vale para `Preço Médio` e `Custo base`), não duas. A célula é
multi-linha: o nome em fonte normal, quebrando em 1 a 3 linhas, e por último
`TICKER | EXCHANGE` em fonte menor. As demais células da linha ficam
centralizadas verticalmente contra ela.

**CDB** — `Produto · Emissor · Vencimento · Taxa de aplicação · Quantidade · Preço · Saldo líquido · Saldo bruto · Atualização`
`Produto` e `Emissor` ocupam duas linhas na mesma célula.
`Taxa de aplicação` é texto livre: `14,80% a.a.`, `CDI`, `IPCA + 6,83%`.

**LCA, RDB** — mesmo shape do CDB, cada um na sua tabela, intitulada com o
tipo. Lista fechada: outro título (LCI, por exemplo) falha o import até ser
incluído aqui e em `specs/002`.

**Tesouro Direto** — mesmo shape do CDB, mas aparece em **múltiplas tabelas
separadas** (uma por série: `NTNB-P`, `NTN-B1`, ...). O parser precisa iterar
sobre todas as tabelas sob o cabeçalho "Renda Fixa", não assumir uma só. No
BTG o título é `TESOURO DIRETO - {série}`; em outra instituição pode vir só a
série (`LTN`, emissor Banco Central). Só séries conhecidas são aceitas sem o
prefixo.

**Uma seção, várias instituições.** O rótulo da instituição em negrito acima
das tabelas vale para as que vêm abaixo dele; páginas seguintes com o mesmo
título e subtítulo continuam a seção (Renda Fixa do BTG numa página, do Nubank
na seguinte).

**Aluguel de Ações** — `Ação · Quantidade · Posição · Data da operação · Data de vencimento · Taxa ano % · Valor de referência · Valor de repasse · Valor contratado · Resultado líquido`
Não é posição patrimonial: as ações já estão contadas na tabela de Ações. Só o
`Resultado líquido` entra no total de Renda Variável (invariante H4).

**Fundos de Investimento** — `Produto · Liquidez · Preço · Quantidade de cotas · Saldo bruto · Atualização`
Mercado próprio: `Fundos` nas páginas de resumo, `Fundos de Investimento` no
subtítulo da carteira. O nome do fundo quebra em várias linhas na mesma fonte.
`Liquidez` é o prazo de resgate como impresso (`D+1`). Sem CNPJ. O rótulo
`Quantidade de` / `cotas` sobe sozinho acima dos demais, que ficam centrados.

**CriptoAtivos** — `Produto · Quantidade disponível · Valor investido · Saldo bruto`
Quantidade com 12–14 casas decimais. Não trunque.

**Conta Corrente** — `Data · Saldo`
Só a conta da corretora tem tabela. Instituição que só tem saldo (BTG Banking,
banco comercial) aparece apenas nos resumos: o parser cria a conta corrente
dela, marcada como inferida, com o valor do resumo e a data de referência
(ver `specs/000`, H7).

## Critérios de aceite

1. Dado `testdata/fixture-sintetica.pdf`, o parser produz um `Snapshot` que
   bate byte a byte com `testdata/fixture-sintetica.golden.json`.
1b. Dado cada `testdata/real*.pdf` presente, o parser passa as dez
   invariantes hard. Ausente, o teste é pulado, não falha.
2. Todas as invariantes hard de `000-overview` passam com tolerância R$ 0,05.
3. Na fixture sintética: 8 posições de renda fixa (3 CDB, 1 LCA, 1 RDB e
   3 Tesouro, um deles `LTN` sem prefixo), 12 ações, 6 FIIs, 5 ETFs, 2 criptos,
   2 fundos, 3 contas correntes (uma inferida, de instituição sem tabela) e
   2 contratos de aluguel.
4. Um PDF com uma linha corrompida faz o import falhar inteiro, com mensagem
   nomeando a seção e a linha.
5. Reimportar o mesmo arquivo não cria snapshot duplicado.
6. Quantidade de cripto preserva todas as casas decimais.
7. `fx_rate` e `fx_rate_date` são extraídos do rodapé (na fixture: 5,42 e
   2026-03-10).

## Fora de escopo

- OCR (o PDF é nativo).
- Outros layouts de relatório.
- Detecção automática de qual carteira é — o usuário escolhe no upload.
