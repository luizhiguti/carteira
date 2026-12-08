package auvp360

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/ledongthuc/pdf"
)

// Fragment é uma linha de texto de um text object (BT…ET) do PDF, em
// coordenadas de página com Y medido do topo.
//
// A unidade é o text object, não o glifo: nos dois geradores conhecidos cada
// linha de célula é um text object próprio (ADR 0005). X1 vem da largura real
// dos glifos, então a borda direita de colunas alinhadas à direita é exata.
type Fragment struct {
	Page   int     // a partir de 1
	Obj    int     // índice do text object na página; linhas de uma mesma célula multi-linha podem compartilhá-lo
	X0, X1 float64 // início do primeiro glifo e fim do último
	YTop   float64 // baseline, medida do topo da página
	Size   float64 // tamanho efetivo da fonte na página, em pontos
	Font   string  // BaseFont sem o prefixo de subset ("ABCDEF+")
	Text   string  // texto decodificado, em ordem de emissão
}

// Bold informa se a fonte é negrito. Títulos de seção e cabeçalhos são.
func (f Fragment) Bold() bool { return strings.Contains(strings.ToLower(f.Font), "bold") }

// extractFragments lê os bytes de um PDF e devolve seus fragmentos, ordenados
// por página, yTop e X.
//
// Não usa pdf.Page.Content(): ela devolve largura zero para todo glifo nos
// PDFs do Visão 360° (só lê /Widths, ausente tanto na Helvetica standard-14
// da fixture quanto nas fontes Type0 do relatório real). Aqui a máquina de
// estado de texto é reimplementada sobre pdf.Interpret com larguras reais.
func extractFragments(b []byte) ([]Fragment, error) {
	if len(b) == 0 {
		return nil, errors.New("extrair fragmentos: PDF vazio")
	}
	var out []Fragment
	err := recovering(func() error {
		r, err := pdf.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return err
		}
		for n := 1; n <= r.NumPage(); n++ {
			p := r.Page(n)
			if p.V.IsNull() {
				return fmt.Errorf("página %d ausente", n)
			}
			fs, err := pageFragments(p, n)
			if err != nil {
				return fmt.Errorf("página %d: %w", n, err)
			}
			out = append(out, fs...)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("extrair fragmentos: %w", err)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Page != b.Page {
			return a.Page < b.Page
		}
		if math.Abs(a.YTop-b.YTop) > 0.01 {
			return a.YTop < b.YTop
		}
		return a.X0 < b.X0
	})
	return out, nil
}

// recovering transforma pânico da biblioteca de PDF (ela usa panic para
// conteúdo malformado) em erro: um PDF ruim falha o import, não o processo.
func recovering(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("PDF malformado: %v", r)
		}
	}()
	return fn()
}

// matrix segue a convenção do PDF: ponto [x y 1] multiplicado à esquerda.
type matrix [3][3]float64

var identity = matrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}

