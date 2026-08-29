# ADR 0001 — PDF Visão 360° como fonte única no MVP

**Status:** aceito · 2026-08

## Contexto

Consolidar carteira exige dados de B3, exchanges de cripto e corretora
internacional. Integrar com cada um é caro e é exatamente onde os concorrentes
param. O relatório Visão 360° do BTG já agrega tudo via Open Finance.

## Decisão

O MVP tem uma única fonte: upload manual do PDF. Sem integração, sem scraping,
sem API de terceiro.

## Consequências

Positivas: escopo pequeno, sem credencial de terceiro guardada, sem quebra por
mudança de API alheia, cobertura de ativos que nenhum concorrente tem.

Negativas: sem preço médio de ações e FIIs, sem proventos, sem transações — o
que exclui rentabilidade do MVP. Depende de o usuário lembrar de gerar o PDF.
Quebra se o BTG mudar o layout do relatório (mitigado por golden tests e
reconciliação, que falham alto e claro em vez de silenciosamente).

## Alternativas descartadas

Integração B3 via CEI (não resolve cripto e internacional — é o problema que
estamos fugindo). Lançamento manual de tudo (o usuário já tem isso e não usa).
