package auvp360

import (
	"bytes"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

var one = decimal.NewFromInt(1)

func rules(vs []Violation) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Rule)
	}
	return out
}

func hardRules(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var re *ReconcileError
	if !errors.As(err, &re) {
		t.Fatalf("erro %v não é *ReconcileError", err)
	}
	return rules(re.Violations)
}

func allocNamed(t *testing.T, as []Allocation, name string) *Allocation {
	t.Helper()
	for i := range as {
		if as[i].Name == name {
			return &as[i]
		}
	}
	t.Fatalf("linha %q ausente do resumo", name)
	return nil
}

func cashOf(t *testing.T, r *Report, market string) *Cash {
	t.Helper()
	for i := range r.Cash {
		if r.Cash[i].Market == market {
			return &r.Cash[i]
		}
	}
	t.Fatalf("conta corrente de %q ausente", market)
	return nil
}

// A fixture é internamente consistente, como um relatório real: nenhuma
// invariante, hard ou soft, acusa.
func TestReconcileFixturePasses(t *testing.T) {
	warns, err := Reconcile(parseFixture(t), ReconcileOptions{})
	if err != nil {
		t.Fatalf("Reconcile(fixture): %v", err)
	}
	if len(warns) > 0 {
		t.Errorf("warnings na fixture: %v", warns)
	}
}

// Fixtures sintéticas violando cada invariante: um valor da fixture é
// quebrado em R$ 1,00 e o import tem que falhar nomeando exatamente as
// invariantes que dependem dele.
func TestReconcileEachHardInvariant(t *testing.T) {
	cases := []struct {
		name   string
		break_ func(t *testing.T, r *Report)
		want   []string
	}{
		{"total do patrimônio", func(t *testing.T, r *Report) { r.Summary.Total = r.Summary.Total.Add(one) },
			[]string{"H1", "H2"}},
		{"mercado Valores em Trânsito", func(t *testing.T, r *Report) {
			a := allocNamed(t, r.Summary.Markets, SummaryMarketTransito)
			a.Value = a.Value.Add(one)
		}, []string{"H1", "H9"}},
		{"instituição onshore", func(t *testing.T, r *Report) {
			a := allocNamed(t, r.Summary.Institutions, "BTG Banking")
			a.Value = a.Value.Add(one)
		}, []string{"H2", "H9"}},
		{"título de renda fixa", func(t *testing.T, r *Report) {
			r.FixedIncome[0].GrossValue = r.FixedIncome[0].GrossValue.Add(one)
		}, []string{"H3"}},
		{"LTN sem prefixo", func(t *testing.T, r *Report) {
			last := &r.FixedIncome[len(r.FixedIncome)-1]
			last.GrossValue = last.GrossValue.Add(one)
		}, []string{"H3"}},
		{"ação", func(t *testing.T, r *Report) { r.Stocks[0].GrossValue = r.Stocks[0].GrossValue.Add(one) },
			[]string{"H4"}},
		{"FII", func(t *testing.T, r *Report) { r.REITs[0].GrossValue = r.REITs[0].GrossValue.Add(one) },
			[]string{"H4"}},
		{"resultado do aluguel", func(t *testing.T, r *Report) {
			r.StockLending[0].NetResult = r.StockLending[0].NetResult.Add(one)
		}, []string{"H4"}},
		{"cripto", func(t *testing.T, r *Report) { r.Crypto[0].GrossValue = r.Crypto[0].GrossValue.Add(one) },
			[]string{"H5"}},
		{"ETF", func(t *testing.T, r *Report) { r.ETFs[0].GrossValue = r.ETFs[0].GrossValue.Add(one) },
			[]string{"H6"}},
		{"conta corrente internacional", func(t *testing.T, r *Report) {
			c := cashOf(t, r, MarketInternacional)
			c.Balance = c.Balance.Add(one)
		}, []string{"H6", "H7"}},
		{"conta corrente onshore", func(t *testing.T, r *Report) {
			c := cashOf(t, r, MarketContaCorrente)
			c.Balance = c.Balance.Add(one)
		}, []string{"H7", "H9"}},
		{"emissor", func(t *testing.T, r *Report) { r.Summary.Issuers[0].Value = r.Summary.Issuers[0].Value.Add(one) },
			[]string{"H8"}},
		{"classe onshore", func(t *testing.T, r *Report) { r.Summary.Classes[0].Value = r.Summary.Classes[0].Value.Add(one) },
			[]string{"H9"}},
		{"fundo", func(t *testing.T, r *Report) { r.Funds[0].GrossValue = r.Funds[0].GrossValue.Add(one) },
			[]string{"H10"}},
		{"posição sumida", func(t *testing.T, r *Report) { r.Funds = r.Funds[1:] }, []string{"H10"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := parseFixture(t)
			c.break_(t, r)
			_, err := Reconcile(r, ReconcileOptions{})
			if got := hardRules(t, err); !slices.Equal(got, c.want) {
				t.Errorf("invariantes violadas = %q, quer %q (erro: %v)", got, c.want, err)
			}
		})
	}
}

