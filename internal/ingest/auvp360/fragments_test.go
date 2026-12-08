package auvp360

import (
	"math"
	"os"
	"testing"
)

const (
	fixturePath = "../../../testdata/fixture-sintetica.pdf"
	// Relatório real: gitignored, existe só na máquina do autor (ADR 0004).
	// Testes que o usam fazem t.Skip quando ausente e nunca contêm valores
	// literais dele — só propriedades calculadas na hora.
	realPath = "../../../testdata/real.pdf"
)

func readPDF(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) && path == realPath {
		t.Skip("testdata/real.pdf ausente (gitignored; só na máquina do autor)")
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixtureFragments(t *testing.T) []Fragment {
	t.Helper()
	fs, err := extractFragments(readPDF(t, fixturePath))
	if err != nil {
		t.Fatalf("extractFragments(fixture): %v", err)
	}
	return fs
}

// find devolve o primeiro fragmento da página com exatamente esse texto.
func find(t *testing.T, fs []Fragment, page int, text string) Fragment {
	t.Helper()
	for _, f := range fs {
		if f.Page == page && f.Text == text {
			return f
		}
	}
	t.Fatalf("fragmento %q não encontrado na página %d", text, page)
	return Fragment{}
}

func TestExtractFragmentsCellsOfARow(t *testing.T) {
	fs := fixtureFragments(t)
	petr := find(t, fs, 7, "PETR4")
	var row []string
	for _, f := range fs {
		if f.Page == 7 && math.Abs(f.YTop-petr.YTop) < 0.5 {
			row = append(row, f.Text)
		}
	}
	want := []string{"PETR4", "300,00", "38,14", "11.442,00", "11/03/26"}
	if len(row) < len(want) {
		t.Fatalf("linha de PETR4 = %q, quer começar com %q", row, want)
	}
	for i, w := range want {
		if row[i] != w {
			t.Fatalf("linha de PETR4 = %q, quer %q (cada célula um fragmento, em ordem de X)", row, want)
		}
	}
	if petr.Font != "Helvetica" || math.Abs(petr.Size-7.5) > 0.01 {
		t.Errorf("PETR4: fonte %q tamanho %.2f, quer Helvetica 7.5", petr.Font, petr.Size)
	}
}

func TestExtractFragmentsYTopGrowsDownward(t *testing.T) {
	fs := fixtureFragments(t)
	title := find(t, fs, 7, "Carteira de Investimentos")
	petr := find(t, fs, 7, "PETR4")
	if !(title.YTop > 0 && title.YTop < petr.YTop && petr.YTop < 842) {
		t.Errorf("yTop título=%.2f PETR4=%.2f: o título fica acima da tabela, yTop cresce para baixo", title.YTop, petr.YTop)
	}
}

// Fonte standard-14 não traz /Widths: sem as métricas AFM, X1 seria igual a
// X0 e não haveria borda direita. ReportLab alinha à direita pela largura
// real, então valor e rótulo da coluna terminam no mesmo X.
func TestExtractFragmentsRightEdgesUseRealWidths(t *testing.T) {
	fs := fixtureFragments(t)
	for _, p := range []struct{ label, value string }{
		{"Quantidade", "300,00"},
		{"Preço", "38,14"},
		{"Saldo bruto", "11.442,00"},
	} {
		l, v := find(t, fs, 7, p.label), find(t, fs, 7, p.value)
		if v.X1 <= v.X0 {
			t.Errorf("%q: X1=%.2f <= X0=%.2f, largura não calculada", p.value, v.X1, v.X0)
		}
		if math.Abs(l.X1-v.X1) > 0.05 {
			t.Errorf("borda direita: %q termina em %.2f, %q em %.2f", p.label, l.X1, p.value, v.X1)
		}
	}
}

func TestExtractFragmentsTwoLineCell(t *testing.T) {
	fs := fixtureFragments(t)
	name := find(t, fs, 5, "Gold Trust (ETF) iShares")
	tick := find(t, fs, 5, "IAU | NYSE ARCA")
	if name.Obj != tick.Obj {
		t.Errorf("nome (obj %d) e ticker (obj %d) vêm do mesmo text object", name.Obj, tick.Obj)
	}
	if !(tick.Size < name.Size && tick.YTop > name.YTop) {
		t.Errorf("ticker: tamanho %.2f yTop %.2f; nome: %.2f %.2f — quer ticker menor e abaixo",
			tick.Size, tick.YTop, name.Size, name.YTop)
	}
}

func TestExtractFragmentsBold(t *testing.T) {
	fs := fixtureFragments(t)
	if !find(t, fs, 7, "Ações").Bold() || find(t, fs, 7, "PETR4").Bold() {
		t.Error("título de seção é negrito, célula de dado não")
	}
}

func TestExtractFragmentsRejectsInvalidPDF(t *testing.T) {
	b := readPDF(t, fixturePath)
	for name, in := range map[string][]byte{
		"vazio":     nil,
		"não-pdf":   []byte("isto não é um PDF"),
		"truncado":  b[:len(b)/2],
		"cabeçalho": b[:16],
	} {
		if _, err := extractFragments(in); err == nil {
			t.Errorf("%s: quer erro", name)
		}
	}
}

// Relatório real: fontes Type0/Identity-H, larguras só em
// DescendantFonts /W. Sem elas, glifos de um mesmo Tj colapsam no mesmo X e
// aparecem buracos falsos ("Saldo b|ruto"). Verifica que o rótulo sai
// inteiro e que a coluna de valores alinha à direita com ele.
func TestExtractFragmentsRealType0Widths(t *testing.T) {
	fs, err := extractFragments(readPDF(t, realPath))
	if err != nil {
		t.Fatalf("extractFragments(real): %v", err)
	}
	var header *Fragment
	for i, f := range fs {
		if f.Text == "Saldo bruto" && f.Bold() {
			header = &fs[i]
			break
		}
	}
	if header == nil {
		t.Fatal(`rótulo "Saldo bruto" não encontrado inteiro em nenhuma página`)
	}
	n, worst := 0, 0.0
	for _, f := range fs {
		if f.Page != header.Page || f.YTop <= header.YTop || math.Abs(f.X1-header.X1) > 3 {
			continue
		}
		if _, err := ParseDecimal(f.Text); err != nil {
			continue
		}
		n++
		worst = math.Max(worst, math.Abs(f.X1-header.X1))
	}
	if n == 0 || worst > 0.6 {
		t.Errorf("coluna Saldo bruto: %d valores, desvio máximo da borda direita %.2fpt (quer > 0 e <= 0.6)", n, worst)
	}
}
