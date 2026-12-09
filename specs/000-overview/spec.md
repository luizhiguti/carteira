# 000 — Visão geral do produto

## Problema

Kinvo, Investidor10 e Gorilla integram com a B3 e enxergam apenas ativos
custodiados nela. Cripto e investimentos internacionais ficam de fora, ou
dependem de lançamento manual. O resultado é que nenhum deles mostra o
patrimônio real.

O relatório **Visão 360°** do BTG agrega via Open Finance renda fixa, renda
variável, FIIs, cripto, ETFs internacionais e conta corrente num único PDF.
Ele tem o dado completo — só não tem histórico, nem consolidação entre pessoas,
nem nada além de tabelas estáticas.

Este app usa esse PDF como fonte de verdade.

## Usuários

Três carteiras independentes: eu, meu pai, minha mãe. Os três acessam as três
carteiras — não há segredo entre nós, e isolar dava trabalho sem benefício.

**Carteiras nunca são somadas.** Vê-se uma por vez. Não existe visão
consolidada, comparação lado a lado nem total agregado — a carteira ativa é
sempre uma só, e a interface deixa explícito qual é.

Isso é decisão de produto, não limitação técnica: patrimônio de terceiro
somado ao seu produz um número que não significa nada para ninguém.

## Postura em relação a um futuro SaaS

O MVP é para três pessoas. Mas o modelo de dados assume desde já um limite de
tenancy — a **account** — porque essa é uma das poucas decisões caras de
reverter. Hoje existe uma account com três membros.

O critério para decidir o que antecipar: **antecipa-se o que é impossível ou
doloroso de retrofitar; adia-se todo o resto.**

Antecipado (barato agora, caro depois):

- `account_id` como limite de isolamento, presente em toda tabela com dado de
  cliente, inclusive nas filhas — é o que permite ligar RLS no futuro sem
  migração.
- Armazenamento do PDF original. Sem ele não há reprocessamento quando o parser
  melhorar, e é o único item verdadeiramente irrecuperável da lista.
- `source` como registro de primeira classe, com as invariantes de reconciliação
  pertencendo ao adapter da fonte, não globais.
- `internal/ingest` sem dependência de persistência, extraível como serviço.
- UUID em toda chave primária.

Adiado (barato depois):

- Papéis além de owner/member, convites, billing, SSO, auditoria.
- Row Level Security. O schema fica pronto; liga-se quando houver um
  desconhecido no banco.
- Onboarding, self-service, multi-região.

Descartado:

- Schema ou banco por tenant. O volume por cliente é minúsculo e toda query já
  vive dentro de uma account. Revisitar só sob contrato enterprise, com ADR.

## Modelo de uso

O usuário gera o PDF no app do BTG quando quiser atualizar, e faz upload.
Não há integração automática e não há como gerar relatórios retroativos.

**Consequências que o desenho precisa absorver:**

- A série histórica começa vazia e cresce por acúmulo. **Ela fica tão completa
  quanto o número de arquivos enviados.** O app precisa ser útil com um único
  snapshot, senão fica inutilizável nos primeiros meses.
- A cadência é escolha do usuário — diária, semanal, mensal ou avulsa — e é
  declarada por carteira.
- A amostragem é irregular (pode ter 3 imports numa semana e nenhum em 2 meses).
  Gráficos usam eixo temporal real e não interpolam. Nada é anualizado.
- Uploads chegam fora de ordem. Backfill de doze arquivos de uma vez é caso
  normal, não excepcional.
- O usuário precisa de um empurrão de cadência, calibrado pela cadência que ele
  próprio declarou.
- **Cadência alta não melhora só a resolução do gráfico.** Como o custo
  acumulado de internacional e cripto vem no PDF, upload frequente permite
  isolar transações individuais; upload esparso colapsa várias num delta só e
  perde os preços intermediários de forma irreversível. Esse é o argumento
  honesto para pedir frequência — melhor que um badge insistindo "atualize".

## Escopo do MVP

Entra:

- Upload e parsing do PDF Visão 360°
- Reconciliação obrigatória contra os totais impressos
- Persistência de snapshots imutáveis e idempotentes
- Patrimônio de uma carteira: total, por mercado, por instituição, por classe
- Lista de posições com filtro e busca
- Top ativos por % do patrimônio total (cruzando mercados)
- Histórico de patrimônio ao longo dos snapshots
- Diff entre dois snapshots
- Vencimentos de renda fixa
- Seletor de carteira ativa, com contexto visível em toda tela
- Auth simples (3 usuários)

Não entra:

- Consolidação, soma ou comparação entre carteiras (ver Não-objetivos)
- Rentabilidade por ativo, TWR, XIRR
- Proventos e dividendos
- Transações e aportes
- Metas de alocação e rebalanceamento
- Import de outras fontes

## Não-objetivos (permanentes)

- Não é robô de investimento nem dá recomendação.
- Não executa ordem, não conecta em corretora.
- Não substitui o extrato oficial da instituição.
- **Não consolida carteiras.** Nenhuma tela, endpoint ou export soma valores de
  carteiras diferentes. Se um dia isso for revisitado, exige ADR novo.

## O que o PDF NÃO tem

Documentado aqui porque define o teto do que o app consegue calcular:

| Faltando | Impacto |
|---|---|
| Preço médio de ações e FIIs | Sem rentabilidade em RV Brasil. ETFs internacionais e cripto **têm** custo, ações e FIIs não. |
| Proventos (dividendos, JCP) | Sem yield, sem renda passiva. Só existe "Aluguel de Ações". |
| Transações | O PDF é foto, não extrato. Sem fluxo de caixa não há TWR. |

Dois caminhos para fechar o gap na Fase 2, complementares:

**Delta de custo entre snapshots.** ETFs internacionais trazem `Custo base` e
cripto traz `Valor investido` — ambos acumulados. Cruzar a variação desses
campos com a variação de quantidade entre dois snapshots identifica compra ou
venda no intervalo, sem integração nenhuma. Resolve internacional e cripto.
Não resolve ações e FIIs, que não têm custo no PDF.

**`movimentacao.xlsx` da Área do Investidor da B3.** É um arquivo, não
integração, e traz histórico completo de compras, vendas e proventos para o
que está custodiado na B3. Resolve ações e FIIs, e é a única fonte de
proventos.

## Glossário

- **Snapshot** — foto completa da carteira numa data de referência, originada de
  um PDF. Imutável.
- **Data de referência** — o campo "Atualização" do PDF, não a data de geração.
- **Posição** — linha de um ativo dentro de um snapshot.
- **Perímetro** — o conjunto de instituições que o Open Finance enxerga. O que
  está fora do perímetro não existe para o app.
- **Reconciliação** — validação dos totais parseados contra os totais impressos.
- **Mercado** — taxonomia do PDF: Renda Fixa, Renda Variável, Internacional,
  CriptoAtivos, Conta Corrente, Valores em Trânsito.
- **Classe/Estratégia** — taxonomia secundária do PDF: Pré-fixado, Inflação,
  Pós-fixado, Renda Variável, Alternativo.

## Invariantes de reconciliação

O relatório é redundante: os mesmos valores aparecem em seções diferentes.
Isso é usado como teste de integridade do parser. Tolerância de **R$ 0,05** por
soma, para absorver arredondamento.

### Hard — falham o import

Os valores da coluna de exemplo vêm de `testdata/fixture-sintetica.pdf` — uma
carteira **fictícia**, gerada por `tools/gen-fixture`. Nenhum número neste
repositório corresponde a carteira real (ver ADR 0004).