// O erro diz invariante, esperado, obtido e diferença (spec 003: diferença =
// esperado − obtido), em pt-BR, e lista todas as violações, não só a primeira.
func TestReconcileErrorIsDescriptive(t *testing.T) {
	r := parseFixture(t)
	r.Stocks[0].GrossValue = r.Stocks[0].GrossValue.Add(one)
	r.Crypto[0].GrossValue = r.Crypto[0].GrossValue.Sub(decimal.RequireFromString("0.26"))
	_, err := Reconcile(r, ReconcileOptions{})
	if err == nil {
		t.Fatal("quer erro")
	}
	for _, want := range []string{
		"H4", "mercado Renda Variável", "esperado 120.981,11", "obtido 120.982,11", "diferença -1,00",
		"H5", "mercado CriptoAtivos", "diferença 0,26",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro %q não contém %q", err, want)
		}
	}
	var re *ReconcileError
	errors.As(err, &re)
	v := re.Violations[0]
	if v.Rule != "H4" || !v.Difference.Equal(v.Expected.Sub(v.Actual)) {
		t.Errorf("violação = %+v", v)
	}
}

func TestReconcileTolerance(t *testing.T) {
	for _, c := range []struct {
		delta, tol string
		fails      bool
	}{
		{"0.05", "", false}, // default R$ 0,05, inclusive
		{"-0.05", "", false},
		{"0.06", "", true},
		{"0.50", "1.00", false}, // configurável
		{"0.02", "0.01", true},
	} {
		r := parseFixture(t)
		r.Funds[0].GrossValue = r.Funds[0].GrossValue.Add(decimal.RequireFromString(c.delta))
		opt := ReconcileOptions{}
		if c.tol != "" {
			opt.Tolerance = decimal.RequireFromString(c.tol)
		}
		_, err := Reconcile(r, opt)
		if (err != nil) != c.fails {
			t.Errorf("delta %s, tolerância %q: erro = %v, quer falha %v", c.delta, c.tol, err, c.fails)
		}
	}
	if _, err := Reconcile(parseFixture(t), ReconcileOptions{Tolerance: decimal.RequireFromString("-1")}); err == nil {
		t.Error("tolerância negativa aceita")
	}
}

// Soft: não bloqueiam, voltam como warning e vão para o log, se houver.
func TestReconcileSoftInvariantsWarn(t *testing.T) {
	r := parseFixture(t)
	r.Summary.Liquidity[0].Value = r.Summary.Liquidity[0].Value.Add(one) // S1 (e o percentual segue igual)
	r.Summary.Markets[0].Percent = r.Summary.Markets[0].Percent.Add(one) // S2
	var buf bytes.Buffer
	warns, err := Reconcile(r, ReconcileOptions{Logger: slog.New(slog.NewTextHandler(&buf, nil))})
	if err != nil {
		t.Fatalf("soft virou erro: %v", err)
	}
	if got, want := rules(warns), []string{"S1", "S2"}; !slices.Equal(got, want) {
		t.Fatalf("warnings = %q, quer %q", got, want)
	}
	if !strings.Contains(warns[1].Description, "Distribuição por mercado") {
		t.Errorf("S2 não nomeia a tabela: %q", warns[1].Description)
	}
	for _, want := range []string{"level=WARN", "rule=S1", "rule=S2"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log %q não contém %q", buf.String(), want)
		}
	}
}

// S2 tolera o que o arredondamento a 2 casas explica: até 0,005 por linha.
func TestReconcileS2RoundingBound(t *testing.T) {
	for _, c := range []struct {
		over  string // além do limite
		warns bool
	}{{"0", false}, {"0.01", true}} {
		r := parseFixture(t)
		ms := r.Summary.Markets
		sum := decimal.Zero
		for _, m := range ms {
			sum = sum.Add(m.Percent)
		}
		bound := decimal.NewFromInt(int64(len(ms))).Mul(decimal.RequireFromString("0.005"))
		target := decimal.NewFromInt(100).Add(bound).Add(decimal.RequireFromString(c.over))
		ms[0].Percent = ms[0].Percent.Add(target.Sub(sum))
		warns, _ := Reconcile(r, ReconcileOptions{})
		if (len(warns) > 0) != c.warns {
			t.Errorf("Σ = %s (limite 100 ± %s): warnings = %v", target, bound, warns)
		}
	}
}

// Relatórios reais: as dez hard fecham. Só as regras aparecem no output,
// nunca os valores (ADR 0004).
func TestReconcileReal(t *testing.T) {
	forEachRealPDF(t, func(t *testing.T, pdf []byte) {
		r, err := Parse(pdf)
		if err != nil {
			t.Fatal(err)
		}
		warns, err := Reconcile(r, ReconcileOptions{})
		if err != nil {
			t.Errorf("invariantes hard violadas: %q", hardRules(t, err))
		}
		t.Logf("soft violadas: %q", rules(warns))
	})
}
