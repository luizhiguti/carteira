package auvp360

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// resumoDados é o lado "resumo" de dados.json: mapas nome -> valor, na ordem
// em que o PDF sintético os imprime (a ordem do JSON).
type resumoDados struct {
	Total        string
	Instituicoes orderedMap
	Mercados     orderedMap
	Classes      orderedMap
	Liquidez     orderedMap
	Emissores    []struct {
		Name   string
		Assets int
		Value  string
	}
}

type orderedMap []struct{ Name, Value string }

func (m *orderedMap) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(strings.NewReader(string(b)))
	if _, err := dec.Token(); err != nil { // {
		return err
	}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return err
		}
		var v string
		if err := dec.Decode(&v); err != nil {
			return err
		}
		*m = append(*m, struct{ Name, Value string }{k.(string), v})
	}
	return nil
}

func loadResumo(t *testing.T) resumoDados {
	t.Helper()
	b, err := os.ReadFile("../../../tools/gen-fixture/dados.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Total        string                        `json:"total"`
		Instituicoes orderedMap                    `json:"instituicoes"`
		Mercados     orderedMap                    `json:"mercados"`
		Classes      orderedMap                    `json:"classes"`
		Liquidez     orderedMap                    `json:"liquidez"`
		Emissores    map[string][2]json.RawMessage `json:"emissores"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	r := resumoDados{Total: raw.Total, Instituicoes: raw.Instituicoes, Mercados: raw.Mercados, Liquidez: raw.Liquidez}
	for _, c := range raw.Classes {
		if c.Name != "total" {
			r.Classes = append(r.Classes, c)
		}
	}
	// Emissores: a ordem vem do PDF; aqui basta o conteúdo, conferido por nome.
	for name, v := range raw.Emissores {
		var n int
		var val string
		if err := json.Unmarshal(v[0], &n); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(v[1], &val); err != nil {
			t.Fatal(err)
		}
		r.Emissores = append(r.Emissores, struct {
			Name   string
			Assets int
			Value  string
		}{name, n, val})
	}
	return r
}

func eqAllocations(t *testing.T, what string, got []Allocation, want orderedMap) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d linhas, quer %d (%+v)", what, len(got), len(want), got)
	}
	for i, w := range want {
		eqStr(t, what+" nome", got[i].Name, w.Name)
		eqDec(t, what+" "+w.Name, got[i].Value, w.Value)
	}
}

// Percentuais arredondados a 2 casas: a soma fica perto de 100, não exata
// (é a invariante soft S2).
func percentsNear100(t *testing.T, what string, as []Allocation) {
	t.Helper()
	sum := decimal.Zero
	for _, a := range as {
		sum = sum.Add(a.Percent)
	}
	if sum.Sub(decimal.NewFromInt(100)).Abs().GreaterThan(decimal.RequireFromString("0.1")) {
		t.Errorf("%s: Σ percentuais = %s, quer perto de 100", what, sum)
	}
}

func TestParseFixtureSummary(t *testing.T) {
	r := parseFixture(t)
	d := loadResumo(t)
	s := r.Summary
	eqDec(t, "total do patrimônio", s.Total, d.Total)
	eqAllocations(t, "instituições", s.Institutions, d.Instituicoes)
	eqAllocations(t, "mercados", s.Markets, d.Mercados)
	eqAllocations(t, "classes", s.Classes, d.Classes)
	eqAllocations(t, "liquidez", s.Liquidity, d.Liquidez)
	if len(s.Issuers) != len(d.Emissores) {
		t.Fatalf("%d emissores, quer %d", len(s.Issuers), len(d.Emissores))
	}
	for _, w := range d.Emissores {
		found := false
		for _, g := range s.Issuers {
			if g.Name == w.Name { // nome longo: duas linhas unidas
				found = true
				eqDec(t, w.Name, g.Value, w.Value)
				if g.Assets != w.Assets {
					t.Errorf("%s: %d ativos, quer %d", w.Name, g.Assets, w.Assets)
				}
			}
		}
		if !found {
			t.Errorf("emissor %q ausente", w.Name)
		}
	}
	for what, as := range map[string][]Allocation{"instituições": s.Institutions, "mercados": s.Markets,
		"liquidez": s.Liquidity, "classes": s.Classes, "emissores": s.Issuers} {
		percentsNear100(t, what, as)
	}
}

func TestParseSummaryValueWithCurrencyPrefix(t *testing.T) {
	for in, want := range map[string]string{"R$ 1.234,56": "1234.56", "1.234,56": "1234.56", "R$ 9,99": "9.99"} {
		got, err := parseSummaryValue(in)
		if err != nil || got.String() != want {
			t.Errorf("parseSummaryValue(%q) = %s, %v; quer %s", in, got, err, want)
		}
	}
	if _, err := parseSummaryValue("US$ 1,00"); err == nil {
		t.Error("moeda desconhecida aceita")
	}
}

// Sem as páginas de resumo obrigatórias não há o que reconciliar: o parse
// falha em vez de devolver um resumo vazio que passaria por zero = zero.
func TestParseSummaryRequiresInstitutionsAndMarkets(t *testing.T) {
	err := parseSummary(&Report{}, nil)
	if err == nil || !strings.Contains(err.Error(), "Visão do patrimônio") {
		t.Errorf("erro = %v, quer página ausente", err)
	}
}

// Instituição que só tem saldo em conta não ganha tabela na carteira: aparece
// só nos resumos. Vira conta corrente inferida; quem tem tabela não ganha.
func TestInferCashOnlyInstitutions(t *testing.T) {
	ref := ymd(t, "2026-03-12")
	r := &Report{ReferenceDate: ref,
		Stocks: []Equity{{Institution: "Corretora"}},
		Summary: Summary{Institutions: []Allocation{
			{Name: "Corretora", Value: decimal.RequireFromString("100")},
			{Name: "Banco", Value: decimal.RequireFromString("8.5")},
		}}}
	inferCash(r)
	if len(r.Cash) != 1 {
		t.Fatalf("Cash = %+v, quer só a do Banco", r.Cash)
	}
	c := r.Cash[0]
	if c.Institution != "Banco" || !c.Inferred || c.Market != MarketContaCorrente ||
		!c.Date.Equal(ref) || c.Balance.String() != "8.5" {
		t.Errorf("Cash = %+v", c)
	}
}

func TestParseSummaryReal(t *testing.T) {
	forEachRealPDF(t, func(t *testing.T, pdf []byte) {
		r, err := Parse(pdf)
		if err != nil {
			t.Fatal(err)
		}
		s := r.Summary
		if !s.Total.IsPositive() || len(s.Institutions) == 0 || len(s.Markets) == 0 {
			t.Fatal("resumo sem total, instituições ou mercados")
		}
		for what, as := range map[string][]Allocation{"instituições": s.Institutions, "mercados": s.Markets,
			"liquidez": s.Liquidity, "classes": s.Classes, "emissores": s.Issuers} {
			for _, a := range as {
				if a.Name == "" || a.Value.IsNegative() {
					t.Errorf("%s: linha sem nome ou com valor negativo", what)
				}
			}
			if len(as) > 0 {
				percentsNear100(t, what, as)
			}
		}
	})
}