| # | Invariante | Verificado na fixture sintética |
|---|---|---|
| H1 | Σ(mercados) = total do patrimônio | 229.571,97 |
| H2 | Σ(instituições) = total do patrimônio | 229.571,97 |
| H3 | Σ(CDB, LCA, RDB) + Σ(Tesouro Direto) = mercado Renda Fixa | 2.557,45 + 2.087,02 + 706,81 + 3.740,64 + 5.749,22 + 2.523,20 = 17.364,34 |
| H4 | Σ(ações) + Σ(FIIs) + Σ(aluguel.resultado_líquido) = mercado Renda Variável | 71.532,00 + 49.449,00 + 0,11 = 120.981,11 |
| H5 | Σ(cripto) = mercado CriptoAtivos | 16.331,74 |
| H6 | Σ(ETFs internacionais) + CC internacional = instituição internacional (BTG Internacional) | 63.730,94 + 6,31 = 63.737,25 |
| H7 | Σ(contas correntes, inferidas incluídas) = mercado Conta Corrente | 47,29 + 6,31 + 8.412,66 (inferida) = 8.466,26 |
| H8 | Σ(renda fixa por emissor) = mercado Renda Fixa | 12.013,06 + 2.418,77 + 138,68 + 2.087,02 + 706,81 = 17.364,34 |
| H9 | Σ(classes onshore) = Σ(instituições onshore) − CC onshore − valores em trânsito | 165.834,72 − 8.459,95 − 318,40 = 157.056,37 |
| H10 | Σ(fundos de investimento) = mercado Fundos | 1.519,92 + 859,26 = 2.379,18 |

H3 cobre a renda fixa bancária (lista fechada em `specs/002`) e o Tesouro,
inclusive a série impressa sem o prefixo `TESOURO DIRETO - ` (`LTN`). O mercado
aparece como `Fundos` nas páginas de resumo e como `Fundos de Investimento` no
subtítulo da carteira: são o mesmo.

**Conta corrente inferida.** Instituição que só tem saldo em conta (BTG
Banking, um banco comercial) não ganha tabela nas páginas da carteira: aparece
apenas nos resumos, por instituição e no mercado Conta Corrente. Toda
instituição do resumo sem nenhuma tabela na carteira vira uma conta corrente
inferida, com o valor do resumo e a data de referência. H7 é o que confere a
inferência: se aquele dinheiro não fosse conta corrente, o mercado não fecha.

**Onshore e offshore.** Instituição offshore é a que tem posição na seção
Internacional da carteira (ETF ou conta corrente internacional); as demais do
resumo são onshore (H6, H9, S1).

### Soft — geram warning, não bloqueiam

| # | Invariante | Observação |
|---|---|---|
| S1 | Liquidez Onshore total = Σ(instituições onshore) | Relatórios reais já apresentaram divergência interna nessa seção, com a instituição internacional aparecendo com saldo diferente do da conta corrente internacional. Inconsistência da fonte, não do parser. |
| S2 | Σ(percentuais) de cada tabela = 100% | Arredondamento a 2 casas quase nunca fecha exato: a folga é 0,005 ponto percentual por linha, o máximo que o arredondamento explica. |

## Anomalias conhecidas da fonte

- **Preços defasados.** Renda variável vem D-1; renda fixa e cripto vêm D0.
- **Câmbio fixo e defasado.** O rodapé declara uma taxa USD com data anterior à
  do relatório. Guardar `fx_rate` e `fx_rate_date` no snapshot.
- **Valores internacionais já convertidos.** O PDF entrega BRL; o USD nativo só
  é recuperável dividindo pela `fx_rate`.
- **Vencimentos implausíveis.** Relatórios reais já trouxeram título público com
  vencimento a mais de 50 anos, provável defeito da fonte. Parseie como veio,
  não corrija. Sinalize na UI se a data for > 40 anos no futuro.
- **Renda fixa não tem identificador estável.** Sem ISIN, sem código. Ver chave
  sintética em `specs/002-dominio-snapshot/spec.md`.
- **Nome do titular vem mascarado** no PDF, com apenas alguns caracteres
  visíveis. Não serve para identificar a carteira — o vínculo é feito no upload.

## Roadmap

| Fase | Conteúdo |
|---|---|
| 0 | Spike de extração de PDF (timebox: 1 sessão). Prova que dá para reconstruir as tabelas. |
| 1 | MVP conforme escopo acima. |
| 2 | Reconstrução de transações por delta de custo (internacional e cripto). Import de `movimentacao.xlsx` da B3 → ações, FIIs, proventos, preço médio. |
| 3 | Rentabilidade (TWR + XIRR), metas de alocação, alertas. Ingestão sem upload manual: endereço de e-mail por carteira, ou pasta observada. |
| 4 | Se virar produto: multi-tenant, billing, outras fontes de PDF. |
