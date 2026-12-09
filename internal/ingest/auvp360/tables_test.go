package auvp360

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func rowTexts(cells []Cell) []string {
	var out []string
	for _, c := range cells {
		out = append(out, c.Text())
	}
	return out
}

func titles(ts []Table) []string {
	var out []string
	for _, tb := range ts {
		out = append(out, tb.Title)
	}
	return out
}

func fixtureTables(t *testing.T, subtitle string) []Table {
	t.Helper()
	ts, err := detectTables(sectionNamed(t, fixtureSections(t), carteira, subtitle))
	if err != nil {
		t.Fatalf("detectTables(%s): %v", subtitle, err)
	}
	return ts
}

func tableTitled(t *testing.T, ts []Table, title string) Table {
	t.Helper()
	for _, tb := range ts {
		if tb.Title == title {
			return tb
		}
	}
	t.Fatalf("tabela %q não encontrada entre %q", title, titles(ts))
	return Table{}
}

func TestDetectTablesRendaVariavel(t *testing.T) {
	ts := fixtureTables(t, "Renda Variável")
	if got, want := titles(ts), []string{"Ações", "Fundos Imobiliários", "Aluguel de Ações"}; !slices.Equal(got, want) {
		t.Fatalf("tabelas = %q, quer %q (mesmo cabeçalho, títulos distintos)", got, want)
	}
	acoes := ts[0]
	if acoes.Institution != "BTG Investimentos" {
		t.Errorf("instituição = %q", acoes.Institution)
	}
	if got, want := labels(acoes), []string{"Ação", "Quantidade", "Preço", "Saldo bruto", "Atualização"}; !slices.Equal(got, want) {
		t.Errorf("colunas = %q, quer %q", got, want)
	}
	if len(acoes.Rows) != 12 {
		t.Fatalf("%d linhas, quer 12", len(acoes.Rows))
	}
	if got, want := rowTexts(acoes.Rows[0].Cells), []string{"PETR4", "300,00", "38,14", "11.442,00", "11/03/26"}; !slices.Equal(got, want) {
		t.Errorf("linha 0 = %q, quer %q", got, want)
	}
	if got, want := rowTexts(acoes.Total), []string{"Total", "", "", "71.532,00", ""}; !slices.Equal(got, want) {
		t.Errorf("Total = %q, quer %q", got, want)
	}
	if got := len(tableTitled(t, ts, "Fundos Imobiliários").Rows); got != 6 {
		t.Errorf("FIIs: %d linhas, quer 6", got)
	}
}

// O rótulo empilhado mais alto do cabeçalho pode ficar sozinho numa linha
// ("Quantidade de" acima de "cotas", com os demais rótulos centrados abaixo):
// ele abre o cabeçalho, não é título de tabela nem de instituição.
func TestDetectTablesHeaderStartsWithLoneStackedLabel(t *testing.T) {
	ts := fixtureTables(t, "Fundos de Investimento")
	if got, want := titles(ts), []string{"Fundos de Investimento"}; !slices.Equal(got, want) {
		t.Fatalf("tabelas = %q, quer %q", got, want)
	}
	if ts[0].Institution != "Nubank" {
		t.Errorf("instituição = %q, quer Nubank", ts[0].Institution)
	}
	want := []string{"Produto", "Liquidez", "Preço", "Quantidade de cotas", "Saldo bruto", "Atualização"}
	if got := labels(ts[0]); !slices.Equal(got, want) {
		t.Errorf("colunas = %q, quer %q", got, want)
	}
	if len(ts[0].Rows) != 2 {
		t.Errorf("%d linhas, quer 2", len(ts[0].Rows))
	}
}

func TestDetectTablesStackedHeaderLabels(t *testing.T) {
	aluguel := tableTitled(t, fixtureTables(t, "Renda Variável"), "Aluguel de Ações")
	want := []string{"Ação", "Quantidade", "Posição", "Data da operação", "Data de vencimento", "Taxa ano %",
		"Valor de referência", "Valor de repasse", "Valor contratado", "Resultado líquido"}
	if got := labels(aluguel); !slices.Equal(got, want) {
		t.Errorf("Aluguel: colunas = %q, quer %q", got, want)
	}
	cdb := tableTitled(t, fixtureTables(t, "Renda Fixa"), "CDB")
	want = []string{"Produto Emissor", "Vencimento", "Taxa de aplicação", "Quantidade", "Preço", "Saldo líquido", "Saldo bruto", "Atualização"}
	if got := labels(cdb); !slices.Equal(got, want) {
		t.Errorf("CDB: colunas = %q, quer %q", got, want)
	}
}

