package auvp360

// Larguras AFM (1/1000 em) das fontes standard-14 usadas pela fixture
// sintética, que as declara sem /Widths. Os valores são as métricas Adobe
// publicadas de Helvetica e Helvetica-Bold, para ASCII 32–126.
var helveticaASCII = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // espaço…/
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0-9
	278, 278, 584, 584, 584, 556, 1015, // :;<=>?@
	667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, // A-M
	722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // N-Z
	278, 278, 278, 469, 556, 333, // [\]^_`
	556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, // a-m
	556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, // n-z
	334, 260, 334, 584, // {|}~
}

var helveticaBoldASCII = [95]int{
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

// Letras acentuadas têm a largura da letra base nas duas fontes.
var accentBase = func() map[rune]rune {
	m := map[rune]rune{}
	pairs := []rune("ÀAÁAÂAÃAÄAÇCÈEÉEÊEËEÑNÒOÓOÔOÕOÖOÙUÚUÛUÜUàaáaâaãaäaçcèeéeêeëeñnòoóoôoõoöoùuúuûuüu")
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return m
}()

// afmWidths devolve a função de largura por rune, ou nil se a fonte não é
// uma das standard-14 conhecidas.
func afmWidths(base string) func(r rune) (float64, bool) {
	var tab *[95]int
	switch base {
	case "Helvetica":
		tab = &helveticaASCII
	case "Helvetica-Bold":
		tab = &helveticaBoldASCII
	default:
		return nil
	}
	return func(r rune) (float64, bool) {
		switch r {
		case 'ì', 'í', 'î', 'ï', 'Ì', 'Í', 'Î', 'Ï':
			return 278, true
		case ' ': // espaço não separável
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
		if b, ok := accentBase[r]; ok {
			r = b
		}
		if r >= 32 && r <= 126 {
			return float64(tab[r-32]), true
		}
		return 0, false
	}
}