func (a matrix) mul(b matrix) matrix {
	var c matrix
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				c[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return c
}

func translate(tx, ty float64) matrix { return matrix{{1, 0, 0}, {0, 1, 0}, {tx, ty, 1}} }

func matrixOf(args []pdf.Value) matrix {
	return matrix{
		{args[0].Float64(), args[1].Float64(), 0},
		{args[2].Float64(), args[3].Float64(), 0},
		{args[4].Float64(), args[5].Float64(), 1},
	}
}

// textState é a parte do estado gráfico que afeta texto (salva por q/Q).
type textState struct {
	ctm                         matrix
	font                        *fontInfo
	size, tc, tw, th, tl, trise float64
}

func pageFragments(p pdf.Page, page int) ([]Fragment, error) {
	height, err := pageHeight(p)
	if err != nil {
		return nil, err
	}
	fonts := map[string]*fontInfo{}
	st := textState{ctm: identity, th: 1}
	var (
		stack    []textState
		tm, tlm  matrix
		obj      int
		cur      *Fragment
		curY     float64
		out      []Fragment
		firstErr error
	)
	fail := func(format string, a ...any) {
		if firstErr == nil {
			firstErr = fmt.Errorf(format, a...)
		}
	}
	flush := func() {
		if cur != nil && cur.Text != "" {
			out = append(out, *cur)
		}
		cur = nil
	}
	// origin devolve a posição na página do ponto inicial da matriz de texto.
	origin := func() (x, y float64) {
		m := matrix{{st.size * st.th, 0, 0}, {0, st.size, 0}, {0, st.trise, 1}}.mul(tm).mul(st.ctm)
		return m[2][0], m[2][1]
	}
	show := func(raw string) {
		if st.font == nil {
			fail("texto sem fonte definida (Tf)")
			return
		}
		glyphs, err := st.font.glyphs(raw)
		if err != nil {
			fail("fonte %s: %w", st.font.name, err)
			return
		}
		m := tm.mul(st.ctm)
		size := st.size * math.Hypot(m[1][0], m[1][1])
		for _, g := range glyphs {
			x, y := origin()
			tx := g.width/1000*st.size + st.tc
			if g.space {
				tx += st.tw
			}
			tm = translate(tx*st.th, 0).mul(tm)
			if g.text == "" {
				continue
			}
			end, _ := origin()
			if cur == nil || math.Abs(y-curY) > 0.01 || x < cur.X1-0.5*size {
				flush()
				cur = &Fragment{Page: page, Obj: obj, X0: x, X1: x, YTop: height - y, Size: size, Font: st.font.name}
				curY = y
			}
			cur.Text += g.text
			cur.X1 = math.Max(cur.X1, end)
		}
	}

	pdf.Interpret(p.V.Key("Contents"), func(stk *pdf.Stack, op string) {
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		if firstErr != nil {
			return
		}
		need := map[string]int{"cm": 6, "Tm": 6, "Td": 2, "TD": 2, "Tf": 2, "Tc": 1, "Tw": 1, "Tz": 1, "TL": 1, "Ts": 1, "Tj": 1, "TJ": 1, "'": 1, "\"": 3}
		if n, ok := need[op]; ok && len(args) != n {
			fail("operador %s com %d operandos, quer %d", op, len(args), n)
			return
		}
		switch op {
		case "q":
			stack = append(stack, st)
		case "Q":
			if len(stack) == 0 {
				fail("Q sem q correspondente")
				return
			}
			st, stack = stack[len(stack)-1], stack[:len(stack)-1]
		case "cm":
			st.ctm = matrixOf(args).mul(st.ctm)
		case "BT":
			tm, tlm = identity, identity
			obj++
		case "ET":
			flush()
		case "Tf":
			name := args[0].Name()
			f, ok := fonts[name]
			if !ok {
				var err error
				if f, err = loadFont(p, name); err != nil {
					fail("fonte %s: %w", name, err)
					return
				}
				fonts[name] = f
			}
			st.font, st.size = f, args[1].Float64()
		case "Tc":
			st.tc = args[0].Float64()
		case "Tw":
			st.tw = args[0].Float64()
		case "Tz":
			st.th = args[0].Float64() / 100
		case "TL":
			st.tl = args[0].Float64()
		case "Ts":
			st.trise = args[0].Float64()
		case "TD":
			st.tl = -args[1].Float64()
			fallthrough
		case "Td":
			tlm = translate(args[0].Float64(), args[1].Float64()).mul(tlm)
			tm = tlm
		case "Tm":
			tm = matrixOf(args)
			tlm = tm
		case "T*":
			tlm = translate(0, -st.tl).mul(tlm)
			tm = tlm
		case "Tj":
			show(args[0].RawString())
		case "\"":
			st.tw, st.tc = args[0].Float64(), args[1].Float64()
			args = args[2:]
			fallthrough
		case "'":
			tlm = translate(0, -st.tl).mul(tlm)
			tm = tlm
			show(args[0].RawString())
		case "TJ":
			a := args[0]
			for i := 0; i < a.Len(); i++ {
				switch v := a.Index(i); v.Kind() {
				case pdf.String:
					show(v.RawString())
				case pdf.Integer, pdf.Real:
					tm = translate(-v.Float64()/1000*st.size*st.th, 0).mul(tm)
				}
			}
		}
	})
	if firstErr != nil {
		return nil, firstErr
	}
	flush()
	return out, nil
}

func pageHeight(p pdf.Page) (float64, error) {
	// Page.MediaBox() está comentado na versão fixada da biblioteca.
	for v := p.V; !v.IsNull(); v = v.Key("Parent") {
		if mb := v.Key("MediaBox"); mb.Len() == 4 {
			return mb.Index(3).Float64() - mb.Index(1).Float64(), nil
		}
	}
	return 0, errors.New("página sem MediaBox")
}

// fontInfo decodifica e mede os glifos de uma fonte.
type fontInfo struct {
	name    string
	twoByte bool // Type0 Identity-H: código de 2 bytes
	enc     pdf.TextEncoding
	width   func(code int, text string) (float64, error) // em 1/1000 de em
}

type glyph struct {
	text  string
	width float64
	space bool // código 32 de byte único: recebe o Tw
}

func (f *fontInfo) glyphs(raw string) ([]glyph, error) {
	step := 1
	if f.twoByte {
		step = 2
		if len(raw)%2 != 0 {
			return nil, fmt.Errorf("string de %d bytes numa fonte de código de 2 bytes", len(raw))
		}
	}
	gs := make([]glyph, 0, len(raw)/step)
	for i := 0; i < len(raw); i += step {
		code := int(raw[i])
		if f.twoByte {
			code = code<<8 | int(raw[i+1])
		}
		text := f.enc.Decode(raw[i : i+step])
		w, err := f.width(code, text)
		if err != nil {
			return nil, err
		}
		gs = append(gs, glyph{text: text, width: w, space: !f.twoByte && code == 32})
	}
	return gs, nil
}

func loadFont(p pdf.Page, name string) (*fontInfo, error) {
	ft := p.Font(name)
	if ft.V.IsNull() {
		return nil, errors.New("não declarada nos recursos da página")
	}
	base := ft.V.Key("BaseFont").Name()
	if i := strings.IndexByte(base, '+'); i == 6 {
		base = base[i+1:]
	}
	f := &fontInfo{name: base, enc: ft.Encoder()}
	if f.enc == nil {
		return nil, errors.New("sem codificação de texto")
	}

	if ft.V.Key("Subtype").Name() == "Type0" {
		if enc := ft.V.Key("Encoding").Name(); enc != "Identity-H" {
			// Outras CMaps têm códigos de tamanho variável. Falha alto em vez
			// de decodificar errado (ADR 0005).
			return nil, fmt.Errorf("Type0 com encoding %q não suportado (só Identity-H)", enc)
		}
		f.twoByte = true
		desc := ft.V.Key("DescendantFonts").Index(0)
		dw := 1000.0
		if v := desc.Key("DW"); !v.IsNull() {
			dw = v.Float64()
		}
		w := cidWidths(desc.Key("W"))
		f.width = func(code int, _ string) (float64, error) {
			if v, ok := w[code]; ok {
				return v, nil
			}
			return dw, nil
		}
		return f, nil
	}

	if ws := ft.V.Key("Widths"); ws.Len() > 0 {
		first := int(ft.V.Key("FirstChar").Int64())
		f.width = func(code int, _ string) (float64, error) {
			if i := code - first; i >= 0 && i < ws.Len() {
				return ws.Index(i).Float64(), nil
			}
			return 0, nil
		}
		return f, nil
	}

	// Standard-14 sem /Widths: métricas embutidas.
	afm := afmWidths(base)
	if afm == nil {
		return nil, fmt.Errorf("fonte simples %q sem /Widths e sem métricas conhecidas", base)
	}
	f.width = func(_ int, text string) (float64, error) {
		r := []rune(text)
		if len(r) == 0 {
			return 0, nil
		}
		w, ok := afm(r[0])
		if !ok {
			return 0, fmt.Errorf("sem largura AFM para %q", r[0])
		}
		return w, nil
	}
	return f, nil
}

// cidWidths lê o array /W de uma fonte CID: "c [w1 w2 …]" ou "cFirst cLast w".
func cidWidths(w pdf.Value) map[int]float64 {
	out := map[int]float64{}
	for i := 0; i < w.Len(); {
		first := int(w.Index(i).Int64())
		if i+1 < w.Len() && w.Index(i+1).Kind() == pdf.Array {
			arr := w.Index(i + 1)
			for j := 0; j < arr.Len(); j++ {
				out[first+j] = arr.Index(j).Float64()
			}
			i += 2
			continue
		}
		if i+2 >= w.Len() {
			break
		}
		last, width := int(w.Index(i+1).Int64()), w.Index(i+2).Float64()
		for c := first; c <= last; c++ {
			out[c] = width
		}
		i += 3
	}
	return out
}
