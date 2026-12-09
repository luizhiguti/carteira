package auvp360

import (
	"slices"
	"strings"
	"testing"
)

func ln(page int, y, size float64, bold bool, text string) Line {
	font := "Helvetica"
	if bold {
		font = "Helvetica-Bold"
	}
	return Line{Page: page, YTop: y, Fragments: []Fragment{{Page: page, YTop: y, Size: size, Font: font, Text: text, X1: 100}}}
}

func bodyTexts(s Section) []string { return lineTexts(s.Lines) }

func subtitlesOf(ss []Section, title string) []string {
	var out []string
	for _, s := range ss {
		if s.Title == title {
			out = append(out, s.Subtitle)
		}
	}
	return out
}

func sectionNamed(t *testing.T, ss []Section, title, subtitle string) Section {
	t.Helper()
	for _, s := range ss {
		if s.Title == title && s.Subtitle == subtitle {
			return s
		}
	}
	t.Fatalf("seção %q / %q não encontrada", title, subtitle)
	return Section{}
}

func fixtureSections(t *testing.T) []Section {
	t.Helper()
	return detectSections(groupIntoLines(fixtureFragments(t)))
}

const carteira = "Carteira de Investimentos"

// Páginas da fixture sintética: mudam quando tools/gen-fixture ganha página.
const (
	fixtureIntlPage = 8  // Internacional
	fixtureRVPage   = 12 // Renda Variável
)

func TestDetectSectionsCarteiraMarkets(t *testing.T) {
	got := subtitlesOf(fixtureSections(t), carteira)
	want := []string{"Internacional", "Renda Fixa", "Fundos de Investimento", "Renda Variável", "CriptoAtivos", "Conta Corrente"}
	if !slices.Equal(got, want) {
		t.Errorf("mercados da carteira = %q, quer %q", got, want)
	}
}

func TestDetectSectionsHeaderBlock(t *testing.T) {
	s := sectionNamed(t, fixtureSections(t), carteira, "Renda Variável")
	if s.Updated != "12/03/2026" {
		t.Errorf("Updated = %q, quer 12/03/2026 (linha \"Atualização:\" do cabeçalho)", s.Updated)
	}
	if !slices.Equal(s.Pages, []int{fixtureRVPage}) {
		t.Errorf("Pages = %v, quer [%d]", s.Pages, fixtureRVPage)
	}
	body := bodyTexts(s)
	if len(body) == 0 || body[0] != "BTG Investimentos" {
		t.Errorf("corpo começa com %q, quer a instituição, sem título/subtítulo/atualização", body[:min(len(body), 1)])
	}
	if !slices.Contains(body, "PETR4 300,00 38,14 11.442,00 11/03/26") {
		t.Error("linha de PETR4 fora do corpo de Renda Variável")
	}
}

// Na fixture, CriptoAtivos e Conta Corrente dividem a página 8: seção começa
// em título, não em página.
func TestDetectSectionsTwoOnOnePage(t *testing.T) {
	ss := fixtureSections(t)
	cripto := bodyTexts(sectionNamed(t, ss, carteira, "CriptoAtivos"))
	cc := bodyTexts(sectionNamed(t, ss, carteira, "Conta Corrente"))
	if slices.Contains(cripto, "Conta Corrente de Investimentos") {
		t.Error("corpo de CriptoAtivos invadiu a seção Conta Corrente")
	}
	if !slices.Contains(cc, "Conta Corrente de Investimentos") {
		t.Errorf("corpo de Conta Corrente sem a tabela: %q", cc)
	}
}

func TestDetectSectionsTitleNeedsLargeFont(t *testing.T) {
	// Entradas do índice usam o nome das seções em 12pt: não são títulos.
	ss := detectSections([]Line{
		ln(2, 98, 12, false, "Visão do patrimônio"),
		ln(2, 105, 21, false, "Índice"),
		ln(2, 128, 12, false, "Instituições"),
	})
	if len(ss) != 1 || ss[0].Title != "Índice" || ss[0].Subtitle != "" {
		t.Fatalf("seções = %+v, quer só \"Índice\"", ss)
	}
	if got := bodyTexts(ss[0]); !slices.Equal(got, []string{"Instituições"}) {
		t.Errorf("corpo = %q", got)
	}
}

func TestDetectSectionsJoinsMultiLineTitle(t *testing.T) {
	ss := detectSections([]Line{
		ln(1, 246, 37.5, false, "Primeira"),
		ln(1, 283, 37.5, false, "linha"),
		ln(1, 379, 10.5, true, "corpo"),
	})
	if len(ss) != 1 || ss[0].Title != "Primeira linha" {
		t.Fatalf("seções = %+v, quer um título \"Primeira linha\"", ss)
	}
}

func TestDetectSectionsContinuationAcrossPages(t *testing.T) {
	head := func(p int, sub string) []Line {
		return []Line{
			ln(p, 41, 16.5, false, carteira),
			ln(p, 57, 9, false, sub),
			ln(p, 78, 6.75, true, "Atualização: 07/08/2026 Valores em BRL"),
		}
	}
	var ls []Line
	ls = append(ls, head(11, "Internacional")...)
	ls = append(ls, ln(11, 136, 8.25, true, "Conta Corrente de Investimentos"))
	ls = append(ls, head(12, "Internacional")...)
	ls = append(ls, ln(12, 136, 8.25, true, "ETF"))
	ls = append(ls, head(13, "Renda Fixa")...)
	ls = append(ls, ln(13, 136, 8.25, true, "CDB"))

	ss := detectSections(ls)
	if got := subtitlesOf(ss, carteira); !slices.Equal(got, []string{"Internacional", "Renda Fixa"}) {
		t.Fatalf("seções = %q, quer Internacional (contínua) e Renda Fixa", got)
	}
	intl := ss[0]
	if !slices.Equal(intl.Pages, []int{11, 12}) {
		t.Errorf("Pages = %v, quer [11 12]", intl.Pages)
	}
	if got := bodyTexts(intl); !slices.Equal(got, []string{"Conta Corrente de Investimentos", "ETF"}) {
		t.Errorf("corpo = %q: a continuação junta os corpos e descarta o cabeçalho repetido", got)
	}
	if intl.Updated != "07/08/2026" {
		t.Errorf("Updated = %q, quer 07/08/2026", intl.Updated)
	}
}

func TestDetectSectionsReal(t *testing.T) { forEachRealPDF(t, testDetectSectionsReal) }

func testDetectSectionsReal(t *testing.T, pdf []byte) {
	fs, err := extractFragments(pdf)
	if err != nil {
		t.Fatal(err)
	}
	ss := detectSections(groupIntoLines(fs))
	got := subtitlesOf(ss, carteira)
	seen := map[string]bool{}
	for _, m := range got {
		if seen[m] {
			t.Errorf("mercado %q aparece em duas seções: continuação entre páginas não foi unida (%q)", m, got)
		}
		seen[m] = true
	}
	for _, m := range []string{"Internacional", "Renda Fixa", "Renda Variável"} {
		if !seen[m] {
			t.Errorf("mercado %q ausente das seções da carteira: %q", m, got)
		}
	}
	for _, s := range ss {
		if s.Title == carteira && !strings.Contains(s.Updated, "/") {
			t.Errorf("seção %q sem data de atualização", s.Subtitle)
		}
	}
}
