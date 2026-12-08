package auvp360

import "strings"

// Section é um trecho do relatório aberto por um título de página
// ("Carteira de Investimentos") e seu subtítulo ("Renda Variável"), que na
// carteira define o mercado. Uma seção pode atravessar páginas e uma página
// pode ter mais de uma seção.
type Section struct {
	Title    string
	Subtitle string // vazio se a seção não tem
	Updated  string // data da linha "Atualização: dd/mm/aaaa" do cabeçalho, como veio
	Pages    []int
	Lines    []Line // corpo: tudo abaixo do cabeçalho até o próximo título
}

// Título de página: fonte regular de 14pt ou mais. Os títulos dos dois PDFs
// conhecidos têm 15 a 37.5pt; o maior texto de corpo, 12pt (entradas do
// índice, que repetem os nomes das seções).
const titleMinSize = 14

const updatedPrefix = "Atualização:"

func isTitle(l Line) bool {
	f := l.Fragments[0]
	return f.Size >= titleMinSize && !f.Bold()
}

// updatedDate reconhece a linha "Atualização: dd/mm/aaaa [Valores em BRL]".
func updatedDate(l Line) (string, bool) {
	rest, ok := strings.CutPrefix(l.Text(), updatedPrefix)
	if !ok {
		return "", false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", false
	}
	if _, err := ParseDate(fields[0]); err != nil {
		return "", false
	}
	return fields[0], true
}

// detectSections divide as linhas em seções pelas âncoras textuais de título,
// nunca por número de página (plan.md). O cabeçalho de seção é:
//
//	título (uma ou mais linhas)
//	subtítulo           — só se seguido da linha "Atualização:"
//	Atualização: …      — opcional
//
// Uma seção com o mesmo título e subtítulo da anterior é continuação (o
// relatório repete o cabeçalho a cada página): as páginas e os corpos são
// unidos e o cabeçalho repetido é descartado.
func detectSections(ls []Line) []Section {
	var out []Section
	for i := 0; i < len(ls); {
		if !isTitle(ls[i]) {
			if n := len(out); n > 0 {
				addPage(&out[n-1], ls[i].Page)
				out[n-1].Lines = append(out[n-1].Lines, ls[i])
			}
			i++
			continue
		}

		page := ls[i].Page
		var title []string
		for i < len(ls) && isTitle(ls[i]) {
			title = append(title, ls[i].Text())
			i++
		}
		s := Section{Title: strings.Join(title, " "), Pages: []int{page}}
		if i+1 < len(ls) && !ls[i].Fragments[0].Bold() {
			if d, ok := updatedDate(ls[i+1]); ok {
				s.Subtitle, s.Updated = ls[i].Text(), d
				i += 2
			}
		}
		if s.Updated == "" && i < len(ls) {
			if d, ok := updatedDate(ls[i]); ok {
				s.Updated = d
				i++
			}
		}

		if n := len(out); n > 0 && out[n-1].Title == s.Title && out[n-1].Subtitle == s.Subtitle {
			addPage(&out[n-1], page)
			if out[n-1].Updated == "" {
				out[n-1].Updated = s.Updated
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

func addPage(s *Section, page int) {
	if s.Pages[len(s.Pages)-1] != page {
		s.Pages = append(s.Pages, page)
	}
}
