// Spike da Fase 0 — DESCARTÁVEL. Ver specs/001-ingest-auvp360/plan.md
// ("Fase 0 — Spike") e docs/adr/0005-extracao-de-pdf.md. Apagar ao fim da
// Etapa 4 (PASSOS.md), quando internal/ingest/auvp360 existir.
//
// Responde às perguntas do portão com evidência no stdout. Nada é gravado em
// disco: rodado contra testdata/real.pdf, a saída contém patrimônio real.
//
// Estágio 1 (extract): reimplementa a máquina de estado de texto de
// Page.Content() da github.com/ledongthuc/pdf sobre pdf.Interpret, registrando
// uma Line por linha de cada text object (BT...ET): extensão x0..x1, baseline
// yTop, tamanho efetivo da fonte, fonte e texto decodificado. Content() não
// serve como está: devolve W=0 para todo glifo nos dois PDFs (só lê /Widths),
// então os glifos de um mesmo Tj colapsam no mesmo X. Aqui o avanço usa a
// largura real: /Widths de fonte simples, DescendantFonts[0] /W + /DW de fonte
// Type0, e métricas AFM de Helvetica para as standard-14 sem largura.
//
// Estágio 2 (tables): acha o título da seção em negrito, a faixa de cabeçalho
// abaixo dele (rótulos empilhados fundidos), valida os rótulos contra um
// schema e atribui cada linha seguinte a uma coluna (borda mais próxima,
// ciente de alinhamento) e a uma linha da tabela (ancorada na primeira coluna;
// células multi-linha empilhadas), até a linha Total ou a próxima seção.
//
// Uso:
//
//	go run ./cmd/spike testdata/fixture-sintetica.pdf    # tabelas + autoverificação
//	go run ./cmd/spike -dump 7 testdata/fixture-sintetica.pdf   # fragmentos de uma página
//	go run ./cmd/spike -dump -1 -mask testdata/real.pdf  # todas as páginas, dígitos mascarados
package main

import (
	"flag"
	"fmt"
	"math"
	"math/big"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/ledongthuc/pdf"
)

// ===========================================================================
// Stage 1: text objects -> lines

// Line is one line of text inside one BT...ET text object.
type Line struct {
	Page   int
	Obj    int     // text object index within the page
	X0, X1 float64 // page space: pen at the first glyph / after the last glyph
	YTop   float64 // baseline, measured from the top of the page
	Size   float64 // effective font size on the page (absolute, CTM included)
	Font   string  // BaseFont without the subset prefix
	Text   string  // decoded text, emission order
}

func (l Line) Bold() bool { return strings.Contains(strings.ToLower(l.Font), "bold") }

type matrix [3][3]float64

var ident = matrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}

func (x matrix) mul(y matrix) matrix {
	var z matrix
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				z[i][j] += x[i][k] * y[k][j]
			}
		}
	}
	return z
}

func translate(tx, ty float64) matrix { return matrix{{1, 0, 0}, {0, 1, 0}, {tx, ty, 1}} }

func matrixFrom(args []pdf.Value) matrix {
	m := ident
	for i := 0; i < 6; i++ {
		m[i/2][i%2] = args[i].Float64()
	}
	return m
}

// fontInfo is everything the state machine needs to know about a font.
type fontInfo struct {
	res     string // resource name in the page's /Font dictionary
	base    string // BaseFont, subset prefix stripped
	codeLen int    // bytes per character code: 1 simple font, 2 Type0 Identity-H
	enc     pdf.TextEncoding
	width   func(code int, raw string) float64 // glyph width, 1/1000 text space
	unknown int                                // glyphs whose width had to be guessed
}

func loadFont(p pdf.Page, name string) *fontInfo {
	f := p.Font(name)
	fi := &fontInfo{res: name, base: f.BaseFont(), codeLen: 1, enc: f.Encoder()}
	if i := strings.Index(fi.base, "+"); i >= 0 {
		fi.base = fi.base[i+1:]
	}
	if fi.enc == nil {
		fi.enc = rawDecoder{}
	}
	switch {
	case f.V.Key("Subtype").Name() == "Type0":
		fi.codeLen = 2 // Identity-H/V; other CMaps are not handled by this spike
		desc := f.V.Key("DescendantFonts").Index(0)
		dw := 1000.0
		if v := desc.Key("DW"); !v.IsNull() {
			dw = v.Float64()
		}
		w := map[int]float64{} // /W: c [w1 w2 ...]  or  cFirst cLast w
		arr := desc.Key("W")
		for i := 0; i+1 < arr.Len(); {
			c := int(arr.Index(i).Int64())
			if next := arr.Index(i + 1); next.Kind() == pdf.Array {
				for j := 0; j < next.Len(); j++ {
					w[c+j] = next.Index(j).Float64()
				}
				i += 2
			} else {
				for c2, wv := c, arr.Index(i+2).Float64(); c2 <= int(next.Int64()); c2++ {
					w[c2] = wv
				}
				i += 3
			}
		}
		fi.width = func(code int, _ string) float64 {
			if v, ok := w[code]; ok {
				return v
			}
			return dw
		}
	case f.V.Key("Widths").Len() > 0:
		first, widths := f.FirstChar(), f.Widths()
		missing := f.V.Key("FontDescriptor").Key("MissingWidth").Float64()
		fi.width = func(code int, _ string) float64 {
			if i := code - first; i >= 0 && i < len(widths) {
				return widths[i]
			}
			return missing
		}
	default: // standard-14 font without /Widths: built-in AFM metrics
		afm := afmFor(fi.base)
		fi.width = func(_ int, raw string) float64 {
			r := []rune(fi.enc.Decode(raw))
			if afm == nil || len(r) != 1 {
				fi.unknown++
				return 500
			}
			w, ok := afm(r[0])
			if !ok {
				fi.unknown++
			}
			return w
		}
	}
	return fi
}

type rawDecoder struct{}

func (rawDecoder) Decode(raw string) string { return raw }

