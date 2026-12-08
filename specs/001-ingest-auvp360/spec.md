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
| `testdata/fixture-sintetica.pdf` | sim | Dados fictícios, gerado por `tools/gen-fixture`. Roda em CI. Cobre seções, schemas e as nove invariantes. Não reproduz a emissão de texto do gerador do BTG. |
| `testdata/real.pdf` | **não** | Relatório real. Único teste fiel de extração. Roda só na máquina do autor; o teste faz `t.Skip` se ausente. |

Nunca commitar o PDF real para "consertar" um teste pulado.

## Seções a extrair

Nem toda seção vira posição. Algumas servem só para reconciliação.

| Seção do PDF | Uso |
|---|---|
| Capa (conta, perfil, período, data de geração) | Metadados do snapshot |
| Visão do patrimônio — total | Reconciliação (H1, H2) |
| Visão do patrimônio — por instituição | Reconciliação + dimensão |
| Visão do patrimônio — por mercado | Reconciliação + dimensão |
| Rodapé de câmbio | `fx_rate` + `fx_rate_date` do snapshot |
| Instituições | Reconciliação (redundante com a capa) |
| Distribuição por mercado | Reconciliação (redundante) |
| Liquidez Onshore (agregada) | Dimensão de liquidez |
| Liquidez Onshore (por instituição) | Reconciliação soft (S1) |
| Classes de ativos Onshore (agregada) | Dimensão de classe |
| Classes de ativos Onshore (por instituição) | Reconciliação (H9) |
| Renda Fixa Onshore — por emissor | Reconciliação (H8) |
| Carteira — Conta Corrente | **Posições** |
| Carteira — Internacional (Conta Corrente) | **Posições** |
| Carteira — Internacional (ETF) | **Posições** |
| Carteira — Renda Fixa (CDB) | **Posições** |
| Carteira — Renda Fixa (Tesouro Direto, N tabelas) | **Posições** |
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

**Tesouro Direto** — mesmo shape do CDB, mas aparece em **múltiplas tabelas
separadas** (uma por série: `NTNB-P`, `NTN-B1`, ...). O parser precisa iterar
sobre todas as tabelas sob o cabeçalho "Renda Fixa", não assumir uma só.

**Aluguel de Ações** — `Ação · Quantidade · Posição · Data da operação · Data de vencimento · Taxa ano % · Valor de referência · Valor de repasse · Valor contratado · Resultado líquido`
Não é posição patrimonial: as ações já estão contadas na tabela de Ações. Só o
`Resultado líquido` entra no total de Renda Variável (invariante H4).

**CriptoAtivos** — `Produto · Quantidade disponível · Valor investido · Saldo bruto`
Quantidade com 12–14 casas decimais. Não trunque.

**Conta Corrente** — `Data · Saldo`

## Critérios de aceite

1. Dado `testdata/fixture-sintetica.pdf`, o parser produz um `Snapshot` que
   bate byte a byte com `testdata/fixture-sintetica.golden.json`.
1b. Dado `testdata/real.pdf`, quando presente, o parser passa as nove
   invariantes. Ausente, o teste é pulado, não falha.
2. Todas as invariantes hard de `000-overview` passam com tolerância R$ 0,05.
3. Na fixture sintética: 5 posições de renda fixa, 12 ações, 6 FIIs, 5 ETFs,
   2 criptos, 4 contas correntes e 2 contratos de aluguel.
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
