package auvp360

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Formato pt-BR estrito: milhar com "." em grupos de 3, decimal com ",".
// Estrito de propósito: "18.40" (formato americano) é rejeitado em vez de
// virar 1840. Um número fora do formato é sinal de layout mudado, e tem que
// falhar alto, não passar com valor 100x maior.
var reDecimalBR = regexp.MustCompile(`^-?(?:[0-9]{1,3}(?:\.[0-9]{3})*|[0-9]+)(?:,[0-9]+)?$`)

// ParseDecimal converte um número no formato pt-BR do relatório
// ("1.100,5919") em decimal, preservando todas as casas. Nunca passa por
// float.
func ParseDecimal(s string) (decimal.Decimal, error) {
	if !reDecimalBR.MatchString(s) {
		return decimal.Zero, fmt.Errorf("número pt-BR inválido: %q", s)
	}
	d, err := decimal.NewFromString(strings.Replace(strings.ReplaceAll(s, ".", ""), ",", ".", 1))
	if err != nil {
		return decimal.Zero, fmt.Errorf("número pt-BR inválido: %q: %w", s, err)
	}
	return d, nil
}

var reDate = regexp.MustCompile(`^([0-9]{2})/([0-9]{2})/([0-9]{2}|[0-9]{4})$`)

// ParseDate aceita "dd/mm/aaaa" e "dd/mm/aa". No formato curto o século é
// sempre 2000 (plan.md). Devolve meia-noite UTC: a data não tem fuso.
func ParseDate(s string) (time.Time, error) {
	m := reDate.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, fmt.Errorf("data inválida: %q", s)
	}
	// strconv, não fmt.Sscan: Sscan lê "08" como octal e falha.
	day, _ := strconv.Atoi(m[1]) // a regex garante dígitos ASCII
	month, _ := strconv.Atoi(m[2])
	year, _ := strconv.Atoi(m[3])
	if len(m[3]) == 2 {
		year += 2000
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	// time.Date normaliza 31/02 para março; a volta tem que bater.
	if t.Day() != day || int(t.Month()) != month || t.Year() != year {
		return time.Time{}, fmt.Errorf("data inexistente: %q", s)
	}
	return t, nil
}

// ParsePercent converte "0,05%" em 0.05 (pontos percentuais, não fração).
// Só o formato "<número pt-BR>%": taxas de aplicação de renda fixa como
// "IPCA + 6,83%" são texto livre e ficam como vieram (rate_text, specs/002).
func ParsePercent(s string) (decimal.Decimal, error) {
	num, ok := strings.CutSuffix(s, "%")
	if !ok {
		return decimal.Zero, fmt.Errorf("percentual inválido: %q", s)
	}
	d, err := ParseDecimal(num)
	if err != nil {
		return decimal.Zero, fmt.Errorf("percentual inválido: %q: %w", s, err)
	}
	return d, nil
}