// gstate holds the parts of the graphics state that matter for text.
type gstate struct {
	ctm                   matrix
	tc, tw, th, tl, trise float64
	tfs                   float64
	font                  *fontInfo
}

// extractStats summarises how well width-based advances agree with the Td
// advances the producer wrote (the real PDF positions every glyph with Td).
type extractStats struct {
	tdCompared, tdOff025, tdOff1 int
	tdOff1Pages                  map[int]int
	unknownWidths                map[string]int
	pageHeight                   map[int]float64
	glyphs                       map[string]map[int]string // "page/resource/font" -> code -> decoded text
	glyphConflicts               int                       // a code decoded two different ways
}

// digitConflicts counts, per page/font, digits that come from more than one
// glyph code: a wrong ToUnicode entry would show up as such a collision (so
// would a font that draws alternate figures, e.g. tabular and proportional).
func (st *extractStats) digitConflicts() (fonts, conflicts int, pages []int) {
	seen := map[int]bool{}
	for key, m := range st.glyphs {
		byDigit := map[string]map[int]bool{}
		for code, s := range m {
			if len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
				if byDigit[s] == nil {
					byDigit[s] = map[int]bool{}
				}
				byDigit[s][code] = true
			}
		}
		if len(byDigit) > 0 {
			fonts++
		}
		for _, codes := range byDigit {
			if len(codes) > 1 {
				conflicts++
				var pn int
				fmt.Sscanf(key, "%d/", &pn)
				if !seen[pn] {
					seen[pn] = true
					pages = append(pages, pn)
				}
			}
		}
	}
	sort.Ints(pages)
	return fonts, conflicts, pages
}

func extract(path string) ([]Line, *extractStats, error) {
	f, r, err := pdf.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	st := &extractStats{tdOff1Pages: map[int]int{}, unknownWidths: map[string]int{}, pageHeight: map[int]float64{},
		glyphs: map[string]map[int]string{}}
	var lines []Line
	for pn := 1; pn <= r.NumPage(); pn++ {
		p := r.Page(pn)
		if p.V.IsNull() {
			continue
		}
		h := pageHeight(p)
		st.pageHeight[pn] = h
		lines = append(lines, extractPage(p, pn, h, st)...)
	}
	return lines, st, nil
}

// pageHeight reads MediaBox, walking Parent for inheritance
// (Page.MediaBox() is commented out in this version of the library).
func pageHeight(p pdf.Page) float64 {
	for v := p.V; !v.IsNull(); v = v.Key("Parent") {
		if mb := v.Key("MediaBox"); mb.Len() == 4 {
			return mb.Index(3).Float64() - mb.Index(1).Float64()
		}
	}
	return 841.89 // A4
}

func extractPage(p pdf.Page, pn int, height float64, st *extractStats) []Line {
	fonts := map[string]*fontInfo{}
	g := gstate{ctm: ident, th: 1}
	var stack []gstate
	var tm, tlm matrix
	var out []Line
	var cur *Line
	obj := -1
	lastWasShow := false

	trm := func() matrix {
		return matrix{{g.tfs * g.th, 0, 0}, {0, g.tfs, 0}, {0, g.trise, 1}}.mul(tm).mul(g.ctm)
	}
	pen := func() (x, y float64) { m := trm(); return m[2][0], m[2][1] }
	closeLine := func() {
		if cur != nil && strings.TrimSpace(cur.Text) != "" {
			out = append(out, *cur)
		}
		cur = nil
	}
	// A new line starts whenever the baseline moves (T*, ', ", Td/TD with
	// ty != 0, or a Tm with a different y).
	baselineMoved := func(force bool) {
		if cur == nil {
			return
		}
		if _, y := pen(); force || math.Abs((height-y)-cur.YTop) > 0.01 {
			closeLine()
		}
	}
	show := func(raw string) {
		if g.font == nil {
			return
		}
		x, y := pen()
		if cur == nil {
			m := trm()
			cur = &Line{Page: pn, Obj: obj, X0: x, X1: x, YTop: height - y,
				Size: math.Hypot(m[1][0], m[1][1]), Font: g.font.base}
		}
		cur.Text += g.font.enc.Decode(raw)
		n := g.font.codeLen
		for i := 0; i+n <= len(raw); i += n {
			code := 0
			for k := 0; k < n; k++ {
				code = code<<8 | int(raw[i+k])
			}
			key := fmt.Sprintf("%d/%s/%s", pn, g.font.res, g.font.base)
			if st.glyphs[key] == nil {
				st.glyphs[key] = map[int]string{}
			}
			if dec := g.font.enc.Decode(raw[i : i+n]); st.glyphs[key][code] == "" {
				st.glyphs[key][code] = dec
			} else if st.glyphs[key][code] != dec {
				st.glyphConflicts++
			}
			tx := g.font.width(code, raw[i:i+n])/1000*g.tfs + g.tc
			if n == 1 && code == 32 {
				tx += g.tw
			}
			tm = translate(tx*g.th, 0).mul(tm)
		}
		x1, _ := pen()
		cur.X1 = math.Max(cur.X1, x1)
		lastWasShow = true
	}

	pdf.Interpret(p.V.Key("Contents"), func(stk *pdf.Stack, op string) {
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		afterShow := lastWasShow
		lastWasShow = false
		switch op {
		case "cm":
			if len(args) == 6 {
				g.ctm = matrixFrom(args).mul(g.ctm)
			}
		case "q":
			stack = append(stack, g)
		case "Q":
			if n := len(stack); n > 0 {
				g, stack = stack[n-1], stack[:n-1]
			}
		case "BT":
			closeLine()
			obj++
			tm, tlm = ident, ident
		case "ET":
			closeLine()
		case "Tf":
			if len(args) == 2 {
				name := args[0].Name()
				if fonts[name] == nil {
					fonts[name] = loadFont(p, name)
				}
				g.font, g.tfs = fonts[name], args[1].Float64()
			}
		case "Tc", "Tw", "Tz", "TL", "Ts":
			if len(args) != 1 {
				return
			}
			v := args[0].Float64()
			switch op {
			case "Tc":
				g.tc = v
			case "Tw":
				g.tw = v
			case "Tz":
				g.th = v / 100
			case "TL":
				g.tl = v
			case "Ts":
				g.trise = v
			}
		case "Tm":
			if len(args) == 6 {
				tm = matrixFrom(args)
				tlm = tm
				baselineMoved(false)
			}
		case "Td", "TD":
			if len(args) != 2 {
				return
			}
			tx, ty := args[0].Float64(), args[1].Float64()
			if op == "TD" {
				g.tl = -ty
			}
			xShow, _ := pen() // where the width-based advance left the pen
			tlm = translate(tx, ty).mul(tlm)
			tm = tlm
			if ty != 0 {
				baselineMoved(true)
			} else if cur != nil && afterShow {
				xTd, _ := pen()
				d := math.Abs(xTd - xShow)
				st.tdCompared++
				if d > 0.25 {
					st.tdOff025++
				}
				if d > 1 {
					st.tdOff1++
					st.tdOff1Pages[pn]++
				}
			}
		case "T*":
			tlm = translate(0, -g.tl).mul(tlm)
			tm = tlm
			baselineMoved(true)
		case "Tj":
			if len(args) == 1 {
				show(args[0].RawString())
			}
		case "'", "\"":
			if op == "\"" && len(args) == 3 {
				g.tw, g.tc = args[0].Float64(), args[1].Float64()
				args = args[2:]
			}
			tlm = translate(0, -g.tl).mul(tlm)
			tm = tlm
			baselineMoved(true)
			if len(args) == 1 {
				show(args[0].RawString())
			}
		case "TJ":
			if len(args) != 1 {
				return
			}
			for i, a := 0, args[0]; i < a.Len(); i++ {
				v := a.Index(i)
				if v.Kind() == pdf.String {
					show(v.RawString())
					continue
				}
				adj := -v.Float64() / 1000
				tm = translate(adj*g.tfs*g.th, 0).mul(tm)
				if adj > 0.2 && cur != nil { // kerning gap wide enough to be a word space
					cur.Text += " "
				}
			}
		}
	})
	closeLine()
	for _, fi := range fonts {
		if fi.unknown > 0 {
			st.unknownWidths[fi.base] += fi.unknown
		}
	}
	return out
}

