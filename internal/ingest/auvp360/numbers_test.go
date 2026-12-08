package auvp360

import (
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// Valores fictícios, no formato do relatório (ver ADR 0004).

func TestParseDecimal(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"0,00", "0"},
		{"7", "7"},
		{"300,00", "300"},
		{"38,14", "38.14"},
		{"11.442,00", "11442"},
		{"1.100,5919", "1100.5919"},
		{"2.418,7715", "2418.7715"},
		{"0,0111", "0.0111"},
		{"1.234.567,89", "1234567.89"},
		{"1.234", "1234"},
		{"-12,34", "-12.34"},
		{"-1.234,56", "-1234.56"},
		// Cripto: 12 a 14 casas, nenhuma pode se perder.
		{"0,03185400000000", "0.031854"},
		{"0,00000000000001", "0.00000000000001"},
	}
	for _, c := range cases {
		got, err := ParseDecimal(c.in)
		if err != nil {
			t.Errorf("ParseDecimal(%q): erro inesperado: %v", c.in, err)
			continue
		}
		if !got.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("ParseDecimal(%q) = %s, quer %s", c.in, got, c.want)
		}
	}
}

func TestParseDecimalPreservesScale(t *testing.T) {
	got, err := ParseDecimal("0,03185400000000")
	if err != nil {
		t.Fatal(err)
	}
	if got.Exponent() != -14 {
		t.Errorf("expoente = %d, quer -14: casas decimais de cripto não podem ser truncadas", got.Exponent())
	}
}

func TestParseDecimalRejects(t *testing.T) {
	for _, in := range []string{
		"",
		"18.40",     // formato americano: lido como 1840 seria erro silencioso de 100x
		"2418.7715", // idem, 10.000x
		"1.23,4",    // agrupamento de milhar inválido
		"1.2345,00",
		"12.34.567,00",
		"1,2,3",
		"1,",
		",5",
		"1.000.",
		".100",
		"12a",
		"--1",
		"+1",
		"-",
		" 1,00",
		"1,00 ",
		"R$ 1,00",
		"1 000,00",
		"1e3",
		"NaN",
		"١٢٣", // dígitos não-ASCII
	} {
		if d, err := ParseDecimal(in); err == nil {
			t.Errorf("ParseDecimal(%q) = %s, quer erro", in, d)
		}
	}
}

func TestParseDecimalErrorNamesInput(t *testing.T) {
	_, err := ParseDecimal("18.40")
	if err == nil || !strings.Contains(err.Error(), `"18.40"`) {
		t.Errorf("erro deve citar a entrada, veio %v", err)
	}
}

func FuzzParseDecimal(f *testing.F) {
	for _, s := range []string{"0,00", "11.442,00", "-1.234,56", "0,03185400000000", "18.40", "1.23,4", "", "1,", "١"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := ParseDecimal(s)
		if err != nil {
			return
		}
		// Aceito => só dígitos ASCII, '.', ',' e '-' inicial, e o valor é o
		// da conversão literal pt-BR (sem passar por float).
		for i, r := range s {
			ok := (r >= '0' && r <= '9') || r == '.' || r == ',' || (r == '-' && i == 0)
			if !ok {
				t.Fatalf("aceitou caractere %q em %q", r, s)
			}
		}
		want := decimal.RequireFromString(strings.Replace(strings.ReplaceAll(s, ".", ""), ",", ".", 1))
		if !d.Equal(want) {
			t.Fatalf("ParseDecimal(%q) = %s, quer %s", s, d, want)
		}
	})
}

func TestParseDate(t *testing.T) {
	cases := []struct {
		in   string
		want time.Time
	}{
		{"11/03/26", date(2026, 3, 11)},
		{"12/03/2026", date(2026, 3, 12)},
		{"15/05/55", date(2055, 5, 15)}, // formato curto: século 2000, sempre
		{"01/01/00", date(2000, 1, 1)},
		{"31/12/99", date(2099, 12, 31)},
		{"29/02/28", date(2028, 2, 29)},
		{"15/08/2045", date(2045, 8, 15)},
		{"09/09/09", date(2009, 9, 9)}, // "08" e "09" com zero à esquerda: armadilha de octal
		{"08/08/2008", date(2008, 8, 8)},
	}
	for _, c := range cases {
		got, err := ParseDate(c.in)
		if err != nil {
			t.Errorf("ParseDate(%q): erro inesperado: %v", c.in, err)
			continue
		}
		if !got.Equal(c.want) || got.Location() != time.UTC {
			t.Errorf("ParseDate(%q) = %v, quer %v (UTC, sem hora)", c.in, got, c.want)
		}
	}
}

func TestParseDateRejects(t *testing.T) {
	for _, in := range []string{
		"", "31/02/26", "29/02/27", "00/01/26", "32/01/26", "11/13/26", "11/00/26",
		"1/3/26", "11/3/26", "11/03/026", "11/03/20266", "11-03-26", "2026-03-11",
		" 11/03/26", "11/03/26 ", "aa/bb/cc",
	} {
		if d, err := ParseDate(in); err == nil {
			t.Errorf("ParseDate(%q) = %v, quer erro", in, d)
		}
	}
}

func TestParsePercent(t *testing.T) {
	cases := []struct{ in, want string }{
		{"0,05%", "0.05"},
		{"13,20%", "13.2"},
		{"100,00%", "100"},
		{"-1,50%", "-1.5"},
	}
	for _, c := range cases {
		got, err := ParsePercent(c.in)
		if err != nil {
			t.Errorf("ParsePercent(%q): erro inesperado: %v", c.in, err)
			continue
		}
		if !got.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("ParsePercent(%q) = %s, quer %s", c.in, got, c.want)
		}
	}
}

func TestParsePercentRejects(t *testing.T) {
	// "13,20% a.a.", "CDI" e "IPCA + 6,83%" são taxa de aplicação: texto livre,
	// guardado como veio (rate_text, specs/002). Não são percentuais simples.
	for _, in := range []string{"", "%", "13,20", "13,20% a.a.", "CDI", "IPCA + 6,83%", "13.20%", "13,20 %", "%13,20"} {
		if d, err := ParsePercent(in); err == nil {
			t.Errorf("ParsePercent(%q) = %s, quer erro", in, d)
		}
	}
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
