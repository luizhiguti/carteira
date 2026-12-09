package auvp360

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// make golden: go test ./internal/ingest/... -update. Revise o diff.
var update = flag.Bool("update", false, "regenera os golden files (make golden); revise o diff antes de commitar")

const fixtureGolden = "../../../testdata/fixture-sintetica.golden.json"

// goldenJSON é a saída canônica do parser para um PDF: o Report inteiro,
// indentado, com newline final, cada decimal na escala em que foi lido
// (goldenEncode). Só vira golden um relatório que reconcilia: golden de um
// parse errado gravaria o erro como verdade.
func goldenJSON(t *testing.T, pdf []byte) []byte {
	t.Helper()
	r, err := Parse(pdf)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Reconcile(r, ReconcileOptions{}); err != nil {
		t.Fatalf("Reconcile: invariantes %q", hardRules(t, err))
	}
	var raw, out bytes.Buffer
	if err := goldenEncode(&raw, reflect.ValueOf(*r)); err != nil {
		t.Fatal(err)
	}
	if err := json.Indent(&out, raw.Bytes(), "", "  "); err != nil {
		t.Fatal(err)
	}
	out.WriteByte('\n')
	return out.Bytes()
}

var (
	decimalType = reflect.TypeOf(decimal.Decimal{})
	timeType    = reflect.TypeOf(time.Time{})
)

// goldenEncode serializa v em JSON na ordem dos campos, com cada decimal na
// escala em que foi lido: "11442.00", "0.03185400000000". O encoder padrão
// do decimal corta os zeros à direita, e o golden deixaria de mostrar o
// número como o PDF imprime e de acusar casas perdidas (critério 6).
// Slice vazio ou nil sai como [].
func goldenEncode(buf *bytes.Buffer, v reflect.Value) error {
	switch {
	case v.Type() == decimalType:
		d := v.Interface().(decimal.Decimal)
		s := d.String()
		if d.Exponent() < 0 {
			s = d.StringFixed(-d.Exponent())
		}
		return writeJSON(buf, s)
	case v.Type() == timeType:
		return writeJSON(buf, v.Interface())
	case v.Kind() == reflect.Struct:
		buf.WriteByte('{')
		for i := 0; i < v.NumField(); i++ {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJSON(buf, v.Type().Field(i).Name); err != nil {
				return err
			}
			buf.WriteByte(':')
			if err := goldenEncode(buf, v.Field(i)); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	case v.Kind() == reflect.Slice:
		buf.WriteByte('[')
		for i := 0; i < v.Len(); i++ {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := goldenEncode(buf, v.Index(i)); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	default:
		return writeJSON(buf, v.Interface())
	}
	return nil
}

func writeJSON(buf *bytes.Buffer, x any) error {
	b, err := json.Marshal(x)
	buf.Write(b)
	return err
}

// checkGolden compara byte a byte com o golden em path, ou o regrava com
// -update. A divergência é relatada só pelos caminhos JSON que mudaram, nunca
// pelos valores: o golden de um relatório real é o extrato inteiro (ADR 0004).
// Para ver os valores da fixture: make golden && git diff.
func checkGolden(t *testing.T, path string, got []byte, required bool) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("golden regravado: %s — revise o diff", filepath.Base(path))
		return
	}
	want, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if required {
			t.Fatalf("%s ausente: rode make golden e revise", filepath.Base(path))
		}
		t.Skipf("%s ausente: rode make golden e revise o arquivo gerado", filepath.Base(path))
	}
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(got, want) {
		return
	}
	paths, err := jsonDiffPaths(want, got)
	if err != nil {
		t.Fatalf("%s não bate e não é JSON válido: %v", filepath.Base(path), err)
	}
	if len(paths) == 0 {
		t.Fatalf("%s: mesmo conteúdo, bytes diferentes (formatação); rode make golden", filepath.Base(path))
	}
	t.Errorf("%s diverge do parser em %d campo(s) (até 20): %s\nSe a mudança é intencional: make golden e revise o diff.",
		filepath.Base(path), len(paths), strings.Join(paths[:min(len(paths), 20)], ", "))
}

// jsonDiffPaths lista os caminhos ("ETFs[2].Ticker") em que a e b diferem.
func jsonDiffPaths(a, b []byte) ([]string, error) {
	var va, vb any
	if err := json.Unmarshal(a, &va); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &vb); err != nil {
		return nil, err
	}
	var out []string
	diffWalk("", va, vb, &out)
	return out, nil
}

func diffWalk(path string, a, b any, out *[]string) {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			*out = append(*out, path)
			return
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			p := k
			if path != "" {
				p = path + "." + k
			}
			diffWalk(p, x[k], y[k], out)
		}
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			*out = append(*out, path+" (tamanho)")
			return
		}
		for i := range x {
			diffWalk(fmt.Sprintf("%s[%d]", path, i), x[i], y[i], out)
		}
	default:
		if !reflect.DeepEqual(a, b) {
			*out = append(*out, path)
		}
	}
}

// Critério de aceite 1 do spec 001: a fixture sintética bate byte a byte
// com o golden versionado. Roda em CI.
func TestGoldenFixture(t *testing.T) {
	checkGolden(t, fixtureGolden, goldenJSON(t, readPDF(t, fixturePath)), true)
}

// Cada relatório real tem seu golden ao lado (real.pdf -> real.golden.json),
// gitignored e bloqueado pelo hook: regressão da extração fiel, só na
// máquina do autor. Sem o golden, pula.
func TestGoldenReal(t *testing.T) {
	paths, err := filepath.Glob(realGlob)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Skip("nenhum testdata/real*.pdf (gitignored; só na máquina do autor)")
	}
	for _, p := range paths {
		t.Run(filepath.Base(p), func(t *testing.T) {
			golden := strings.TrimSuffix(p, ".pdf") + ".golden.json"
			checkGolden(t, golden, goldenJSON(t, readPDF(t, p)), false)
		})
	}
}

// O golden guarda a escala impressa: zeros à direita contam (critério 6).
func TestGoldenEncodeKeepsScaleAndFieldOrder(t *testing.T) {
	q, _ := ParseDecimal("0,03185400000000")
	v, _ := ParseDecimal("11.442,00")
	type row struct {
		Zeta  decimal.Decimal
		Alpha decimal.Decimal
		Empty []int
	}
	var buf bytes.Buffer
	if err := goldenEncode(&buf, reflect.ValueOf(row{Zeta: q, Alpha: v})); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), `{"Zeta":"0.03185400000000","Alpha":"11442.00","Empty":[]}`; got != want {
		t.Errorf("goldenEncode = %s, quer %s", got, want)
	}
}

func TestJSONDiffPathsNamesFieldsNotValues(t *testing.T) {
	a := []byte(`{"Total":"10","ETFs":[{"Ticker":"VTI","Qty":"1"}],"Cash":[]}`)
	b := []byte(`{"Total":"10","ETFs":[{"Ticker":"VTI","Qty":"2"}],"Cash":[{}]}`)
	got, err := jsonDiffPaths(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Cash (tamanho)", "ETFs[0].Qty"}; !reflect.DeepEqual(got, want) {
		t.Errorf("caminhos = %q, quer %q", got, want)
	}
}