// AFM widths of the standard-14 Helvetica family, ASCII 32..126.
var helvASCII = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // space../
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0-9
	278, 278, 584, 584, 584, 556, 1015, // :;<=>?@
	667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, // A-M
	722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // N-Z
	278, 278, 278, 469, 556, 333, // [\]^_`
	556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, // a-m
	556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, // n-z
	334, 260, 334, 584, // {|}~
}

var helvBoldASCII = [95]int{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556,
	333, 333, 584, 584, 584, 611, 975,
	722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833,
	722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,
	333, 278, 333, 584, 556, 333,
	556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889,
	611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500,
	389, 280, 389, 584,
}

// afmFor returns a rune -> width function for Helvetica / Helvetica-Bold.
// Latin-1 accented letters take the width of their base letter, except the
// accented lowercase i (278 in both fonts).
func afmFor(base string) func(r rune) (float64, bool) {
	var tab *[95]int
	switch base {
	case "Helvetica":
		tab = &helvASCII
	case "Helvetica-Bold":
		tab = &helvBoldASCII
	default:
		return nil
	}
	baseOf := map[rune]rune{}
	pairs := []rune("ÀAÁAÂAÃAÄAÅAÇCÈEÉEÊEËEÌIÍIÎIÏIÑNÒOÓOÔOÕOÖOÙUÚUÛUÜUÝYàaáaâaãaäaåaçcèeéeêeëeñnòoóoôoõoöoùuúuûuüuýyÿy")
	for i := 0; i+1 < len(pairs); i += 2 {
		baseOf[pairs[i]] = pairs[i+1]
	}
	return func(r rune) (float64, bool) {
		switch r {
		case 'ì', 'í', 'î', 'ï':
			return 278, true
		case '\u00a0':
			r = ' '
		case '°':
			return 400, true
		case 'ª':
			return 370, true
		case 'º':
			return 365, true
		case '–':
			return 556, true
		case '—':
			return 1000, true
		}
		if b, ok := baseOf[r]; ok {
			r = b
		}
		if r >= 32 && r <= 126 {
			return float64(tab[r-32]), true
		}
		return 556, false
	}
}

// ===========================================================================
// Stage 2: lines -> tables

type schema struct {
	key, title string
	labels     []string // expected header labels, normalised, left to right
	totalCol   int      // column whose value the Total row carries
	splitAtivo bool     // first column is "name / TICKER | EXCHANGE"
}

var schemas = []schema{
	{key: "acoes", title: "Ações", labels: []string{"Ação", "Quantidade", "Preço", "Saldo bruto", "Atualização"}, totalCol: 3},
	{key: "fiis", title: "Fundos Imobiliários", labels: []string{"Ação", "Quantidade", "Preço", "Saldo bruto", "Atualização"}, totalCol: 3},
	{key: "etf", title: "ETF", labels: []string{"Ativo Exchange", "Quantidade", "Preço", "Preço Médio", "Custo base", "Saldo", "Atualização"}, totalCol: 5, splitAtivo: true},
}

// Section titles of the "Carteira" pages (spec 001); used only to refuse a
// "continuation" that is really the start of a different table.
var knownTitles = []string{"Ações", "Fundos Imobiliários", "Aluguel de Ações", "ETF", "CDB", "CriptoAtivos", "Conta Corrente de Investimentos", "TESOURO DIRETO"}

func norm(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "<br/>", " ")), " ")
}

type column struct {
	label  string // as printed; stacked label lines joined with one space
	x0, x1 float64
	lines  int
}

// dist is the alignment-aware distance from a line to a column: the best of
// left-edge, right-edge and centre agreement with the header label.
func (c column) dist(l Line) float64 {
	dl := math.Abs(l.X0 - c.x0)
	dr := math.Abs(l.X1 - c.x1)
	dc := math.Abs((l.X0+l.X1)/2 - (c.x0+c.x1)/2)
	return math.Min(dl, math.Min(dr, dc))
}

