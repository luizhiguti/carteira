package auvp360

import (
	"bytes"
	"strings"
	"testing"
)

// Conta fictícia da capa da fixture, montada em código: o literal casaria
// com o padrão de conta mascarada do hook pre-commit.
var fixtureAccount = strings.Repeat("*", 6) + "000"

func dumpFixture(t *testing.T, opt DumpOptions) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Dump(&buf, readPDF(t, fixturePath), opt); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// Mascarar é o padrão: o dump existe para inspecionar relatório real sem
// expor valor (ADR 0004). Coordenadas ficam; dígitos do texto viram 9.
func TestDumpMasksDigitsByDefault(t *testing.T) {
	out := dumpFixture(t, DumpOptions{Page: 1})
	if !strings.Contains(out, `"Conta investimento `+maskDigits(fixtureAccount)+`"`) {
		t.Errorf("conta da capa não mascarada:\n%s", out)
	}
	if strings.Contains(out, fixtureAccount) || strings.Contains(out, "12/03/2026") {
		t.Errorf("dígito do texto vazou no dump mascarado:\n%s", out)
	}
	if !strings.Contains(out, "x=") || !strings.Contains(out, "sz=") {
		t.Errorf("dump sem coordenadas:\n%s", out)
	}
}

func TestDumpRawKeepsDigits(t *testing.T) {
	if out := dumpFixture(t, DumpOptions{Page: 1, Raw: true}); !strings.Contains(out, fixtureAccount) {
		t.Errorf("dump -raw sem os dígitos:\n%s", out)
	}
}

func TestDumpPageFilter(t *testing.T) {
	out := dumpFixture(t, DumpOptions{Page: 3})
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if !strings.HasPrefix(l, "p3 ") {
			t.Fatalf("linha de outra página: %q", l)
		}
	}
	if all := dumpFixture(t, DumpOptions{}); !strings.Contains(all, "p1 ") || !strings.Contains(all, "p12 ") {
		t.Error("sem -page o dump não cobre todas as páginas")
	}
}

// -lines mostra o que o parser vê: fragmentos agrupados por linha, em ordem
// de X, cada um com sua extensão, tamanho e negrito (*).
func TestDumpLinesGroupsFragments(t *testing.T) {
	out := dumpFixture(t, DumpOptions{Page: fixtureRVPage, Lines: true})
	var header string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, `"Ação"`) && strings.Contains(l, `"Saldo bruto"`) {
			header = l
			break
		}
	}
	if header == "" {
		t.Fatalf("cabeçalho de Ações não aparece numa linha só:\n%s", out)
	}
	if !strings.Contains(header, `*]"Ação"`) || strings.Index(header, `"Ação"`) > strings.Index(header, `"Quantidade"`) {
		t.Errorf("linha sem negrito ou fora da ordem de X: %q", header)
	}
}