// Heurística de célula multi-linha por FontSize: as linhas de fonte maior são
// o texto principal, as de fonte menor, o secundário.
func TestDetectTablesMultiLineCellByFontSize(t *testing.T) {
	ts := fixtureTables(t, "Internacional")
	if got, want := titles(ts), []string{"Conta Corrente de Investimentos", "ETF"}; !slices.Equal(got, want) {
		t.Fatalf("tabelas = %q, quer %q", got, want)
	}
	etf := ts[1]
	if len(etf.Rows) != 5 {
		t.Fatalf("ETF: %d linhas, quer 5", len(etf.Rows))
	}
	first := etf.Rows[0].Cells[0]
	if first.Main() != "Total Stock Market ETF Vanguard" || first.Secondary() != "VTI | NYSE ARCA" {
		t.Errorf("ETF 0: principal %q secundário %q", first.Main(), first.Secondary())
	}
	if got := rowTexts(etf.Rows[0].Cells)[1:]; !slices.Equal(got, []string{"18,40", "1.642,55", "1.488,20", "27.382,88", "30.222,92", "12/03/26"}) {
		t.Errorf("ETF 0 demais células = %q", got)
	}

	rf := fixtureTables(t, "Renda Fixa")
	ntnbp := tableTitled(t, rf, "TESOURO DIRETO - NTNB-P")
	if len(ntnbp.Rows) != 1 {
		t.Fatalf("NTNB-P: %d linhas, quer 1", len(ntnbp.Rows))
	}
	cell := ntnbp.Rows[0].Cells
	if cell[0].Main() != "TESOURO DIRETO - NTNB-P" || cell[0].Secondary() != "BACEN-BANCO CENTRAL DO BRASIL - RJ" {
		t.Errorf("NTNB-P produto %q emissor %q", cell[0].Main(), cell[0].Secondary())
	}
	if cell[2].Text() != "IPCA + 6,21%" {
		t.Errorf("taxa em duas linhas = %q, quer \"IPCA + 6,21%%\"", cell[2].Text())
	}
}

// O rótulo da instituição vale para as tabelas abaixo dele, inclusive na
// página seguinte da mesma seção, até o próximo rótulo.
func TestDetectTablesInstitutionPerTable(t *testing.T) {
	ts := fixtureTables(t, "Renda Fixa")
	var got []string
	for _, tb := range ts {
		got = append(got, tb.Institution+"/"+tb.Title+fmt.Sprintf("/%d", len(tb.Rows)))
	}
	want := []string{
		"BTG Investimentos/CDB/3",
		"BTG Investimentos/TESOURO DIRETO - NTNB-P/1",
		"BTG Investimentos/TESOURO DIRETO - NTN-B1/1",
		"Nubank/LCA/1",
		"Nubank/RDB/1",
		"Nubank/LTN/1",
	}
	if !slices.Equal(got, want) {
		t.Errorf("tabelas = %q, quer %q", got, want)
	}
}

func TestDetectTablesContinuesAfterRepeatedHeader(t *testing.T) {
	hdr := func(p int, y float64) []Line {
		return []Line{
			{Page: p, YTop: y, Fragments: []Fragment{
				{Page: p, X0: 40, X1: 60, YTop: y, Size: 8, Font: "Helvetica-Bold", Text: "Ação"},
				{Page: p, X0: 200, X1: 245, YTop: y, Size: 8, Font: "Helvetica-Bold", Text: "Saldo"},
			}},
		}
	}
	row := func(p int, y float64, a, v string) Line {
		return Line{Page: p, YTop: y, Fragments: []Fragment{
			{Page: p, Obj: int(y), X0: 40, X1: 60, YTop: y, Size: 8, Font: "Helvetica", Text: a},
			{Page: p, Obj: int(y) + 1, X0: 225, X1: 245, YTop: y, Size: 8, Font: "Helvetica", Text: v},
		}}
	}
	var ls []Line
	ls = append(ls, ln(1, 100, 8, true, "Ações"))
	ls = append(ls, hdr(1, 120)...)
	ls = append(ls, row(1, 140, "AAAA3", "1,00"), row(1, 160, "BBBB4", "2,00"))
	ls = append(ls, ln(2, 100, 8, true, "Ações"))
	ls = append(ls, hdr(2, 120)...)
	ls = append(ls, row(2, 140, "CCCC3", "3,00"))
	ls = append(ls, Line{Page: 2, YTop: 160, Fragments: []Fragment{
		{Page: 2, X0: 40, X1: 60, YTop: 160, Size: 8, Font: "Helvetica-Bold", Text: "Total"},
		{Page: 2, X0: 225, X1: 245, YTop: 160, Size: 8, Font: "Helvetica-Bold", Text: "6,00"},
	}})

	ts, err := detectTables(Section{Title: carteira, Subtitle: "Renda Variável", Pages: []int{1, 2}, Lines: ls})
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 1 {
		t.Fatalf("tabelas = %q, quer uma só, continuada na página 2", titles(ts))
	}
	var got []string
	for _, r := range ts[0].Rows {
		got = append(got, r.Cells[0].Text())
	}
	if !slices.Equal(got, []string{"AAAA3", "BBBB4", "CCCC3"}) || !slices.Equal(ts[0].Pages, []int{1, 2}) {
		t.Errorf("linhas = %q páginas = %v", got, ts[0].Pages)
	}
	if rowTexts(ts[0].Total)[1] != "6,00" {
		t.Errorf("Total = %q", rowTexts(ts[0].Total))
	}
}

