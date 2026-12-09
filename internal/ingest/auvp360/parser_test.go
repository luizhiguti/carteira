package auvp360

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// dados é a verdade da fixture: tools/gen-fixture/dados.json, de onde o PDF
// sintético é gerado. Todos os valores são fictícios (ADR 0004).
type dados struct {
	FX      string            `json:"fx"`
	FXDate  string            `json:"fx_date"`
	Ref     string            `json:"ref"`
	Acoes   [][]string        `json:"acoes"`
	Fiis    [][]string        `json:"fiis"`
	Aluguel [][]string        `json:"aluguel"`
	CDB     [][]string        `json:"cdb"`
	TD      [][]string        `json:"td"`
	RFNu    [][]string        `json:"rf_nubank"` // título da tabela + colunas do CDB
	Fundos  [][]string        `json:"fundos"`
	ETF     [][]string        `json:"etf"`
	Cripto  [][]string        `json:"cripto"`
	CC      map[string]string `json:"cc"`
	CCInf   []string          `json:"cc_inferida"` // instituições só com saldo, sem tabela na carteira
}

func loadDados(t *testing.T) dados {
	t.Helper()
	b, err := os.ReadFile("../../../tools/gen-fixture/dados.json")
	if err != nil {
		t.Fatal(err)
	}
	var d dados
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func parseFixture(t *testing.T) *Report {
	t.Helper()
	r, err := Parse(readPDF(t, fixturePath))
	if err != nil {
		t.Fatalf("Parse(fixture): %v", err)
	}
	return r
}

// dec aceita o formato de dados.json ("11442.00") ou pt-BR ("0,0318…").
func dec(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	if strings.Contains(s, ",") {
		d, err := ParseDecimal(s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	return decimal.RequireFromString(s)
}

func ymd(t *testing.T, s string) time.Time {
	t.Helper()
	if strings.Contains(s, "/") {
		d, err := ParseDate(s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func eqDec(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(dec(t, want)) {
		t.Errorf("%s = %s, quer %s", what, got, want)
	}
}

func eqStr(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, quer %q", what, got, want)
	}
}

func eqDate(t *testing.T, what string, got time.Time, want string) {
	t.Helper()
	if !got.Equal(ymd(t, want)) {
		t.Errorf("%s = %s, quer %s", what, got.Format("2006-01-02"), want)
	}
}

// Critério de aceite 3 do spec 001.
func TestParseFixtureCounts(t *testing.T) {
	r := parseFixture(t)
	got := map[string]int{
		"renda fixa": len(r.FixedIncome), "ações": len(r.Stocks), "FIIs": len(r.REITs), "ETFs": len(r.ETFs),
		"criptos": len(r.Crypto), "contas correntes": len(r.Cash), "aluguéis": len(r.StockLending),
		"fundos": len(r.Funds),
	}
	want := map[string]int{"renda fixa": 8, "ações": 12, "FIIs": 6, "ETFs": 5, "criptos": 2, "contas correntes": 3,
		"aluguéis": 2, "fundos": 2}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %d, quer %d", k, got[k], w)
		}
	}
}

func TestParseFixtureMetadata(t *testing.T) {
	r := parseFixture(t)
	d := loadDados(t)
	eqDate(t, "ReferenceDate", r.ReferenceDate, d.Ref)
	eqDate(t, "PeriodStart", r.PeriodStart, "2026-03-12")
	eqDate(t, "PeriodEnd", r.PeriodEnd, "2026-03-12")
	brt := time.FixedZone("BRT", -3*60*60)
	if want := time.Date(2026, 3, 12, 4, 15, 0, 0, brt); !r.GeneratedAt.Equal(want) {
		t.Errorf("GeneratedAt = %s, quer %s", r.GeneratedAt, want)
	}
	eqStr(t, "AccountMasked", r.AccountMasked, strings.Repeat("*", 6)+"000")
	eqStr(t, "RiskProfile", r.RiskProfile, "Moderado")
	// Critério de aceite 7: na fixture, 5,42 e 2026-03-10.
	eqDec(t, "FXRate", r.FXRate, d.FX)
	eqDate(t, "FXRateDate", r.FXRateDate, d.FXDate)
}

func TestParseFixtureEquities(t *testing.T) {
	r := parseFixture(t)
	d := loadDados(t)
	for name, c := range map[string]struct {
		got  []Equity
		want [][]string
	}{"ações": {r.Stocks, d.Acoes}, "FIIs": {r.REITs, d.Fiis}} {
		if len(c.got) != len(c.want) {
			t.Fatalf("%s: %d, quer %d", name, len(c.got), len(c.want))
		}
		for i, w := range c.want {
			g := c.got[i]
			eqStr(t, name+" ticker", g.Ticker, w[0])
			eqDec(t, w[0]+" quantidade", g.Quantity, w[1])
			eqDec(t, w[0]+" preço", g.Price, w[2])
			eqDec(t, w[0]+" saldo bruto", g.GrossValue, w[3])
			eqDate(t, w[0]+" priced_at", g.PricedAt, "11/03/26")
			eqStr(t, w[0]+" instituição", g.Institution, "BTG Investimentos")
		}
	}
}

func TestParseFixtureETF(t *testing.T) {
	r := parseFixture(t)
	for i, w := range loadDados(t).ETF {
		g := r.ETFs[i]
		eqStr(t, "nome", g.Name, w[0])
		eqStr(t, "ticker", g.Ticker, w[1])
		eqStr(t, "exchange", g.Exchange, w[2])
		eqDec(t, w[1]+" quantidade", g.Quantity, w[3])
		eqDec(t, w[1]+" preço", g.Price, w[4])
		eqDec(t, w[1]+" preço médio", g.AvgPrice, w[5])
		eqDec(t, w[1]+" custo base", g.CostBasis, w[6])
		eqDec(t, w[1]+" saldo", g.GrossValue, w[7])
		eqDate(t, w[1]+" priced_at", g.PricedAt, "12/03/26")
		eqStr(t, w[1]+" instituição", g.Institution, "BTG Internacional Investimentos")
	}
}

func TestParseFixtureFixedIncome(t *testing.T) {
	r := parseFixture(t)
	d := loadDados(t)
	if n := len(d.CDB) + len(d.TD) + len(d.RFNu); len(r.FixedIncome) != n {
		t.Fatalf("%d títulos, quer %d", len(r.FixedIncome), n)
	}
	for i, w := range d.CDB {
		g := r.FixedIncome[i]
		eqStr(t, "tipo", g.Kind, KindCDB)
		eqStr(t, "produto", g.Product, w[0])
		eqStr(t, "emissor", g.Issuer, w[1])
		eqDate(t, "vencimento", g.Maturity, w[2])
		eqStr(t, "taxa", g.RateText, w[3])
		eqDec(t, "quantidade", g.Quantity, w[4])
		eqDec(t, "preço", g.Price, w[5])
		eqDec(t, "saldo líquido", g.NetValue, w[6])
		eqDec(t, "saldo bruto", g.GrossValue, w[7])
		eqDate(t, "priced_at", g.PricedAt, "12/03/26")
	}
	for i, w := range d.TD {
		g := r.FixedIncome[len(d.CDB)+i]
		eqStr(t, "tipo", g.Kind, KindTesouroDireto)
		eqStr(t, "série", g.Series, strings.TrimPrefix(w[0], "TESOURO DIRETO - "))
		eqStr(t, "produto", g.Product, w[0])
		eqStr(t, "emissor", g.Issuer, w[1])
		eqDate(t, "vencimento", g.Maturity, w[2])
		eqStr(t, "taxa", g.RateText, w[3]) // impressa em duas linhas: "IPCA +" / "6,21%"
		eqDec(t, "quantidade", g.Quantity, w[4])
		eqDec(t, "preço", g.Price, w[5])
		eqDec(t, "saldo líquido", g.NetValue, w[6])
		eqDec(t, "saldo bruto", g.GrossValue, w[6])
	}
	// Nubank: LCA e RDB com o layout do CDB; LTN sem o prefixo do Tesouro.
	kinds := map[string][2]string{"LCA": {KindLCA, ""}, "RDB": {KindRDB, ""}, "LTN": {KindTesouroDireto, "LTN"}}
	for i, w := range d.RFNu {
		g := r.FixedIncome[len(d.CDB)+len(d.TD)+i]
		k, ok := kinds[w[0]]
		if !ok {
			t.Fatalf("título %q sem tipo esperado no teste", w[0])
		}
		eqStr(t, w[0]+" tipo", g.Kind, k[0])
		eqStr(t, w[0]+" série", g.Series, k[1])
		eqStr(t, w[0]+" instituição", g.Institution, "Nubank")
		eqStr(t, w[0]+" produto", g.Product, w[1])
		eqStr(t, w[0]+" emissor", g.Issuer, w[2])
		eqDate(t, w[0]+" vencimento", g.Maturity, w[3])
		eqStr(t, w[0]+" taxa", g.RateText, w[4]) // "92,00% do" / "CDI" em duas linhas
		eqDec(t, w[0]+" quantidade", g.Quantity, w[5])
		eqDec(t, w[0]+" preço", g.Price, w[6])
		eqDec(t, w[0]+" saldo líquido", g.NetValue, w[7])
		eqDec(t, w[0]+" saldo bruto", g.GrossValue, w[8])
	}
}

func TestParseFixtureFunds(t *testing.T) {
	r := parseFixture(t)
	d := loadDados(t)
	if len(r.Funds) != len(d.Fundos) {
		t.Fatalf("%d fundos, quer %d", len(r.Funds), len(d.Fundos))
	}
	for i, w := range d.Fundos {
		g := r.Funds[i]
		eqStr(t, "nome", g.Name, w[0]) // quebra em várias linhas na mesma fonte
		eqStr(t, "liquidez", g.Liquidity, w[1])
		eqDec(t, "preço", g.Price, w[2])
		eqDec(t, "quantidade de cotas", g.Quantity, w[3])
		eqDec(t, "saldo bruto", g.GrossValue, w[4])
		eqDate(t, "priced_at", g.PricedAt, "12/03/26")
		eqStr(t, "instituição", g.Institution, "Nubank")
	}
}

func TestParseFixtureCrypto(t *testing.T) {
	r := parseFixture(t)
	d := loadDados(t)
	for i, w := range d.Cripto {
		g := r.Crypto[i]
		eqStr(t, "produto", g.Product, w[0])
		eqDec(t, "quantidade", g.Quantity, w[1])
		eqDec(t, "valor investido", g.Invested, w[2])
		eqDec(t, "saldo bruto", g.GrossValue, w[3])
		eqDate(t, "priced_at = data de referência (cripto vem D0)", g.PricedAt, d.Ref)
	}
	eqStr(t, "código", r.Crypto[0].Code, "XBT")
	eqStr(t, "código", r.Crypto[1].Code, "XET")
	// Critério de aceite 6: todas as casas da quantidade preservadas.
	if r.Crypto[0].Quantity.Exponent() != -14 {
		t.Errorf("quantidade de cripto com expoente %d, quer -14", r.Crypto[0].Quantity.Exponent())
	}
}

func TestParseFixtureCash(t *testing.T) {
	r := parseFixture(t)
	d := loadDados(t)
	seen := map[string]bool{}
	for _, c := range r.Cash {
		want, ok := d.CC[c.Institution]
		if !ok {
			t.Errorf("conta corrente de instituição inesperada %q", c.Institution)
			continue
		}
		seen[c.Institution] = true
		eqDec(t, c.Institution+" saldo", c.Balance, want)
		eqDate(t, c.Institution+" data", c.Date, "2026-03-12") // inferida: a data de referência
		if inf := slices.Contains(d.CCInf, c.Institution); c.Inferred != inf {
			t.Errorf("%s: Inferred = %v, quer %v", c.Institution, c.Inferred, inf)
		}
		wantMarket := MarketContaCorrente
		if c.Institution == "BTG Internacional Investimentos" {
			wantMarket = MarketInternacional
		}
		eqStr(t, c.Institution+" mercado", c.Market, wantMarket)
	}
	if len(seen) != len(d.CC) {
		t.Errorf("contas correntes de %d instituições, quer %d", len(seen), len(d.CC))
	}
}

func TestParseFixtureStockLending(t *testing.T) {
	r := parseFixture(t)
	for i, w := range loadDados(t).Aluguel {
		g := r.StockLending[i]
		eqStr(t, "ticker", g.Ticker, w[0])
		eqDec(t, "quantidade", g.Quantity, w[1])
		eqStr(t, "posição", g.Side, strings.ToUpper(w[2]))
		eqDate(t, "data da operação", g.OperationDate, w[3])
		eqDate(t, "vencimento", g.MaturityDate, w[4])
		eqDec(t, "taxa ano %", g.AnnualRate, w[5])
		eqDec(t, "valor de referência", g.ReferenceValue, w[6])
		eqDec(t, "valor de repasse", g.TransferValue, w[7])
		eqDec(t, "valor contratado", g.ContractedValue, w[8])
		eqDec(t, "resultado líquido", g.NetResult, w[9])
	}
}

// Relatório real: só propriedades, nenhum valor literal (ADR 0004).
func TestParseReal(t *testing.T) { forEachRealPDF(t, testParseReal) }

func testParseReal(t *testing.T, pdf []byte) {
	r, err := Parse(pdf)
	if err != nil {
		t.Fatalf("Parse(real): %v", err)
	}
	if r.ReferenceDate.IsZero() || r.GeneratedAt.IsZero() || r.FXRateDate.IsZero() || !r.FXRate.IsPositive() {
		t.Error("metadados incompletos: data de referência, geração ou câmbio")
	}
	if r.FXRateDate.After(r.ReferenceDate) {
		t.Error("câmbio com data posterior à de referência")
	}
	if r.AccountMasked == "" || r.RiskProfile == "" {
		t.Error("conta mascarada ou perfil ausente")
	}
	if len(r.Stocks) == 0 || len(r.ETFs) == 0 || len(r.FixedIncome) == 0 || len(r.Cash) == 0 {
		t.Error("tabelas de posição vazias")
	}
	b3 := regexp.MustCompile(`^[A-Z]{4}[0-9]{1,2}$`)
	for _, e := range append(append([]Equity{}, r.Stocks...), r.REITs...) {
		if !b3.MatchString(e.Ticker) || !e.GrossValue.IsPositive() || e.PricedAt.After(r.ReferenceDate) {
			t.Errorf("ação/FII com ticker, saldo ou data fora do esperado (ticker válido: %v)", b3.MatchString(e.Ticker))
		}
	}
	for _, e := range r.ETFs {
		if e.Ticker == "" || e.Exchange == "" || e.Name == "" {
			t.Error("ETF sem nome, ticker ou exchange")
		}
	}
	for _, c := range r.Crypto {
		if c.Code == "" {
			t.Error("cripto sem código")
		}
	}
	for _, f := range r.FixedIncome {
		if f.Issuer == "" || f.Maturity.IsZero() || !f.GrossValue.IsPositive() ||
			(f.Kind == KindTesouroDireto) != (f.Series != "") {
			t.Errorf("título %s sem emissor, vencimento ou saldo, ou série incoerente com o tipo", f.Kind)
		}
	}
	for _, f := range r.Funds {
		if f.Name == "" || f.Liquidity == "" || !f.GrossValue.IsPositive() {
			t.Error("fundo sem nome, liquidez ou saldo")
		}
	}
}
