---
name: sdd-workflow
description: >-
  Use this skill to guide and enforce the Spec-Driven Development (SDD) lifecycle:
  verifying specs, checking plans, executing tasks atomically, and updating checklists.
---

# Spec-Driven Development (SDD) Workflow

Este skill governa a execução rigorosa do desenvolvimento orientado a especificações no repositório.

## Ciclo de Vida da Feature

Para qualquer alteração ou nova funcionalidade, siga rigorosamente a sequência:

```
[specs/<id>/spec.md] (Requisitos & Invariantes)
        │
        ▼
[specs/<id>/plan.md] (Arquitetura & Estratégia Técnica)
        │
        ▼
[specs/<id>/tasks.md] (Checklist Executável de Tarefas)
        │
        ▼
[Implementação Atômica + Testes]
        │
        ▼
[Atualização do Checklist em tasks.md]
        │
        ▼
[Commit Local com Diff Limpo]
```

## Regras de Execução

1. **Leitura Prévia Obrigatória:**
   - Nunca escreva uma linha de código em `internal/` ou `cmd/` sem antes ler o `spec.md` correspondente.
   - Identifique quais invariantes de negócio ou de reconciliação são afetadas.

2. **Plano Técnico (`plan.md`):**
   - Se um `plan.md` não existir para o spec em andamento, ele deve ser rascunhado e validado antes da implementação.
   - Decisões estruturais divergentes devem gerar um ADR em `docs/adr/`.

3. **Rastreabilidade em `tasks.md`:**
   - Execute uma tarefa (ou bloco coeso de tarefas) por vez.
   - Marque a caixa `- [x]` no `tasks.md` assim que a tarefa passar nos testes.
   - O commit deve conter tanto o código da funcionalidade quanto o `tasks.md` atualizado.

4. **Tratamento de Inconsistências:**
   - Se o código encontrar um caso não previsto pelo spec ou uma contradição de negócio, **não presuma nem improvise**.
   - Pause a execução, consulte o usuário e atualize o `spec.md` antes de prosseguir.
