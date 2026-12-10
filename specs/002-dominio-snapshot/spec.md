# 002 — Domínio e modelo de dados

## Princípios

1. **Snapshot é imutável.** Nunca se edita uma posição. Correção = novo import.
2. **Nada de valor derivado no banco.** Percentuais, agregações e rankings são
   calculados na leitura. O que se persiste é o que o PDF afirmou.
3. **Ativo é registro canônico, posição é ocorrência.** Um mesmo ativo aparece
   em N snapshots; a identidade dele precisa ser estável entre eles.

## Entidades

```
Account ──< Membership >── User
   │
   └──< Portfolio ──< Snapshot ──< Position >── Asset
                                      │
                                      └──>── Institution
```

`Account` é o limite de isolamento e, num futuro SaaS, a unidade de cobrança.
Hoje existe uma só. Carteira pertence à account, nunca ao usuário — é o que
permite que amanhã uma account tenha vários membros com papéis diferentes sem
tocar em nenhuma query.

`Asset` e `Institution` são **dados de referência globais**, sem `account_id`.
Duas accounts que detêm PETR4 compartilham a mesma linha, e isso é desejado: a
`asset_key` é derivada deterministicamente, então colidir é o comportamento
correto, não vazamento.

## Identidade de ativo

O maior problema do domínio: renda fixa não tem ticker nem ISIN no PDF. A
chave precisa ser derivada de forma determinística, senão a mesma NTN-B vira
um ativo novo a cada import e o histórico quebra.

| Classe | `asset_key` |
|---|---|
| Ação, FII | `BR:{TICKER}` — `BR:PETR4` |
| ETF internacional | `US:{TICKER}:{EXCHANGE}` — `US:SPHQ:NYSE ARCA` |
| Cripto | `CRYPTO:{CODIGO}` — `CRYPTO:XBT` |
| CDB, LCA, RDB | `RF:{TIPO}:{slug(emissor)}:{vencimento}:{slug(taxa)}` — `RF:LCA:…` |
| Tesouro Direto | `RF:TD:{serie}:{vencimento}` — `RF:TD:NTN-B1:2055-05-15`, `RF:TD:LTN:2029-01-01` |
| Fundo de investimento | `FUNDO:{slug(nome)}` — o PDF não traz CNPJ |
| Conta corrente | `CC:{slug(instituicao)}` — inclusive a inferida de instituição sem tabela (specs/000) |
| Aluguel de ações | não vira ativo — ver abaixo |

`slug()` = maiúsculas, sem acento, não-alfanumérico vira `_`, colapsa repetidos.

**Justificativa para incluir a taxa na chave do CDB:** é comum a carteira ter
vários CDBs do mesmo emissor indexados ao CDI com vencimentos diferentes.
Emissor + vencimento já os separa, mas dois CDBs do mesmo emissor com o mesmo
vencimento e taxas diferentes são possíveis. A taxa entra por segurança.

**Limitação aceita:** dois CDBs idênticos em emissor, vencimento e taxa colapsam
numa chave só. É aceitável — economicamente são o mesmo papel, e o PDF não dá
como distingui-los.

**LCA e RDB** têm o mesmo layout e a mesma regra de chave do CDB; o `TIPO` é o
título da tabela. A lista é fechada: um título de renda fixa bancária ainda não
previsto (LCI, por exemplo) faz o import falhar até ser incluído aqui.

**LTN avulsa.** Fora do BTG, o título público pode vir numa tabela intitulada
só com a série (`LTN`), sem o prefixo `TESOURO DIRETO - `. É o mesmo papel:
vira Tesouro Direto com série = título, e o mesmo título em duas instituições
resolve para o mesmo ativo. Só séries conhecidas são aceitas sem prefixo.

**Fundo sem CNPJ.** A chave é o nome como impresso, normalizado. Se o
administrador renomear o fundo, o histórico quebra em dois ativos — aceitável
até o PDF trazer um identificador.

## Aluguel de ações

Não é posição patrimonial. As ações emprestadas continuam na tabela de Ações e
já estão contadas. O que existe é um contrato com resultado acumulado. Modelar
como tabela separada `stock_lending_contracts`, ligada ao snapshot, cujo
`net_result` entra apenas na invariante H4.

## Schema

