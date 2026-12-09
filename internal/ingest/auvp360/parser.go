package auvp360

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Parse lê os bytes de um PDF Visão 360° e devolve o relatório tipado.
//
// Pipeline (plan.md): fragmentos -> linhas -> seções -> resumos e tabelas ->
// schemas -> contas correntes inferidas. Parse não reconcilia: o import chama
// Reconcile em seguida e não persiste nada se ela falhar (CLAUDE.md).
func Parse(pdf []byte) (*Report, error) {
	fs, err := extractFragments(pdf)
	if err != nil {
		return nil, fmt.Errorf("parse visão 360: %w", err)
	}
	lines := groupIntoLines(fs)
	r := &Report{}
	if err := parseCover(r, lines); err != nil {
		return nil, fmt.Errorf("parse visão 360: capa: %w", err)
	}
	if err := parseFX(r, lines); err != nil {
		return nil, fmt.Errorf("parse visão 360: rodapé de câmbio: %w", err)
	}

	sections := detectSections(lines)
	if err := parseSummary(r, sections); err != nil {
		return nil, fmt.Errorf("parse visão 360: resumo: %w", err)
	}

	var carteira []Section
	for _, s := range sections {
		if s.Title == carteiraTitle {
			carteira = append(carteira, s)
		}
	}
	if len(carteira) == 0 {
		return nil, fmt.Errorf("parse visão 360: nenhuma página %q", carteiraTitle)
	}
	if r.ReferenceDate, err = referenceDate(carteira); err != nil {
		return nil, fmt.Errorf("parse visão 360: %w", err)
	}
	for _, s := range carteira {
		ts, err := detectTables(s)
		if err != nil {
			return nil, fmt.Errorf("parse visão 360: %w", err)
		}
		for _, tb := range ts {
			if err := applySchema(r, s.Subtitle, tb); err != nil {
				return nil, fmt.Errorf("parse visão 360: %w", err)
			}
		}
	}
	inferCash(r)
	return r, nil
}

const carteiraTitle = "Carteira de Investimentos"

// referenceDate é a data do campo "Atualização" (glossário, specs/000).
// Todas as páginas da carteira têm que concordar.
func referenceDate(ss []Section) (time.Time, error) {
	ref := ""
	for _, s := range ss {
		switch {
		case s.Updated == "":
			return time.Time{}, fmt.Errorf("seção %q sem data de atualização", s.Subtitle)
		case ref == "":
			ref = s.Updated
		case s.Updated != ref:
			return time.Time{}, fmt.Errorf("datas de atualização divergentes: %q em %q, %q antes", s.Updated, s.Subtitle, ref)
		}
	}
	return ParseDate(ref)
}

var (
	rePeriod    = regexp.MustCompile(`^Período de ([0-9/]+) a ([0-9/]+)$`)
	reGenerated = regexp.MustCompile(`^Gerado em ([0-9]{2}/[0-9]{2}/[0-9]{4}) ([0-9]{2}):([0-9]{2})$`)
	reFX        = regexp.MustCompile(`taxa de câmbio do dia ([0-9]{2}/[0-9]{2}/[0-9]{4}), de R\$ ([0-9.,]+) por dólar`)
)

// brasilia é o fuso do "Gerado em", que o PDF imprime sem fuso. Fixo em
// UTC-3: o Brasil não tem horário de verão desde 2019.
var brasilia = time.FixedZone("BRT", -3*60*60)

// parseCover lê os metadados da capa (página 1). O nome do titular vem
// mascarado e não identifica a carteira (specs/000): não é lido.
func parseCover(r *Report, ls []Line) error {
	found := map[string]bool{}
	for _, l := range ls {
		if l.Page != 1 {
			continue
		}
		t := l.Text()
		if v, ok := strings.CutPrefix(t, "Conta investimento "); ok {
			r.AccountMasked, found["conta"] = v, true
		}
		if v, ok := strings.CutPrefix(t, "Perfil "); ok {
			r.RiskProfile, found["perfil"] = v, true
		}
		if m := rePeriod.FindStringSubmatch(t); m != nil {
			var err1, err2 error
			r.PeriodStart, err1 = ParseDate(m[1])
			r.PeriodEnd, err2 = ParseDate(m[2])
			if err1 != nil || err2 != nil {
				return fmt.Errorf("período inválido: %q", t)
			}
			found["período"] = true
		}
		if m := reGenerated.FindStringSubmatch(t); m != nil {
			g, err := time.ParseInLocation("02/01/2006 15:04", m[1]+" "+m[2]+":"+m[3], brasilia)
			if err != nil {
				return fmt.Errorf("data de geração inválida: %q: %w", t, err)
			}
			r.GeneratedAt, found["geração"] = g, true
		}
	}
	for _, k := range []string{"conta", "perfil", "período", "geração"} {
		if !found[k] {
			return fmt.Errorf("campo %q ausente", k)
		}
	}
	return nil
}

// parseFX lê o rodapé "...taxa de câmbio do dia dd/mm/aaaa, de R$ x por
// dólar." O texto é unido antes da busca porque o rodapé pode quebrar linha.
// Ausente, o câmbio fica vazio (fx_rate é anulável); repetido com valores
// diferentes, é erro.
func parseFX(r *Report, ls []Line) error {
	var b strings.Builder
	for _, l := range ls {
		b.WriteString(l.Text())
		b.WriteByte(' ')
	}
	for _, m := range reFX.FindAllStringSubmatch(b.String(), -1) {
		date, err := ParseDate(m[1])
		if err != nil {
			return err
		}
		rate, err := ParseDecimal(m[2])
		if err != nil {
			return err
		}
		if !r.FXRateDate.IsZero() && (!date.Equal(r.FXRateDate) || !rate.Equal(r.FXRate)) {
			return fmt.Errorf("rodapés de câmbio divergentes: %s em %s e %s em %s",
				r.FXRate, r.FXRateDate.Format("02/01/2006"), rate, m[1])
		}
		r.FXRate, r.FXRateDate = rate, date
	}
	return nil
}
