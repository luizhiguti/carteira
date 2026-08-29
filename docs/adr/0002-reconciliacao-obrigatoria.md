# ADR 0002 — Reconciliação obrigatória no import

**Status:** aceito · 2026-08

## Contexto

Parsing de PDF falha silenciosamente. Uma coluna deslocada vira um número
plausível no lugar errado, e o usuário só descobre meses depois — quando já não
confia em mais nada do app.

O relatório Visão 360° é redundante por acidente: os mesmos valores aparecem em
seções diferentes (patrimônio total × soma dos mercados × soma das instituições;
mercado de renda fixa × soma dos papéis × soma por emissor).

## Decisão

Nove invariantes hard verificadas em todo import, com tolerância de R$ 0,05.
Violação faz o import inteiro falhar. Nunca importar parcial, nunca ajustar
valor para fechar, nunca degradar para warning.

## Consequências

Positivas: o parser é auto-verificável. Mudança de layout do BTG aparece como
erro explícito no primeiro import, não como número errado silencioso. Custa
~50 linhas de código.

Negativas: import pode falhar por inconsistência da própria fonte. Mitigado
separando duas invariantes conhecidamente instáveis como soft — o PDF de
07/08/2026 já traz uma divergência interna na Liquidez Onshore do BTG
Internacional (R$ 0,82 contra R$ 4,18).
