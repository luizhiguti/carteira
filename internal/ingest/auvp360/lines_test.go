package auvp360

import (
	"slices"
	"testing"
)

func frag(page int, x0, x1, yTop, size float64, text string) Fragment {
	return Fragment{Page: page, X0: x0, X1: x1, YTop: yTop, Size: size, Font: "Helvetica", Text: text}
}

func lineTexts(ls []Line) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Text())
	}
	return out
}

func TestGroupIntoLinesClustersByYTolerance(t *testing.T) {
	// Tolerância 0.3 x FontSize (plan.md): 10pt -> 3pt.
	ls := groupIntoLines([]Fragment{
		frag(1, 0, 10, 100, 10, "a"),
		frag(1, 20, 30, 102.9, 10, "b"), // 2.9pt abaixo: mesma linha
		frag(1, 40, 50, 104, 10, "c"),   // 4pt abaixo: outra linha
	})
	if got, want := lineTexts(ls), []string{"a b", "c"}; !slices.Equal(got, want) {
		t.Errorf("linhas = %q, quer %q", got, want)
	}
}

func TestGroupIntoLinesToleranceUsesSmallerFont(t *testing.T) {
	// Título de 19pt e subtítulo de 9.5pt com baselines a 4.5pt: são duas
	// linhas. Com a fonte maior (0.3 x 19 = 5.7pt) seriam fundidas.
	ls := groupIntoLines([]Fragment{
		frag(1, 57, 270, 70.35, 19, "Carteira de Investimentos"),
		frag(1, 57, 120, 74.85, 9.5, "Renda Variável"),
	})
	if got, want := lineTexts(ls), []string{"Carteira de Investimentos", "Renda Variável"}; !slices.Equal(got, want) {
		t.Errorf("linhas = %q, quer %q", got, want)
	}
}

func TestGroupIntoLinesOrdersByX(t *testing.T) {
	ls := groupIntoLines([]Fragment{
		frag(1, 40, 50, 100, 10, "c"),
		frag(1, 0, 10, 100.5, 10, "a"),
		frag(1, 20, 30, 100, 10, "b"),
	})
	if got := lineTexts(ls); !slices.Equal(got, []string{"a b c"}) {
		t.Errorf("linhas = %q, quer [\"a b c\"]", got)
	}
}

func TestLineTextInsertsSpaceOnlyOnGap(t *testing.T) {
	// Espaço quando o buraco entre fragmentos passa de 0.25 x FontSize.
	ls := groupIntoLines([]Fragment{
		frag(1, 0, 10, 100, 10, "Itaú Unib"),
		frag(1, 10.5, 15, 100, 10, "…"), // 0.5pt: colado
		frag(1, 18, 30, 100, 10, "BRL"), // 3pt: espaço
	})
	if got := lineTexts(ls); !slices.Equal(got, []string{"Itaú Unib… BRL"}) {
		t.Errorf("linhas = %q, quer [\"Itaú Unib… BRL\"]", got)
	}
}

func TestGroupIntoLinesKeepsPagesApart(t *testing.T) {
	ls := groupIntoLines([]Fragment{
		frag(2, 0, 10, 100, 10, "p2"),
		frag(1, 0, 10, 100, 10, "p1"),
	})
	if len(ls) != 2 || ls[0].Page != 1 || ls[1].Page != 2 {
		t.Errorf("linhas = %+v, quer uma por página, em ordem", ls)
	}
}

func findLine(ls []Line, text string) (Line, bool) {
	for _, l := range ls {
		if l.Text() == text {
			return l, true
		}
	}
	return Line{}, false
}

const acoesHeader = "Ação Quantidade Preço Saldo bruto Atualização"

func TestLinesAcoesHeaderFixture(t *testing.T) {
	ls := groupIntoLines(fixtureFragments(t))
	h, ok := findLine(ls, acoesHeader)
	if !ok {
		t.Fatalf("cabeçalho de Ações %q não reconstruído", acoesHeader)
	}
	if len(h.Fragments) != 5 {
		t.Errorf("cabeçalho em %d fragmentos, quer 5 (um por coluna)", len(h.Fragments))
	}
	if _, ok := findLine(ls, "PETR4 300,00 38,14 11.442,00 11/03/26"); !ok {
		t.Error("linha de dados de PETR4 não reconstruída")
	}
}

// No relatório real os glifos vêm um por Tj; sem a extração por text object
// com largura real o rótulo sairia partido ("Saldo b ruto").
func TestLinesAcoesHeaderReal(t *testing.T) {
	forEachRealPDF(t, func(t *testing.T, pdf []byte) {
		fs, err := extractFragments(pdf)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := findLine(groupIntoLines(fs), acoesHeader); !ok {
			t.Fatalf("cabeçalho de Ações %q não reconstruído no relatório real", acoesHeader)
		}
	})
}
