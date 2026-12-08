package auvp360

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

// Column é uma coluna de tabela, definida pelos rótulos do cabeçalho. Um
// rótulo pode estar empilhado em várias linhas ("Taxa de" / "aplicação").
type Column struct {
	Label  string     // rótulos empilhados unidos por espaço
	Labels []Fragment // os fragmentos do rótulo, de cima para baixo
}

// Cell é o conteúdo de uma célula: uma ou mais linhas, de cima para baixo.
type Cell struct{ Lines []Fragment }

// Text une todas as linhas da célula.
func (c Cell) Text() string { return joinTexts(c.Lines, func(Fragment) bool { return true }) }

// Main une as linhas na maior fonte da célula: o texto principal (nome do
// ETF, produto de renda fixa). Heurística de célula multi-linha por
// FontSize (plan.md).
func (c Cell) Main() string {
	m := c.maxSize()
	return joinTexts(c.Lines, func(f Fragment) bool { return f.Size >= m-0.01 })
}

// Secondary une as linhas em fonte menor: "TICKER | EXCHANGE", emissor.
func (c Cell) Secondary() string {
	m := c.maxSize()
	return joinTexts(c.Lines, func(f Fragment) bool { return f.Size < m-0.01 })
}

func (c Cell) maxSize() float64 {
	m := 0.0
	for _, f := range c.Lines {
		m = math.Max(m, f.Size)
	}
	return m
}

func joinTexts(fs []Fragment, keep func(Fragment) bool) string {
	var parts []string
	for _, f := range fs {
		if keep(f) {
			parts = append(parts, f.Text)
		}
	}
	return strings.Join(parts, " ")
}

// Row é uma linha de dados; Cells tem uma célula por coluna.
type Row struct {
	Page  int
	Cells []Cell
}

// Table é uma tabela de uma seção: título em negrito, cabeçalho, linhas e,
// se houver, a linha Total (mesmo formato de Cells).
type Table struct {
	Institution string // título de instituição em vigor acima da tabela
	Title       string
	Columns     []Column
	Rows        []Row
	Total       []Cell
	Pages       []int
}

// detectTables reconstrói as tabelas do corpo de uma seção.
//
// Título de tabela: linha em negrito de um único fragmento seguida de um
// cabeçalho (isHeaderStart). Linha em negrito de um fragmento que não é seguida de cabeçalho
// é título de instituição, e vale para as tabelas abaixo dela.
// Cabeçalho: linhas consecutivas e próximas com texto em negrito; rótulos
// sobrepostos em X formam um só.
// Fim da tabela: linha "Total", ou outro título. O mesmo título com o mesmo
// cabeçalho repetido numa página seguinte é continuação.
//
// Fragmento que não cabe em linha nenhuma é erro: um PDF corrompido falha
// alto, nomeando tabela e página (spec 001, critério 4).
func detectTables(s Section) ([]Table, error) {
	ls := s.Lines
	var out []Table
	inst := ""
	for i := 0; i < len(ls); {
		l := ls[i]
		if !isHeading(l) {
			return nil, fmt.Errorf("seção %q, página %d: linha fora de tabela: %q", s.Subtitle, l.Page, l.Text())
		}
		if !isHeaderStart(ls, i+1) {
			inst = l.Text()
			i++
			continue
		}
		tb, next, err := readTable(ls, i, inst)
		if err != nil {
			return nil, fmt.Errorf("seção %q: %w", s.Subtitle, err)
		}
		out = append(out, tb)
		i = next
	}
	return out, nil
}

func isHeading(l Line) bool {
	return len(l.Fragments) == 1 && l.Fragments[0].Bold() && !isTotal(l)
}

func isTotal(l Line) bool { return l.Fragments[0].Bold() && l.Fragments[0].Text == "Total" }

func hasBold(l Line) bool {
	return slices.ContainsFunc(l.Fragments, Fragment.Bold)
}

func isHeaderLine(l Line) bool { return len(l.Fragments) >= 2 && hasBold(l) && !isTotal(l) }

