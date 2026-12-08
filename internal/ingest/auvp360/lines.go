package auvp360

import (
	"math"
	"sort"
	"strings"
)

// Line é uma linha visual de uma página: fragmentos com o mesmo yTop (dentro
// da tolerância), em ordem de X.
type Line struct {
	Page      int
	YTop      float64 // do primeiro fragmento da linha
	Fragments []Fragment
}

// Text junta os fragmentos da linha, inserindo espaço só onde há buraco
// visível (mais que 0.25 x FontSize): fragmentos colados, como um nome
// truncado seguido de "…", ficam juntos.
func (l Line) Text() string {
	var b strings.Builder
	for i, f := range l.Fragments {
		if i > 0 {
			prev := l.Fragments[i-1]
			if f.X0-prev.X1 > 0.25*math.Max(f.Size, prev.Size) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(f.Text)
	}
	return b.String()
}

// groupIntoLines agrupa fragmentos em linhas visuais: mesmo yTop dentro de
// 0.3 x FontSize, usando a menor das duas fontes — título e subtítulo de
// tamanhos diferentes com baselines próximas são duas linhas, não uma.
// A ordem do content stream não é a visual (no relatório real, o título da
// instituição vem depois das tabelas), então tudo é reordenado.
func groupIntoLines(fs []Fragment) []Line {
	sorted := append([]Fragment(nil), fs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Page != b.Page {
			return a.Page < b.Page
		}
		return a.YTop < b.YTop
	})
	var lines []Line
	for _, f := range sorted {
		if n := len(lines); n > 0 {
			l := &lines[n-1]
			if l.Page == f.Page && math.Abs(f.YTop-l.YTop) <= 0.3*math.Min(f.Size, l.Fragments[0].Size) {
				l.Fragments = append(l.Fragments, f)
				continue
			}
		}
		lines = append(lines, Line{Page: f.Page, YTop: f.YTop, Fragments: []Fragment{f}})
	}
	for i := range lines {
		sort.SliceStable(lines[i].Fragments, func(a, b int) bool {
			return lines[i].Fragments[a].X0 < lines[i].Fragments[b].X0
		})
	}
	return lines
}