```sql
create table accounts (
  id         uuid primary key default gen_random_uuid(),
  name       text not null,
  created_at timestamptz not null default now()
);

create table users (
  id            uuid primary key default gen_random_uuid(),
  email         text not null unique,
  name          text not null,
  password_hash text not null,
  created_at    timestamptz not null default now()
);

create table memberships (
  account_id uuid not null references accounts(id),
  user_id    uuid not null references users(id),
  role       text not null default 'member',   -- owner | member
  created_at timestamptz not null default now(),
  primary key (account_id, user_id)
);

-- Registro de fontes de import. Hoje só AUVP_360; cada fonte carrega o id do
-- seu parser e o conjunto de invariantes que valem para ela.
create table sources (
  id         text primary key,        -- AUVP_360
  name       text not null,
  parser_id  text not null,
  enabled    boolean not null default true
);

create table portfolios (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  name           text not null,
  target_cadence text not null default 'MONTHLY',  -- DAILY | WEEKLY | MONTHLY | AD_HOC
  created_at     timestamptz not null default now(),
  unique (account_id, id)              -- alvo das FKs compostas (ver Notas)
);

create index portfolios_account on portfolios (account_id);

create table institutions (
  id   uuid primary key default gen_random_uuid(),
  slug text not null unique,   -- BTG_INVESTIMENTOS, NUBANK
  name text not null,
  is_offshore boolean not null default false
);

create table assets (
  id          uuid primary key default gen_random_uuid(),
  asset_key   text not null unique,
  ticker      text,
  name        text not null,
  market      text not null,   -- RENDA_FIXA, RENDA_VARIAVEL, INTERNACIONAL, CRIPTO, CONTA_CORRENTE, FUNDOS, TRANSITO
  asset_type  text not null,   -- ACAO, FII, ETF, CDB, LCA, RDB, TESOURO_DIRETO, FUNDO, CRIPTO, CONTA_CORRENTE
  currency    text not null default 'BRL',
  exchange    text,
  issuer      text,
  maturity    date,
  rate_text   text,            -- 'CDI', 'IPCA + 6,83%', '14,80% a.a.' — como veio
  created_at  timestamptz not null default now()
);

create table snapshots (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  portfolio_id   uuid not null,
  reference_date date not null,          -- campo "Atualização" do PDF
  generated_at   timestamptz,            -- "Gerado em" do PDF
  source_id      text not null references sources(id),
  file_sha256    text not null,          -- hash do arquivo; dedup de reenvio
  content_sha256 text not null,          -- hash das posições parseadas; detecta
                                         -- snapshots economicamente idênticos
  file_name      text not null,
  storage_key    text not null,          -- caminho do PDF original no Blobstore
  total_gross    numeric(20,8) not null,
  fx_rate        numeric(20,8),
  fx_rate_date   date,
  broker_account_masked text,            -- conta mascarada da capa do PDF
  risk_profile   text,
  raw_text       text,                   -- texto extraído, para debug
  imported_at    timestamptz not null default now(),
  superseded_at  timestamptz,
  unique (account_id, id),
  foreign key (account_id, portfolio_id) references portfolios (account_id, id)
);

create unique index snapshots_active_per_date
  on snapshots (portfolio_id, reference_date)
  where superseded_at is null;

create unique index snapshots_file_hash
  on snapshots (portfolio_id, file_sha256);

create table positions (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  snapshot_id    uuid not null,
  asset_id       uuid not null references assets(id),
  institution_id uuid not null references institutions(id),
  quantity       numeric(30,14) not null,
  price          numeric(20,8),
  gross_value    numeric(20,8) not null,
  net_value      numeric(20,8),
  avg_price      numeric(20,8),          -- só ETF internacional
  cost_basis     numeric(20,8),          -- ETF internacional e cripto
  liquidity_band text,                   -- D0_D1, D2_D5, ACIMA_5_ANOS, TRANSITO
  strategy       text,                   -- PRE_FIXADO, INFLACAO, POS_FIXADO, RENDA_VARIAVEL, ALTERNATIVO
  priced_at      date not null,          -- coluna "Atualização" da linha
  redemption_text text,                  -- prazo de resgate do fundo como impresso: 'D+1'
  inferred       boolean not null default false, -- conta corrente sem tabela no PDF, valor do resumo (specs/000)
  foreign key (account_id, snapshot_id) references snapshots (account_id, id) on delete cascade
);

create index positions_snapshot on positions (snapshot_id);
create index positions_asset on positions (asset_id);
create index positions_account on positions (account_id);

create table stock_lending_contracts (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid not null references accounts(id),
  snapshot_id    uuid not null,
  asset_id       uuid not null references assets(id),
  institution_id uuid not null references institutions(id),
  quantity       numeric(30,14) not null,
  side           text not null,          -- DOADOR, TOMADOR
  operation_date date not null,
  maturity_date  date not null,
  annual_rate    numeric(10,6),
  reference_value numeric(20,8),
  transfer_value numeric(20,8),          -- "Valor de repasse"
  contracted_value numeric(20,8),
  net_result     numeric(20,8) not null,
  foreign key (account_id, snapshot_id) references snapshots (account_id, id) on delete cascade
);

create index stock_lending_contracts_snapshot on stock_lending_contracts (snapshot_id);

create table import_warnings (
  id          uuid primary key default gen_random_uuid(),
  account_id  uuid not null references accounts(id),
  snapshot_id uuid not null,
  code        text not null,             -- S1, S2, IMPLAUSIBLE_MATURITY
  message     text not null,
  foreign key (account_id, snapshot_id) references snapshots (account_id, id) on delete cascade
);

create index import_warnings_snapshot on import_warnings (snapshot_id);
```

