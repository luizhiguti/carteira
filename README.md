# Carteira

Consolidação de carteira de investimentos a partir do relatório
"Visão 360°" (BTG/AUVP Capital) em PDF. Uso familiar: três carteiras
independentes, nunca somadas.

Resolve o que Kinvo, Investidor10 e Gorilla não resolvem: cripto e
investimentos internacionais, que não passam pela B3.

## Por onde começar

1. **`PASSOS.md`** — bootstrap e ordem de execução. Comece aqui.
2. **`CLAUDE.md`** — regras do repo. O Claude Code lê automaticamente.
3. **`specs/000-overview/spec.md`** — o produto, o glossário e as nove
   invariantes de reconciliação.

## Stack

Go + PostgreSQL + sqlc no backend, Next.js + TypeScript + Tailwind no
frontend. Desenvolvido em Spec Driven Development: os specs em `specs/`
são contrato, não sugestão.

## Estado

Fase 0 concluída: a extração em Go passou o portão nos dois PDFs
(`docs/adr/0005-extracao-de-pdf.md`). Próximo: Etapa 4 de `PASSOS.md`, o
parser de verdade em `internal/ingest/auvp360`.