// isHeaderStart diz se um cabeçalho começa em ls[i]: numa linha com dois ou
// mais rótulos, ou num rótulo empilhado que sobe sozinho acima dos demais
// ("Quantidade de" / "cotas" ao lado de rótulos de uma linha, centrados) e
// está colado a uma linha assim. Um título fica mais longe do cabeçalho que
// 1.5 x FontSize, por isso não é confundido com esse rótulo.
func isHeaderStart(ls []Line, i int) bool {
	if i >= len(ls) {
		return false
	}
	if isHeaderLine(ls[i]) {
		return true
	}
	return isHeading(ls[i]) && i+1 < len(ls) && isHeaderLine(ls[i+1]) && near(ls[i], ls[i+1])
}

// near: l vem logo abaixo de prev, na mesma página, a menos de 1.5 x FontSize.
func near(prev, l Line) bool {
	return l.Page == prev.Page && l.YTop-prev.YTop <= 1.5*prev.Fragments[0].Size
}

// headerBand lê o cabeçalho que começa em ls[i]: linhas com negrito, cada uma
// a menos de 1.5 x FontSize da anterior, na mesma página.
func headerBand(ls []Line, i int) (cols []Column, next int) {
	var frags []Fragment
	next = i
	for next < len(ls) {
		l := ls[next]
		if !hasBold(l) || isTotal(l) {
			break
		}
		if next > i {
			if !near(ls[next-1], l) {
				break
			}
		} else if !isHeaderStart(ls, i) {
			break
		}
		frags = append(frags, l.Fragments...)
		next++
	}
	return mergeLabels(frags), next
}

// mergeLabels junta rótulos empilhados: fragmentos que se sobrepõem em X em
// pelo menos metade do mais estreito são uma coluna.
func mergeLabels(frags []Fragment) []Column {
	var cols []Column
	for _, f := range frags {
		placed := false
		for k := range cols {
			for _, g := range cols[k].Labels {
				overlap := math.Min(f.X1, g.X1) - math.Max(f.X0, g.X0)
				if overlap >= 0.5*math.Min(f.X1-f.X0, g.X1-g.X0) {
					cols[k].Labels = append(cols[k].Labels, f)
					placed = true
					break
				}
			}
			if placed {
				break
			}
		}
		if !placed {
			cols = append(cols, Column{Labels: []Fragment{f}})
		}
	}
	for k := range cols {
		sort.SliceStable(cols[k].Labels, func(a, b int) bool { return cols[k].Labels[a].YTop < cols[k].Labels[b].YTop })
		cols[k].Label = joinTexts(cols[k].Labels, func(Fragment) bool { return true })
	}
	sort.SliceStable(cols, func(a, b int) bool { return cols[a].left() < cols[b].left() })
	return cols
}

func (c Column) left() float64 {
	m := math.Inf(1)
	for _, f := range c.Labels {
		m = math.Min(m, f.X0)
	}
	return m
}

// dist é a menor distância entre uma borda do fragmento e a mesma borda de um
// rótulo da coluna: esquerda, direita ou centro. O alinhamento muda por
// coluna e por PDF (ADR 0005), então as três valem.
func (c Column) dist(f Fragment) float64 {
	d := math.Inf(1)
	for _, g := range c.Labels {
		d = math.Min(d, math.Abs(f.X0-g.X0))
		d = math.Min(d, math.Abs(f.X1-g.X1))
		d = math.Min(d, math.Abs((f.X0+f.X1)/2-(g.X0+g.X1)/2))
	}
	return d
}

func pickColumn(cols []Column, f Fragment) int {
	best, bd := 0, math.Inf(1)
	for k, c := range cols {
		if d := c.dist(f); d < bd {
			best, bd = k, d
		}
	}
	return best
}

func sameLabels(a, b []Column) bool {
	return slices.EqualFunc(a, b, func(x, y Column) bool { return x.Label == y.Label })
}

