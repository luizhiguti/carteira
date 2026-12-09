package auvp360

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/shopspring/decimal"
)

// DefaultTolerance é a folga por soma das invariantes monetárias (specs/000):
// absorve o arredondamento a centavos do relatório.
var DefaultTolerance = decimal.RequireFromString("0.05")

// percentRounding é o erro máximo de um percentual impresso com 2 casas. S2
// tolera n x isso numa tabela de n linhas: é o que o arredondamento explica.
var percentRounding = decimal.RequireFromString("0.005")

// Violation é uma invariante que não fechou. Expected é o lado do resumo
// impresso; Actual, o calculado a partir das posições ou de outra tabela.
type Violation struct {
	Rule        string // "H4", "S1"
	Description string
	Expected    decimal.Decimal
	Actual      decimal.Decimal
	Difference  decimal.Decimal // Expected − Actual (specs/003)
}

func (v Violation) String() string {
	return fmt.Sprintf("%s %s: esperado %s, obtido %s, diferença %s",
		v.Rule, v.Description, brl(v.Expected), brl(v.Actual), brl(v.Difference))
}

// ReconcileError é a falha de reconciliação: todas as invariantes hard que
// não fecharam, na ordem H1…H10. O import falha inteiro (CLAUDE.md).
type ReconcileError struct{ Violations []Violation }

func (e *ReconcileError) Error() string {
	parts := make([]string, len(e.Violations))
	for i, v := range e.Violations {
		parts[i] = v.String()
	}
	return "reconciliação falhou: " + strings.Join(parts, "; ")
}

// ReconcileOptions configura Reconcile. O valor zero usa os defaults.
type ReconcileOptions struct {
	// Tolerance é a folga por soma monetária. Zero: DefaultTolerance (o PDF
	// arredonda a centavos, então tolerância zero exata não faz sentido).
	Tolerance decimal.Decimal
	// Logger recebe cada invariante soft violada como warning. Nil: não loga;
	// os warnings voltam de qualquer forma.
	Logger *slog.Logger
}

// check é uma invariante avaliada: os dois lados e a folga.
type check struct {
	rule, desc       string
	expected, actual decimal.Decimal
	tol              decimal.Decimal
}

func (c check) violation() (Violation, bool) {
	diff := c.expected.Sub(c.actual)
	if diff.Abs().LessThanOrEqual(c.tol) {
		return Violation{}, false
	}
	return Violation{Rule: c.rule, Description: c.desc, Expected: c.expected, Actual: c.actual, Difference: diff}, true
}

// Reconcile confere as invariantes de specs/000 no relatório parseado: o
// relatório é redundante, e o que o parser leu das posições tem que fechar
// com o que o PDF imprime nos resumos. Devolve as soft violadas como
// warnings e, se alguma hard falhou, *ReconcileError com todas elas.
// Nunca corrige valor nenhum.
func Reconcile(r *Report, opt ReconcileOptions) ([]Violation, error) {
	tol := opt.Tolerance
	if tol.IsZero() {
		tol = DefaultTolerance
	}
	if tol.IsNegative() {
		return nil, fmt.Errorf("reconciliação: tolerância negativa: %s", tol)
	}

	var hard []Violation
	for _, c := range hardChecks(r, tol) {
		if v, bad := c.violation(); bad {
			hard = append(hard, v)
		}
	}
	var warns []Violation
	for _, c := range softChecks(r, tol) {
		if v, bad := c.violation(); bad {
			warns = append(warns, v)
			if opt.Logger != nil {
				opt.Logger.LogAttrs(context.Background(), slog.LevelWarn, "invariante soft violada",
					slog.String("rule", v.Rule), slog.String("description", v.Description),
					slog.String("expected", v.Expected.StringFixed(2)), slog.String("actual", v.Actual.StringFixed(2)),
					slog.String("difference", v.Difference.StringFixed(2)))
			}
		}
	}
	if len(hard) > 0 {
		return warns, &ReconcileError{Violations: hard}
	}
	return warns, nil
}