func TestDetectTablesOrphanFragmentIsError(t *testing.T) {
	ls := []Line{
		ln(3, 100, 8, true, "Ações"),
		{Page: 3, YTop: 120, Fragments: []Fragment{
			{Page: 3, X0: 40, X1: 60, YTop: 120, Size: 8, Font: "Helvetica-Bold", Text: "Ação"},
			{Page: 3, X0: 200, X1: 245, YTop: 120, Size: 8, Font: "Helvetica-Bold", Text: "Saldo"},
		}},
		// valor sem célula de primeira coluna que o ancore
		{Page: 3, YTop: 140, Fragments: []Fragment{{Page: 3, X0: 225, X1: 245, YTop: 140, Size: 8, Font: "Helvetica", Text: "9,99"}}},
	}
	_, err := detectTables(Section{Title: carteira, Subtitle: "Renda Variável", Pages: []int{3}, Lines: ls})
	if err == nil || !strings.Contains(err.Error(), "página 3") || !strings.Contains(err.Error(), "Ações") {
		t.Errorf("erro = %v, quer erro nomeando a tabela e a página", err)
	}
}

// checkTotals confere, em toda tabela com linha Total, que cada valor do
// Total é a soma da coluna (tolerância R$ 0,05, specs/000). É o que prova que
// nenhuma célula foi parar na coluna ou na linha errada.
func checkTotals(t *testing.T, where string, ts []Table) int {
	t.Helper()
	checked := 0
	for _, tb := range ts {
		for j, tc := range tb.Total {
			total, err := ParseDecimal(tc.Text())
			if j == 0 || err != nil {
				continue
			}
			sum := decimal.Zero
			for i, r := range tb.Rows {
				v, err := ParseDecimal(r.Cells[j].Text())
				if err != nil {
					t.Errorf("%s/%s linha %d coluna %q: célula não numérica", where, tb.Title, i, tb.Columns[j].Label)
					continue
				}
				sum = sum.Add(v)
			}
			if diff := sum.Sub(total).Abs(); diff.GreaterThan(decimal.RequireFromString("0.05")) {
				t.Errorf("%s/%s coluna %q: soma das linhas difere do Total em %s", where, tb.Title, tb.Columns[j].Label, diff)
			}
			checked++
		}
	}
	return checked
}

func TestDetectTablesTotalsFixture(t *testing.T) {
	n := 0
	for _, s := range fixtureSections(t) {
		if s.Title != carteira {
			continue
		}
		ts, err := detectTables(s)
		if err != nil {
			t.Fatalf("%s: %v", s.Subtitle, err)
		}
		n += checkTotals(t, s.Subtitle, ts)
	}
	if n < 8 {
		t.Errorf("só %d colunas de Total conferidas na fixture", n)
	}
	t.Logf("%d colunas de Total conferidas", n)
}

func TestDetectTablesReal(t *testing.T) { forEachRealPDF(t, testDetectTablesReal) }

func testDetectTablesReal(t *testing.T, pdf []byte) {
	fs, err := extractFragments(pdf)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range detectSections(groupIntoLines(fs)) {
		if s.Title != carteira {
			continue
		}
		ts, err := detectTables(s)
		if err != nil {
			t.Fatalf("%s: %v", s.Subtitle, err)
		}
		for _, tb := range ts {
			if len(tb.Rows) == 0 || tb.Institution == "" {
				t.Errorf("%s/%s: %d linhas, instituição %q", s.Subtitle, tb.Title, len(tb.Rows), tb.Institution)
			}
			for i, r := range tb.Rows {
				if r.Cells[0].Text() == "" {
					t.Errorf("%s/%s linha %d sem primeira célula", s.Subtitle, tb.Title, i)
				}
			}
		}
		if s.Subtitle == "Renda Variável" {
			tableTitled(t, ts, "Ações") // o mesmo cabeçalho de FIIs: só o título as separa
		}
		n += checkTotals(t, s.Subtitle, ts)
	}
	if n == 0 {
		t.Error("nenhum Total conferido no relatório real")
	}
	t.Logf("%d colunas de Total conferidas", n)
}