func readTable(ls []Line, i int, inst string) (Table, int, error) {
	tb := Table{Institution: inst, Title: ls[i].Text(), Pages: []int{ls[i].Page}}
	cols, j := headerBand(ls, i+1)
	tb.Columns = cols

	// Região de dados, pulando título e cabeçalho repetidos em página nova.
	var data []Line
	lastPage := ls[i].Page
	for j < len(ls) {
		l := ls[j]
		if isTotal(l) {
			tb.Total = make([]Cell, len(cols))
			for _, f := range l.Fragments {
				k := pickColumn(cols, f)
				tb.Total[k].Lines = append(tb.Total[k].Lines, f)
			}
			j++
			break
		}
		if isHeading(l) && l.Text() == tb.Title && l.Page > lastPage && j+1 < len(ls) {
			if again, next := headerBand(ls, j+1); sameLabels(again, cols) {
				j = next
				continue
			}
		}
		if isHeaderStart(ls, j) && l.Page > lastPage {
			if again, next := headerBand(ls, j); sameLabels(again, cols) {
				j = next
				continue
			}
		}
		if hasBold(l) {
			break // próximo título, instituição ou tabela
		}
		data = append(data, l)
		lastPage = l.Page
		j++
	}

	rows, err := buildRows(cols, data)
	if err != nil {
		return Table{}, 0, fmt.Errorf("tabela %q: %w", tb.Title, err)
	}
	tb.Rows = rows
	for _, r := range rows {
		if r.Page != tb.Pages[len(tb.Pages)-1] {
			tb.Pages = append(tb.Pages, r.Page)
		}
	}
	return tb, j, nil
}

// buildRows monta as linhas em duas passadas. Primeiro as células da primeira
// coluna, que ancoram as linhas (uma célula pode ter várias linhas de
// texto). Depois as demais células, que ficam centralizadas verticalmente
// contra a âncora e por isso podem começar acima dela.
func buildRows(cols []Column, data []Line) ([]Row, error) {
	type band struct{ top, bottom float64 }
	var rows []Row
	var bands []band
	var rest []Fragment

	for _, l := range data {
		for _, f := range l.Fragments {
			if pickColumn(cols, f) != 0 {
				rest = append(rest, f)
				continue
			}
			if n := len(rows); n > 0 && continuesCell(rows[n-1].Cells[0], f) {
				rows[n-1].Cells[0].Lines = append(rows[n-1].Cells[0].Lines, f)
				bands[n-1].bottom = f.YTop
				continue
			}
			rows = append(rows, Row{Page: f.Page, Cells: make([]Cell, len(cols))})
			rows[len(rows)-1].Cells[0].Lines = []Fragment{f}
			bands = append(bands, band{top: f.YTop - f.Size, bottom: f.YTop})
		}
	}

	for _, f := range rest {
		best, bd := -1, math.Inf(1)
		for k, b := range bands {
			if rows[k].Page != f.Page {
				continue
			}
			d := math.Max(0, math.Max(b.top-f.YTop, f.YTop-b.bottom))
			if d < bd {
				best, bd = k, d
			}
		}
		if best < 0 || bd > 1.5*f.Size {
			return nil, fmt.Errorf("página %d: fragmento %q (coluna %q) não pertence a nenhuma linha",
				f.Page, f.Text, cols[pickColumn(cols, f)].Label)
		}
		k := pickColumn(cols, f)
		rows[best].Cells[k].Lines = append(rows[best].Cells[k].Lines, f)
	}

	for _, r := range rows {
		for k := range r.Cells {
			sort.SliceStable(r.Cells[k].Lines, func(a, b int) bool {
				x, y := r.Cells[k].Lines[a], r.Cells[k].Lines[b]
				if math.Abs(x.YTop-y.YTop) > 0.01 {
					return x.YTop < y.YTop
				}
				return x.X0 < y.X0
			})
		}
	}
	return rows, nil
}

// continuesCell decide se o fragmento f, da primeira coluna, é mais uma
// linha da célula c em vez do início de uma nova linha de dados:
//   - mesmo text object (a fixture emite a célula inteira num só);
//   - fonte menor que a da célula, logo abaixo (ticker, emissor);
//   - alinhado à esquerda com a última linha e a menos de 1.35 x FontSize
//     abaixo dela (nome que quebra; o relatório real emite uma linha por
//     text object).
func continuesCell(c Cell, f Fragment) bool {
	first, last := c.Lines[0], c.Lines[len(c.Lines)-1]
	if f.Page != last.Page || f.YTop <= last.YTop {
		return false
	}
	gap := f.YTop - last.YTop
	switch {
	case f.Obj == last.Obj:
		return true
	case f.Size < first.Size-0.01 && gap < 2.5*first.Size:
		return true
	case math.Abs(f.X0-last.X0) <= 1 && gap < 1.35*last.Size:
		return true
	}
	return false
}