func pickColumn(cols []column, l Line) int {
	best, bestD := 0, math.Inf(1)
	for i, c := range cols {
		if d := c.dist(l); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// headerBand takes the lines from start on while consecutive baselines are
// closer than 1.5 font sizes, and groups them into columns: lines that are
// stacked (different baselines) and overlap horizontally form one label.
func headerBand(pl []Line, start int) (cols []column, end int) {
	if start >= len(pl) {
		return nil, start
	}
	band := []Line{pl[start]}
	end = start + 1
	for ; end < len(pl); end++ {
		prev := band[len(band)-1]
		if pl[end].YTop-prev.YTop > 1.5*math.Max(prev.Size, pl[end].Size) {
			break
		}
		band = append(band, pl[end])
	}
	parent := make([]int, len(band))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	for i := range band {
		for j := i + 1; j < len(band); j++ {
			a, b := band[i], band[j]
			dy := math.Abs(a.YTop - b.YTop)
			ov := math.Min(a.X1, b.X1) - math.Max(a.X0, b.X0)
			narrow := math.Min(a.X1-a.X0, b.X1-b.X0)
			if dy > 0.3*math.Min(a.Size, b.Size) && dy < 2*math.Max(a.Size, b.Size) && ov >= 0.5*narrow {
				parent[find(i)] = find(j)
			}
		}
	}
	groups := map[int][]Line{}
	for i, l := range band {
		groups[find(i)] = append(groups[find(i)], l)
	}
	for _, g := range groups {
		sort.SliceStable(g, func(i, j int) bool { return g[i].YTop < g[j].YTop })
		c := column{x0: g[0].X0, x1: g[0].X1, lines: len(g)}
		var parts []string
		for _, l := range g {
			parts = append(parts, strings.TrimSpace(l.Text))
			c.x0, c.x1 = math.Min(c.x0, l.X0), math.Max(c.x1, l.X1)
		}
		c.label = strings.Join(parts, " ")
		cols = append(cols, c)
	}
	sort.Slice(cols, func(i, j int) bool { return cols[i].x0+cols[i].x1 < cols[j].x0+cols[j].x1 })
	return cols, end
}

func labelsMatch(cols []column, want []string) bool {
	if len(cols) != len(want) {
		return false
	}
	for i, c := range cols {
		if norm(c.label) != want[i] {
			return false
		}
	}
	return true
}

func labelsOf(cols []column) []string {
	var s []string
	for _, c := range cols {
		s = append(s, c.label)
	}
	return s
}

type row struct {
	page   int
	anchor []Line   // first-column lines
	cells  [][]Line // per column (cells[0] unused: see anchor)
	total  bool
}

func (r *row) band() (top, bottom float64) {
	f, l := r.anchor[0], r.anchor[len(r.anchor)-1]
	return f.YTop - f.Size, l.YTop + 0.3*l.Size
}

// attaches reports whether first-column line l continues the cell whose last
// line is prev: same text object (fixture), or left-aligned and less than
// 1.35 font sizes below it (real PDF: one text object per line).
func attaches(prev, l Line) bool {
	if prev.Page != l.Page {
		return false
	}
	if prev.Obj == l.Obj {
		return true
	}
	dy := l.YTop - prev.YTop
	return dy > 0 && dy <= 1.35*prev.Size && math.Abs(l.X0-prev.X0) <= 1
}

type tableResult struct {
	out      *tableOut
	cols     []column
	rows     []*row // data rows (Total excluded)
	totalRow *row
	notes    []string
	problems []string
}

// Messages never quote cell text unmasked, so notes are safe to share.
func (t *tableResult) notef(f string, a ...any) { t.notes = append(t.notes, fmt.Sprintf(f, a...)) }
func (t *tableResult) problemf(f string, a ...any) {
	t.problems = append(t.problems, fmt.Sprintf(f, a...))
}

// collectRows reads table rows from pl[start:]. It returns true when the
// table ended on this page (Total row seen, or the next section began).
func (t *tableResult) collectRows(pl []Line, start int) (ended bool) {
	cols := t.cols
	var rows []*row
	var pending []Line
	var cur, totalRow *row
	for i := start; i < len(pl); i++ {
		l := pl[i]
		if totalRow != nil {
			if top, bottom := totalRow.band(); l.YTop < top || l.YTop > bottom {
				break // first line past the Total row
			}
		}
		if pickColumn(cols, l) != 0 {
			pending = append(pending, l)
			continue
		}
		if cur != nil && totalRow == nil && attaches(cur.anchor[len(cur.anchor)-1], l) {
			cur.anchor = append(cur.anchor, l)
			continue
		}
		if totalRow != nil {
			break
		}
		if l.Bold() && norm(l.Text) != "Total" {
			t.notef("p%d: table ends at bold first-column line %q (next section)", l.Page, maskDigits(l.Text))
			ended = true
			break
		}
		cur = &row{page: l.Page, anchor: []Line{l}, cells: make([][]Line, len(cols))}
		if norm(l.Text) == "Total" {
			cur.total, totalRow, ended = true, cur, true
		}
		rows = append(rows, cur)
	}
	// Every other line goes to the row whose first-column band is nearest.
	for _, l := range pending {
		best, bestD := -1, math.Inf(1)
		for k, r := range rows {
			top, bottom := r.band()
			d := math.Max(0, math.Max(top-(l.YTop+0.2*l.Size), (l.YTop-0.75*l.Size)-bottom))
			if d < bestD {
				best, bestD = k, d
			}
		}
		if best < 0 || bestD > l.Size {
			t.problemf("p%d: line %q at yTop %.2f belongs to no row", l.Page, maskDigits(l.Text), l.YTop)
			continue
		}
		c := pickColumn(cols, l)
		rows[best].cells[c] = append(rows[best].cells[c], l)
	}
	for _, r := range rows {
		if r.total {
			t.totalRow = r
		} else {
			t.rows = append(t.rows, r)
		}
	}
	return ended
}

func buildTable(pages map[int][]Line, nPages int, sc schema) *tableResult {
	t := &tableResult{}
	for p := 1; p <= nPages && t.out == nil; p++ {
		pl := pages[p]
		for i, l := range pl {
			if !l.Bold() || norm(l.Text) != sc.title {
				continue
			}
			cols, end := headerBand(pl, i+1)
			if !labelsMatch(cols, sc.labels) {
				t.notef("p%d: bold %q is not followed by the %s header (got %q)", p, sc.title, sc.key, labelsOf(cols))
				continue
			}
			t.cols = cols
			t.out = &tableOut{Page: p, Header: labelsOf(cols)}
			ended := t.collectRows(pl, end)
			for q := p + 1; !ended && q <= nPages; q++ {
				start, ok := continuationStart(pages[q], sc)
				if !ok {
					t.problemf("table reached the bottom of p%d without a Total row and p%d has no repeated header", q-1, q)
					break
				}
				t.notef("continues on p%d after a repeated header", q)
				ended = t.collectRows(pages[q], start)
			}
			break
		}
	}
	if t.out == nil {
		t.problemf("section title %q followed by the expected header was not found", sc.title)
		return t
	}
	t.finish(sc)
	return t
}

// continuationStart finds a repeated header on a following page; it refuses
// one introduced by the title of a different table.
func continuationStart(pl []Line, sc schema) (int, bool) {
	for i := range pl {
		cols, end := headerBand(pl, i)
		if !labelsMatch(cols, sc.labels) {
			continue
		}
		for k := i - 1; k >= 0; k-- {
			if !pl[k].Bold() {
				continue
			}
			title := norm(pl[k].Text)
			for _, kt := range knownTitles {
				if strings.HasPrefix(title, kt) && title != sc.title {
					return 0, false
				}
			}
			break
		}
		return end, true
	}
	return 0, false
}

func joinText(ls []Line) string {
	sort.SliceStable(ls, func(i, j int) bool {
		if ls[i].YTop != ls[j].YTop {
			return ls[i].YTop < ls[j].YTop
		}
		return ls[i].X0 < ls[j].X0
	})
	var parts []string
	for _, l := range ls {
		parts = append(parts, strings.TrimSpace(l.Text))
	}
	return strings.Join(parts, " ")
}

func strp(s string) *string { return &s }

// finish turns rows into output cells and records layout observations.
func (t *tableResult) finish(sc schema) {
	cols := t.cols
	emptyCells, multiLineCells := 0, 0
	notPtBR := map[string][]string{} // numeric column -> masked shapes of odd cells
	for _, r := range t.rows {
		var cells []*string
		if sc.splitAtivo {
			nome, ticker, exchange, ok := splitAtivo(r.anchor)
			if !ok {
				t.problemf("p%d: first-column cell %q has no 'TICKER | EXCHANGE' line", r.page, maskDigits(joinText(r.anchor)))
			}
			cells = append(cells, strp(nome), strp(ticker), strp(exchange))
		} else {
			cells = append(cells, strp(joinText(r.anchor)))
		}
		for c := 1; c < len(cols); c++ {
			if len(r.cells[c]) == 0 {
				emptyCells++
			}
			if len(r.cells[c]) > 1 {
				multiLineCells++
			}
			text := joinText(r.cells[c])
			if c < len(cols)-1 && !ptBRNum.MatchString(text) { // all but the first and the date column are numbers
				notPtBR[cols[c].label] = append(notPtBR[cols[c].label], maskDigits(text))
			}
			cells = append(cells, strp(text))
		}
		t.out.Rows = append(t.out.Rows, cells)
	}
	for _, c := range cols { // column order keeps the notes deterministic
		if shapes := notPtBR[c.label]; len(shapes) > 0 {
			t.notef("%d of %d %q cells are not pt-BR numbers (shapes %q); kept exactly as printed", len(shapes), len(t.rows), c.label, shapes)
		}
	}
	if sc.splitAtivo && len(cols) > 0 && norm(cols[0].label) == "Ativo Exchange" {
		t.notef("the first column is ONE column whose header reads 'Ativo' over 'Exchange' (spec.md lists 'Ativo · Exchange' as two); nome/ticker/exchange come from its two-line cell: name lines at the normal size, 'TICKER | EXCHANGE' at a smaller size")
	}
	if emptyCells > 0 {
		t.problemf("%d empty cells in data rows (written as \"\")", emptyCells)
	}
	if multiLineCells > 0 {
		t.problemf("%d non-first-column cells span several lines (joined with a space)", multiLineCells)
	}
	if t.totalRow == nil {
		t.problemf("no Total row found")
	} else {
		for c := 1; c < len(cols); c++ {
			if c != sc.totalCol && len(t.totalRow.cells[c]) > 0 {
				t.problemf("Total row has text in column %q too", cols[c].label)
			}
		}
		if len(t.totalRow.cells[sc.totalCol]) == 0 {
			t.problemf("Total row has no value in column %q", cols[sc.totalCol].label)
		} else {
			t.out.Total = strp(joinText(t.totalRow.cells[sc.totalCol]))
		}
	}
	t.layoutNotes(sc)
}

// splitAtivo splits the ETF first-column cell: normal-size lines are the
// (possibly wrapped) name, the smaller line is "TICKER | EXCHANGE".
func splitAtivo(ls []Line) (nome, ticker, exchange string, ok bool) {
	maxSize := 0.0
	for _, l := range ls {
		maxSize = math.Max(maxSize, l.Size)
	}
	var name, small []Line
	for _, l := range ls {
		if l.Size < maxSize-0.5 {
			small = append(small, l)
		} else {
			name = append(name, l)
		}
	}
	nome = joinText(name)
	tk, ex, found := strings.Cut(joinText(small), "|")
	return nome, strings.TrimSpace(tk), strings.TrimSpace(ex), found && len(small) > 0
}

// layoutNotes records, per column, whether the lines assigned to it share
// one alignment edge (left, right or centre, within 0.6pt) and how far that
// edge sits from the header label's: a value put in the wrong column breaks
// that consistency. It also records a few facts about how cells were emitted.
func (t *tableResult) layoutNotes(sc schema) {
	edge := map[string]func(x0, x1 float64) float64{
		"left":   func(x0, _ float64) float64 { return x0 },
		"right":  func(_, x1 float64) float64 { return x1 },
		"center": func(x0, x1 float64) float64 { return (x0 + x1) / 2 },
	}
	var parts []string
	for c, col := range t.cols {
		var ls []Line
		for _, r := range append(append([]*row{}, t.rows...), t.totalRow) {
			switch {
			case r == nil || (r.total && c == 0):
			case c == 0:
				ls = append(ls, r.anchor...)
			default:
				ls = append(ls, r.cells[c]...)
			}
		}
		if len(ls) == 0 {
			continue
		}
		best, bestOff := "", math.Inf(1)
		for _, mode := range []string{"left", "right", "center"} {
			f := edge[mode]
			var xs []float64
			for _, l := range ls {
				xs = append(xs, f(l.X0, l.X1))
			}
			sort.Float64s(xs)
			if xs[len(xs)-1]-xs[0] > 0.6 {
				continue // this edge is not shared by every line
			}
			off := xs[len(xs)/2] - f(col.x0, col.x1)
			if math.Abs(off) < 0.005 {
				off = 0 // print +0.00, not -0.00
			}
			if math.Abs(off) < math.Abs(bestOff) {
				best, bestOff = mode, off
			}
		}
		if best == "" {
			parts = append(parts, fmt.Sprintf("%s=INCONSISTENT (%d lines)", col.label, len(ls)))
			t.problemf("column %q: its %d lines share no alignment edge", col.label, len(ls))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s %d/%d (header %+.2fpt)", col.label, best, len(ls), len(ls), bestOff))
		if c > 0 && math.Abs(bestOff) > 3 {
			t.problemf("column %q: values are %+.2fpt off the header label", col.label, bestOff)
		}
	}
	t.notef("column alignment (data lines incl. Total, shared edge, offset from header label): %s", strings.Join(parts, "; "))

	var stacked []string
	for _, c := range t.cols {
		if c.lines > 1 {
			stacked = append(stacked, c.label)
		}
		if strings.Contains(c.label, "<br/>") {
			t.notef("header label %q is printed with literal <br/> markup", c.label)
		}
	}
	if len(stacked) > 0 {
		t.notef("two-line header labels joined with a space: %q", stacked)
	}
	maxLines, multiObj := 0, 0
	for _, r := range t.rows {
		maxLines = max(maxLines, len(r.anchor))
		if len(r.anchor) > 1 && r.anchor[0].Obj != r.anchor[len(r.anchor)-1].Obj {
			multiObj++
		}
	}
	if maxLines > 1 {
		how := "one text object per cell (lines split at T*)"
		if multiObj > 0 {
			how = "one text object per line"
		}
		t.notef("first-column cells have up to %d lines; %s", maxLines, how)
	}
	if sc.splitAtivo {
		wrapped := 0
		for _, r := range t.rows {
			normal := 0
			for _, l := range r.anchor {
				if l.Size >= r.anchor[0].Size-0.5 {
					normal++
				}
			}
			if normal > 1 {
				wrapped++
			}
		}
		t.notef("%d of %d ETF names wrap over several lines (joined with a space)", wrapped, len(t.rows))
	}
}

// ===========================================================================
// Output

type tableOut struct {
	Page   int         `json:"page"`
	Header []string    `json:"header"`
	Rows   [][]*string `json:"rows"`
	Total  *string     `json:"total"`
}

type outTables struct {
	Acoes *tableOut `json:"acoes"`
	Fiis  *tableOut `json:"fiis"`
	ETF   *tableOut `json:"etf"`
}

type output struct {
	PDF    string    `json:"pdf"`
	Tables outTables `json:"tables"`
	Notes  []string  `json:"notes"`
}

func run(path string) (*output, map[int][]Line, error) {
	lines, st, err := extract(path)
	if err != nil {
		return nil, nil, err
	}
	pages := map[int][]Line{}
	nPages := 0
	for _, l := range lines {
		pages[l.Page] = append(pages[l.Page], l)
		nPages = max(nPages, l.Page)
	}
	for _, pl := range pages { // visual order; the content stream order differs
		sort.SliceStable(pl, func(i, j int) bool {
			if math.Abs(pl[i].YTop-pl[j].YTop) > 0.01 {
				return pl[i].YTop < pl[j].YTop
			}
			return pl[i].X0 < pl[j].X0
		})
	}
	out := &output{PDF: path}
	for _, sc := range schemas {
		t := buildTable(pages, nPages, sc)
		switch sc.key {
		case "acoes":
			out.Tables.Acoes = t.out
		case "fiis":
			out.Tables.Fiis = t.out
		case "etf":
			out.Tables.ETF = t.out
		}
		for _, n := range t.notes {
			out.Notes = append(out.Notes, sc.key+": "+n)
		}
		for _, p := range t.problems {
			out.Notes = append(out.Notes, sc.key+": PROBLEM: "+p)
		}
	}
	objs := map[[2]int]int{}
	for _, l := range lines {
		objs[[2]int{l.Page, l.Obj}]++
	}
	multi := 0
	for _, n := range objs {
		if n > 1 {
			multi++
		}
	}
	out.Notes = append(out.Notes,
		fmt.Sprintf("extraction: %d lines from %d text objects; %d text objects hold more than one line", len(lines), len(objs), multi),
		fmt.Sprintf("extraction: %d Td advances compared with width-based advances: %d differ by > 0.25pt, %d by > 1pt (pages %v)", st.tdCompared, st.tdOff025, st.tdOff1, sortedKeys(st.tdOff1Pages)),
	)
	fonts, dc, dcPages := st.digitConflicts()
	out.Notes = append(out.Notes, fmt.Sprintf("extraction: glyph decoding: %d codes decoded two ways; across %d page/font pairs that print digits, %d digit(s) come from two glyph codes (alternate figure glyphs mapped to the same Unicode digit) on pages %v", st.glyphConflicts, fonts, dc, dcPages))
	if len(st.unknownWidths) > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf("extraction: glyphs with guessed width per font: %v", st.unknownWidths))
	}
	return out, pages, nil
}

func sortedKeys(m map[int]int) []int {
	var ks []int
	for k := range m {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	return ks
}

// ===========================================================================
// Self-check against the exit criteria (prints counts and booleans only)

var (
	ptBRNum = regexp.MustCompile(`^-?\d{1,3}(\.\d{3})*(,\d+)?$`)
	shortDt = regexp.MustCompile(`^\d{2}/\d{2}/\d{2}$`)
	b3Tick  = regexp.MustCompile(`^[A-Z]{4}\d{1,2}[A-Z]?$`)
	usTick  = regexp.MustCompile(`^[A-Z][A-Z.]{0,5}$`)
)

func parsePtBR(s string) (*big.Rat, bool) {
	if !ptBRNum.MatchString(s) {
		return nil, false
	}
	return new(big.Rat).SetString(strings.Replace(strings.ReplaceAll(s, ".", ""), ",", ".", 1))
}

func val(p *string) string {
	if p == nil {
		return "<null>"
	}
	return *p
}

// checker prints each verdict and keeps the FAIL and info lines, which are
// printed as a summary (they carry counts and cents, never values).
type checker struct {
	fails int
	notes []string
}

func (c *checker) check(ok bool, f string, a ...any) {
	mark := "ok  "
	if !ok {
		mark = "FAIL"
		c.fails++
		c.notes = append(c.notes, "self-check FAIL: "+fmt.Sprintf(f, a...))
	}
	fmt.Printf("  [%s] %s\n", mark, fmt.Sprintf(f, a...))
}

func (c *checker) info(f string, a ...any) {
	c.notes = append(c.notes, "self-check info: "+fmt.Sprintf(f, a...))
	fmt.Printf("  [info] %s\n", fmt.Sprintf(f, a...))
}

func checkTables(o *output, pages map[int][]Line) *checker {
	c := &checker{}
	tabs := map[string]*tableOut{"acoes": o.Tables.Acoes, "fiis": o.Tables.Fiis, "etf": o.Tables.ETF}
	for _, k := range []string{"acoes", "fiis", "etf"} {
		t := tabs[k]
		if t == nil {
			c.check(false, "%s: table found", k)
			continue
		}
		width, saldoIdx, numIdx, dateIdx, saldoName := 5, 3, []int{1, 2, 3}, 4, "Saldo bruto"
		if k == "etf" {
			width, saldoIdx, numIdx, dateIdx, saldoName = 9, 7, []int{3, 4, 5, 6, 7}, 8, "Saldo"
		}
		c.check(len(t.Rows) > 0, "%s: page %d, %d rows, header %d labels", k, t.Page, len(t.Rows), len(t.Header))
		sum, badNum, badDate, badTick, badShape, qp := new(big.Rat), 0, 0, 0, 0, 0
		maxDev := new(big.Rat) // max |Quantidade x Preço - Saldo| / Saldo
		for _, r := range t.Rows {
			if len(r) != width {
				badShape++
				continue
			}
			for _, i := range numIdx {
				if _, ok := parsePtBR(val(r[i])); !ok {
					badNum++
				}
			}
			if v, ok := parsePtBR(val(r[saldoIdx])); ok {
				sum.Add(sum, v)
			}
			if !shortDt.MatchString(val(r[dateIdx])) {
				badDate++
			}
			if k == "etf" {
				if !usTick.MatchString(val(r[1])) || val(r[2]) == "" || val(r[0]) == "" {
					badTick++
				}
			} else if !b3Tick.MatchString(val(r[0])) {
				badTick++
			}
			// Informational: Quantidade x Preço against the balance.
			q, ok1 := parsePtBR(val(r[numIdx[0]]))
			p, ok2 := parsePtBR(val(r[numIdx[1]]))
			s, ok3 := parsePtBR(val(r[saldoIdx]))
			if ok1 && ok2 && ok3 && s.Sign() != 0 {
				diff := new(big.Rat).Sub(new(big.Rat).Mul(q, p), s)
				diff.Abs(diff)
				tol := new(big.Rat).Add(new(big.Rat).Mul(q, big.NewRat(1, 200)), big.NewRat(1, 100))
				if diff.Cmp(tol) <= 0 {
					qp++
				}
				if dev := new(big.Rat).Quo(diff, s); dev.Cmp(maxDev) > 0 {
					maxDev = dev
				}
			}
		}
		c.check(badShape == 0, "%s: every row has %d cells (%d bad)", k, width, badShape)
		c.check(badNum == 0, "%s: every numeric cell is a pt-BR decimal (%d bad)", k, badNum)
		c.check(badDate == 0, "%s: every Atualização cell is dd/mm/yy (%d bad)", k, badDate)
		c.check(badTick == 0, "%s: every ticker/name cell has the expected shape (%d bad)", k, badTick)
		total, ok := parsePtBR(val(t.Total))
		c.check(ok, "%s: printed Total present and is a pt-BR decimal", k)
		if ok {
			diff := new(big.Rat).Sub(sum, total)
			abs := new(big.Rat).Abs(diff)
			c.check(abs.Cmp(big.NewRat(5, 100)) <= 0, "%s: sum of %s over %d rows matches the printed Total within R$ 0,05 (specs/000-overview): sum - Total = %s cents",
				k, saldoName, len(t.Rows), new(big.Rat).Mul(diff, big.NewRat(100, 1)).FloatString(0))
		}
		c.info("%s: Quantidade x Preço vs %s: %d/%d rows equal within price rounding; max deviation %s%%",
			k, saldoName, qp, len(t.Rows), new(big.Rat).Mul(maxDev, big.NewRat(100, 1)).FloatString(3))
	}
	if o.Tables.ETF != nil {
		crossCheckETF(c, pages, o.Tables.ETF)
	}
	return c
}

// crossCheckETF compares the ETF table with figures printed elsewhere in the
// report: the "Internacional" market row and invariant H6 of
// specs/000-overview (Σ ETF + international current account = institution
// "BTG Internacional Investimentos"). Prints differences in cents only.
func crossCheckETF(c *checker, pages map[int][]Line, t *tableOut) {
	total, ok := parsePtBR(val(t.Total))
	if !ok {
		return
	}
	sum := new(big.Rat)
	for _, r := range t.Rows {
		if v, ok := parsePtBR(val(r[7])); ok {
			sum.Add(sum, v)
		}
	}
	cents := func(a, b *big.Rat) string {
		d := new(big.Rat).Sub(a, b)
		return d.Mul(d, big.NewRat(100, 1)).FloatString(0)
	}
	if market, ok := valueBeside(pages, "Internacional"); ok {
		c.info("etf vs market row 'Internacional': printed Total - market = %s cents; sum of rows - market = %s cents",
			cents(total, market), cents(sum, market))
	} else {
		c.info("etf: market row 'Internacional' not found")
	}
	inst, ok1 := valueBeside(pages, "BTG Internacional Investimentos")
	cc, ok2 := intlCash(pages)
	if ok1 && ok2 {
		c.info("etf H6: (printed Total + CC internacional) - institution = %s cents; (sum of rows + CC) - institution = %s cents",
			cents(new(big.Rat).Add(total, cc), inst), cents(new(big.Rat).Add(sum, cc), inst))
	} else {
		c.info("etf H6: institution value found=%v, international cash found=%v", ok1, ok2)
	}
}

func pageNumbers(pages map[int][]Line) []int {
	var ps []int
	for p := range pages {
		ps = append(ps, p)
	}
	sort.Ints(ps)
	return ps
}

// valueBeside finds the first non-bold line whose text is label and returns
// the rightmost pt-BR number printed on the same baseline.
func valueBeside(pages map[int][]Line, label string) (*big.Rat, bool) {
	for _, p := range pageNumbers(pages) {
		for _, l := range pages[p] {
			if l.Bold() || norm(l.Text) != label {
				continue
			}
			var best *big.Rat
			bestX := math.Inf(-1)
			for _, m := range pages[p] {
				v, ok := parsePtBR(strings.TrimSpace(m.Text))
				if ok && math.Abs(m.YTop-l.YTop) < 1 && m.X0 > l.X1 && m.X1 > bestX {
					best, bestX = v, m.X1
				}
			}
			if best != nil {
				return best, true
			}
		}
	}
	return nil, false
}

// intlCash reads the Saldo of "Conta Corrente de Investimentos" on the page
// whose subtitle is "Internacional".
func intlCash(pages map[int][]Line) (*big.Rat, bool) {
	for _, p := range pageNumbers(pages) {
		pl := pages[p]
		intl, title := false, -1
		for i, l := range pl {
			if !l.Bold() && norm(l.Text) == "Internacional" && l.YTop < 100 {
				intl = true
			}
			if intl && l.Bold() && norm(l.Text) == "Conta Corrente de Investimentos" {
				title = i
				break
			}
		}
		if title < 0 {
			continue
		}
		for i := title + 1; i < len(pl); i++ {
			if !pl[i].Bold() || norm(pl[i].Text) != "Saldo" {
				continue
			}
			for _, m := range pl[i+1:] {
				if v, ok := parsePtBR(strings.TrimSpace(m.Text)); ok && math.Abs(m.X1-pl[i].X1) < 1 {
					return v, true
				}
			}
		}
	}
	return nil, false
}

// ===========================================================================

func main() {
	dump := flag.Int("dump", 0, "imprime os fragmentos (x0, x1, yTop, tamanho, fonte, texto) da página N e sai; -1 = todas")
	mask := flag.Bool("mask", false, "com -dump: troca dígitos por 9")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "uso: spike [-dump N] [-mask] arquivo.pdf")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	path := flag.Arg(0)

	if *dump != 0 {
		lines, st, err := extract(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, l := range lines {
			if *dump > 0 && l.Page != *dump {
				continue
			}
			t := l.Text
			if *mask {
				t = maskDigits(t)
			}
			fmt.Printf("p%-2d h=%.2f o%-3d x0=%7.2f x1=%7.2f yTop=%7.2f sz=%5.2f %-18s %q\n",
				l.Page, st.pageHeight[l.Page], l.Obj, l.X0, l.X1, l.YTop, l.Size, l.Font, t)
		}
		return
	}

	o, pages, err := run(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("==", path)
	for _, tb := range []struct {
		name string
		t    *tableOut
	}{{"Ações", o.Tables.Acoes}, {"Fundos Imobiliários", o.Tables.Fiis}, {"ETF", o.Tables.ETF}} {
		if tb.t == nil {
			fmt.Printf("\n%s: não encontrada\n", tb.name)
			continue
		}
		fmt.Printf("\n%s — página %d, %d linhas\n  %s\n", tb.name, tb.t.Page, len(tb.t.Rows), strings.Join(tb.t.Header, " | "))
		for _, r := range tb.t.Rows {
			cells := make([]string, len(r))
			for i, c := range r {
				cells[i] = val(c)
			}
			fmt.Printf("  %s\n", strings.Join(cells, " | "))
		}
		fmt.Printf("  Total: %s\n", val(tb.t.Total))
	}
	fmt.Println("\nnotas:")
	fails := 0
	for _, n := range o.Notes {
		if strings.Contains(n, "PROBLEM") {
			fails++
			fmt.Printf("  [FAIL] %s\n", n)
		} else {
			fmt.Printf("  - %s\n", n)
		}
	}
	fmt.Println("\nautoverificação:")
	c := checkTables(o, pages)
	fails += c.fails
	if fails > 0 {
		fmt.Printf("\n%d verificação(ões) falharam\n", fails)
		os.Exit(1)
	}
	fmt.Println("\ntodas as verificações passam")
}

func maskDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return '9'
		}
		return r
	}, s)
}
