# ADR 0003 — Modelo de tenancy e caminho para SaaS

**Status:** aceito · 2026-08

## Contexto

O MVP atende três pessoas da mesma família. Existe a intenção de, talvez, virar
produto — SaaS de consolidação de carteira, ou um serviço de extração de
relatórios de corretora vendido como API.

O erro comum aqui é escolher um dos dois extremos. Construir orgs, papéis,
convites, billing e RLS para três usuários mata o MVP antes dele existir. Mas
espalhar `user_id` pelo schema garante reescrita de toda query no dia que
aparecer o primeiro cliente com mais de uma pessoa.

## Decisão

O critério é: **antecipa-se o que é impossível ou doloroso de retrofitar; adia-se
todo o resto.** Aplicando isso:

### Antecipado

1. **`accounts` como limite de tenancy.** Carteira pertence à account, não ao
   usuário. `memberships` liga usuários a accounts com um papel. Hoje: uma
   account, três membros, três carteiras, todo mundo vê tudo — uma por vez.

2. **`account_id` denormalizado em toda tabela com dado de cliente**, incluindo
   `positions`, `stock_lending_contracts` e `import_warnings`. Redundante hoje.
   É o que permite ligar Row Level Security no futuro com um `alter table` em
   vez de uma migração de dados.

3. **Armazenamento do PDF original** via interface `Blobstore`, com
   implementação em filesystem local. O único item da lista que é
   *irrecuperável*: não se busca depois um arquivo que nunca foi salvo. Sem ele
   não existe reprocessar o histórico quando o parser for corrigido — e ele
   será corrigido.

4. **`sources` como registro de primeira classe**, com as invariantes de
   reconciliação pertencendo ao adapter da fonte. As nove invariantes atuais são
   propriedade do relatório do BTG, não do domínio. Um SaaS terá um parser por
   corretora, cada um com suas próprias redundâncias internas para explorar.

5. **`internal/ingest` sem dependência de persistência.** Bytes entram, struct
   sai. Mantém viável extrair o parser como biblioteca ou serviço — que é
   exatamente o produto, caso o caminho escolhido seja o de API.

6. **UUID em toda chave primária.** Id sequencial vaza contagem de clientes.

### Adiado

Papéis além de `owner`/`member`, convites, billing, SSO, auditoria, onboarding
self-service, multi-região. Todos são aditivos: entram sem tocar no que já
existe.

Row Level Security fica adiada mas o schema nasce pronto. Liga-se quando houver
um desconhecido no banco — não antes, porque RLS atrapalha debug e complica
`sqlc` sem entregar nada com três usuários confiáveis.

### Descartado

**Schema por tenant ou banco por tenant.** O volume por cliente é minúsculo
(dezenas de posições, um punhado de snapshots por ano) e toda query já vive
dentro de uma account. Shared schema com `account_id` é o formato certo para
esse workload. Revisitar apenas sob exigência contratual de isolamento físico,
e com ADR próprio.

## Consequências

Positivas: o caminho para multi-tenant é aditivo. Nenhuma query precisa mudar
quando aparecer o primeiro cliente com equipe. Reprocessamento do histórico
continua possível. O parser permanece extraível.

Negativas: `accounts` e `memberships` são cerimônia pura para três pessoas —
duas tabelas e um join que não pagam nada hoje. O `account_id` denormalizado
precisa ser mantido consistente por disciplina no repositório, e um insert que
esqueça de preencher passa despercebido até virar bug de isolamento. Mitigação:
`not null` na coluna e teste que varre `queries.sql` procurando `select` em
tabela de cliente sem `account_id` no `where`.

## Nota sobre LGPD

Um snapshot contém o patrimônio integral de uma pessoa física. Enquanto for uso
familiar isso é irrelevante; no dia que houver terceiro no banco, vira dado
pessoal sensível sob a Lei 13.709/2018. Dois pontos herdados do MVP que
precisarão de revisão antes de qualquer cliente externo: a coluna `raw_text`
guarda o extrato completo em texto plano e acaba em todo backup, e o PDF no
Blobstore precisa de política de retenção e de exclusão a pedido. Nenhum dos
dois é problema agora — mas são dívida conhecida, não descuido.