## Notas

- `quantity` com 14 casas por causa de cripto, que vem com 12 a 14 decimais.
- `rate_text` guarda a taxa como string. Interpretar `IPCA + 6,83%` em
  componentes é problema da Fase 3, não do MVP.
- `raw_text` custa espaço mas paga sozinho no primeiro bug de parsing em
  produção. Cortar se passar de 1MB por snapshot.
- Sem tabela de `cash_flows` no MVP — entra na Fase 3 junto com rentabilidade.
- **`account_id` denormalizado nas tabelas filhas** é redundante hoje: dá para
  chegar nele por `positions → snapshots → portfolios`. A redundância existe
  para permitir ligar Row Level Security depois sem migração de dados, e de
  quebra evita três joins em toda query. A consistência é garantida pelo banco
  com **FKs compostas**: `portfolios` e `snapshots` expõem `unique (account_id,
  id)`, e cada filha referencia `(account_id, portfolio_id)` ou `(account_id,
  snapshot_id)`. Uma posição com `account_id` diferente do do seu snapshot é
  rejeitada no insert — sem trigger, e sem depender do chamador.
- `stock_lending_contracts` guarda a instituição e o valor de repasse, como o
  PDF os imprime. `positions.redemption_text` guarda o prazo de resgate do
  fundo (`D+1`) como veio; não é `liquidity_band`, que é a classificação da
  página de Liquidez.
- `sources` como tabela em vez de enum: um SaaS terá um parser por corretora, e
  as invariantes de reconciliação pertencem à fonte. As dez invariantes atuais
  são do `AUVP_360`, não do domínio.
- `is_offshore` na instituição resolve o corte onshore/offshore das invariantes
  H9 e S1.

## Cadência e resolução do histórico

A série histórica é construída exclusivamente por upload. Ela fica tão completa
quanto o número de arquivos enviados — não há integração, não há preenchimento.
A cadência é escolha do usuário e declarada em `portfolios.target_cadence`, que
serve só para calibrar o aviso de desatualização: "há 12 dias" é sinal de alerta
para quem declarou cadência semanal e ruído para quem declarou mensal.

**A cadência determina quanto do extrato é recuperável.** ETFs internacionais
carregam `Custo base` e cripto carrega `Valor investido` — ambos acumulados. A
diferença desses campos entre dois snapshots, cruzada com a variação de
quantidade, identifica compra ou venda no intervalo. Com cadência diária,
quase toda transação é isolada individualmente. Com cadência anual, doze
compras colapsam num delta único e os preços intermediários se perdem para
sempre.

Isso não vale para ações e FIIs, que não têm custo no PDF. Ver Fase 2.

### Snapshots economicamente idênticos

Preços de renda variável vêm D-1. Um PDF gerado no sábado e outro no domingo
carregam os mesmos preços de sexta, mas têm `file_sha256` diferente porque o
campo "Gerado em" muda. Daí `content_sha256`: hash canônico sobre as posições
parseadas, ignorando metadados de geração.

Snapshot com `content_sha256` igual ao anterior **é armazenado normalmente** —
é uma observação legítima daquela data. Mas a UI colapsa pontos consecutivos
idênticos no gráfico, e o import informa "nenhuma mudança desde
{data_anterior}" em vez de fingir que houve atualização.

## Ordem de chegada

Snapshots são independentes e chaveados por `reference_date`. Nada no sistema
pode assumir que os uploads chegam em ordem cronológica: subir março depois de
junho tem que produzir exatamente o mesmo estado final que a ordem inversa.

Consequência prática: `diff` e histórico ordenam por `reference_date`, nunca
por `imported_at`. Backfill de doze arquivos de uma vez é caso normal, não
excepcional.

## Séries temporais irregulares

O histórico de patrimônio é `select reference_date, total_gross from snapshots
where portfolio_id = $1 and superseded_at is null order by reference_date`.

Não preencher lacunas. Não interpolar. O front recebe os pontos reais e
desenha com escala temporal contínua — dois pontos separados por 3 meses
precisam parecer separados por 3 meses.

## Diff entre snapshots

Full outer join de `positions` por `asset_id` entre dois snapshots, produzindo
`ADICIONADO`, `REMOVIDO`, `QUANTIDADE_ALTERADA`, `SO_PRECO_MUDOU`. Query pura,
sem tabela nova.
