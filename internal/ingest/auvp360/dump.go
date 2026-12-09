package auvp360

import (
	"fmt"
	"io"
	"strings"
	"unicode"
)

// DumpOptions configura Dump. O valor zero é o uso seguro: todas as páginas,
// fragmento a fragmento, dígitos mascarados.
type DumpOptions struct {
	Page  int  // só esta página (a partir de 1); 0 = todas
	Lines bool // agrupa os fragmentos por linha, como o parser os vê
	Raw   bool // não mascara: só para PDF sintético, nunca para relatório real
}

// Dump escreve em w o texto do PDF como a extração de produção o lê: cada
// fragmento com página, baseline (yTop), extensão em X, tamanho e fonte. É a
// ferramenta para inspecionar o layout de um relatório real novo sem expor
// valores: por padrão todo dígito do texto vira 9 (ADR 0004). Coordenadas
// não são mascaradas; são geometria, não dado.
func Dump(w io.Writer, pdf []byte, opt DumpOptions) error {
	fs, err := extractFragments(pdf)
	if err != nil {
		return fmt.Errorf("dump: %w", err)
	}
	text := func(s string) string {
		if opt.Raw {
			return s
		}
		return maskDigits(s)
	}
	if opt.Lines {
		for _, l := range groupIntoLines(fs) {
			if opt.Page != 0 && l.Page != opt.Page {
				continue
			}
			parts := make([]string, len(l.Fragments))
			for i, f := range l.Fragments {
				bold := ""
				if f.Bold() {
					bold = "*"
				}
				parts[i] = fmt.Sprintf("[%.0f-%.0f %.2f%s]%q", f.X0, f.X1, f.Size, bold, text(f.Text))
			}
			if _, err := fmt.Fprintf(w, "p%-3d y=%7.2f %s\n", l.Page, l.YTop, strings.Join(parts, " ")); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range fs {
		if opt.Page != 0 && f.Page != opt.Page {
			continue
		}
		if _, err := fmt.Fprintf(w, "p%-3d y=%7.2f x=%7.2f-%7.2f sz=%5.2f %-18s %q\n",
			f.Page, f.YTop, f.X0, f.X1, f.Size, f.Font, text(f.Text)); err != nil {
			return err
		}
	}
	return nil
}

func maskDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return '9'
		}
		return r
	}, s)
}