func hardChecks(r *Report, tol decimal.Decimal) []check {
	s := r.Summary
	market := func(name string) decimal.Decimal {
		return sumOf(s.Markets, func(a Allocation) (decimal.Decimal, bool) { return a.Value, a.Name == name })
	}
	offshore := offshoreInstitutions(r)
	inst := func(off bool) decimal.Decimal {
		return sumOf(s.Institutions, func(a Allocation) (decimal.Decimal, bool) { return a.Value, offshore[a.Name] == off })
	}
	cash := func(m string) decimal.Decimal {
		return sumOf(r.Cash, func(c Cash) (decimal.Decimal, bool) { return c.Balance, c.Market == m })
	}
	value := func(a Allocation) (decimal.Decimal, bool) { return a.Value, true }

	cs := []check{
		{rule: "H1", desc: "Σ(mercados) = total do patrimônio",
			expected: s.Total, actual: sumOf(s.Markets, value)},
		{rule: "H2", desc: "Σ(instituições) = total do patrimônio",
			expected: s.Total, actual: sumOf(s.Institutions, value)},
		{rule: "H3", desc: "Σ(CDB, LCA, RDB) + Σ(Tesouro Direto) = mercado Renda Fixa",
			expected: market(MarketRendaFixa),
			actual:   sumOf(r.FixedIncome, func(f FixedIncome) (decimal.Decimal, bool) { return f.GrossValue, true })},
		{rule: "H4", desc: "Σ(ações) + Σ(FIIs) + Σ(aluguel.resultado_líquido) = mercado Renda Variável",
			expected: market(MarketRendaVariavel),
			actual: sumOf(r.Stocks, grossEquity).Add(sumOf(r.REITs, grossEquity)).
				Add(sumOf(r.StockLending, func(l StockLending) (decimal.Decimal, bool) { return l.NetResult, true }))},
		{rule: "H5", desc: "Σ(cripto) = mercado CriptoAtivos",
			expected: market(MarketCripto),
			actual:   sumOf(r.Crypto, func(c Crypto) (decimal.Decimal, bool) { return c.GrossValue, true })},
		{rule: "H6", desc: "Σ(ETFs internacionais) + CC internacional = instituição internacional",
			expected: inst(true),
			actual:   sumOf(r.ETFs, func(e ETF) (decimal.Decimal, bool) { return e.GrossValue, true }).Add(cash(MarketInternacional))},
		{rule: "H7", desc: "Σ(contas correntes) = mercado Conta Corrente",
			expected: market(MarketContaCorrente),
			actual:   sumOf(r.Cash, func(c Cash) (decimal.Decimal, bool) { return c.Balance, true })},
		{rule: "H8", desc: "Σ(renda fixa por emissor) = mercado Renda Fixa",
			expected: market(MarketRendaFixa), actual: sumOf(s.Issuers, value)},
		{rule: "H9", desc: "Σ(classes onshore) = Σ(instituições onshore) − CC onshore − valores em trânsito",
			expected: inst(false).Sub(cash(MarketContaCorrente)).Sub(market(SummaryMarketTransito)),
			actual:   sumOf(s.Classes, value)},
		{rule: "H10", desc: "Σ(fundos de investimento) = mercado Fundos",
			expected: market(SummaryMarketFundos),
			actual:   sumOf(r.Funds, func(f Fund) (decimal.Decimal, bool) { return f.GrossValue, true })},
	}
	for i := range cs {
		cs[i].tol = tol // R$ 0,05 por soma, para todas (specs/000)
	}
	return cs
}

func softChecks(r *Report, tol decimal.Decimal) []check {
	s := r.Summary
	offshore := offshoreInstitutions(r)
	cs := []check{{rule: "S1", desc: "Liquidez Onshore total = Σ(instituições onshore)", tol: tol,
		expected: sumOf(s.Institutions, func(a Allocation) (decimal.Decimal, bool) { return a.Value, !offshore[a.Name] }),
		actual:   sumOf(s.Liquidity, func(a Allocation) (decimal.Decimal, bool) { return a.Value, true })}}
	for _, t := range []struct {
		name string
		as   []Allocation
	}{
		{"Instituições", s.Institutions}, {"Distribuição por mercado", s.Markets}, {"Liquidez Onshore", s.Liquidity},
		{"Classes de ativos Onshore", s.Classes}, {"Renda Fixa Onshore por emissor", s.Issuers},
	} {
		if len(t.as) == 0 {
			continue // página ausente: não há percentuais a somar
		}
		cs = append(cs, check{rule: "S2", desc: fmt.Sprintf("Σ(percentuais) de %s = 100%%", t.name),
			expected: decimal.NewFromInt(100),
			actual:   sumOf(t.as, func(a Allocation) (decimal.Decimal, bool) { return a.Percent, true }),
			tol:      percentRounding.Mul(decimal.NewFromInt(int64(len(t.as))))})
	}
	return cs
}

// offshoreInstitutions são as instituições com posição na seção Internacional
// da carteira (ETF ou conta corrente internacional). As demais do resumo são
// onshore (H6, H9, S1).
func offshoreInstitutions(r *Report) map[string]bool {
	off := map[string]bool{}
	for _, e := range r.ETFs {
		off[e.Institution] = true
	}
	for _, c := range r.Cash {
		if c.Market == MarketInternacional {
			off[c.Institution] = true
		}
	}
	return off
}

func grossEquity(e Equity) (decimal.Decimal, bool) { return e.GrossValue, true }

// sumOf soma f(x) dos x para os quais f diz que entram.
func sumOf[T any](xs []T, f func(T) (decimal.Decimal, bool)) decimal.Decimal {
	sum := decimal.Zero
	for _, x := range xs {
		if v, ok := f(x); ok {
			sum = sum.Add(v)
		}
	}
	return sum
}

// brl formata em pt-BR com 2 casas: 120981.11 -> "120.981,11".
func brl(d decimal.Decimal) string {
	s := d.StringFixed(2)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, ch := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	return sign + b.String() + "," + frac
}
