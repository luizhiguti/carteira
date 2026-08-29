# ADR 0004 — Dados sensíveis e repositório público

**Status:** aceito · 2026-08

## Contexto

O repositório pode vir a ser público, como portfólio. O produto processa o
patrimônio integral de três pessoas físicas — o autor e seus pais. Os pais não
escolheram ser expostos.

Duas propriedades tornam isso irreversível se mal decidido:

1. **Histórico de git é permanente.** Um segredo commitado e enviado não é
   removido por um commit posterior. `git filter-repo` reescreve, mas forks,
   caches do GitHub e crawlers já podem ter cópia. Entre push e primeiro
   crawler há minutos.
2. **Regra em `CLAUDE.md` é direcionamento, não enforcement.** Reduz muito a
   probabilidade de erro do agente, mas não é controle de segurança contra
   erro humano nem contra `git add -A` distraído.

Portanto a decisão a tomar não é "público ou privado" — é se dado real chega a
entrar no git. Só a segunda é irreversível.

## Decisão

**Nenhum dado financeiro real entra no repositório, desde o commit #1,
independentemente de o repo ser público ou privado.**

Consequências operacionais:

- Duas fixtures, com papéis distintos. `testdata/fixture-sintetica.pdf` é
  versionada: dados fictícios gerados por `tools/gen-fixture`, aritmeticamente
  consistentes o bastante para exercitar as nove invariantes, e roda em CI.
  `testdata/real.pdf` **não** é versionada: é o único teste fiel de extração e
  roda só na máquina do autor, com `t.Skip` quando ausente.
- O `.gitignore` bloqueia `*.pdf` e abre exceção por **caminho exato**, não por
  padrão. Um padrão como `*_sintetico_*.pdf` seria frouxo: bastaria renomear o
  arquivo real para escapar.
- Specs e ADRs usam valores inventados. Números reais, quando necessários para
  conferência, vivem em `*.local.md`, gitignored.
- `storage/` (Blobstore com os PDFs de todos os imports) nunca é versionado.
- Sem screenshots do dashboard com saldo real. `*.png` é bloqueado por padrão.
- Hook `pre-commit` em `scripts/hooks/` como rede de segurança: bloqueia PDFs,
  golden files, dumps, padrões de CPF e de conta mascarada.

## Sobre publicar

**Decisão: público desde o commit #1.** O argumento é de disciplina — repo
privado tolera atalho, e atalho de dado sensível é o tipo que não se desfaz.
Sendo público desde o início, a regra é testada todo dia em vez de ser adiada
para uma faxina futura que provavelmente falharia sob pressa.

O custo aceito é que os primeiros commits mostram um projeto incompleto. Em
troca, nunca existe o momento perigoso da "limpeza antes de abrir".

Antes de tornar público, verificar manualmente:

- [ ] `git log -p | grep -iE 'CPF|\*{4,}[0-9]|Relat.rio de Investimentos'`
- [ ] Nenhum `.pdf` em nenhum ponto do histórico:
      `git log --all --diff-filter=A --name-only --pretty=format: | sort -u | grep -i pdf`
- [ ] Specs e ADRs sem valores reais
- [ ] README sem screenshot com saldo
- [ ] `.env` ausente do histórico
- [ ] Nomes dos pais ausentes em qualquer lugar, inclusive autor de commit
      (`git log --format='%an %ae' | sort -u`)

## Consequências

Positivas: publicar vira decisão reversível e de baixo risco. Os pais não
dependem de disciplina contínua do autor para não serem expostos.

Negativas: o golden test — que é o mecanismo central de regressão do parser —
não roda em CI enquanto não houver fixture sintética. É perda real de cobertura,
aceita conscientemente. Construir um gerador de PDF sintético que imite o
layout do relatório é candidato natural para a Fase 2.

## Alternativa descartada

Commitar o PDF real em repo privado e "limpar depois" antes de abrir. Depende
de reescrita de histórico funcionar perfeitamente numa única tentativa, sob a
pressão de já querer publicar. É exatamente o cenário em que se erra.
