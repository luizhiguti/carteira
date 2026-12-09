package auvp360

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// Summary são as páginas de resumo do relatório, como impressas. Não viram
// posição: são o outro lado das invariantes de reconciliação (specs/000).
type Summary struct {
	Total        decimal.Decimal // "Total do patrimônio", da Visão do patrimônio
	Institutions []Allocation    // página Instituições
	Markets      []Allocation    // Distribuição por mercado
	Liquidity    []Allocation    // Liquidez Onshore, agregada, por faixa de prazo; vazia sem a página
	Classes      []Allocation    // Classes de ativos Onshore, agregada; vazia sem a página
	Issuers      []Allocation    // Renda Fixa Onshore por emissor; vazia sem a página
}

// Nomes de mercado nas páginas de resumo. Coincidem com os subtítulos da
// carteira (MarketRendaFixa…), exceto Fundos.
const (
	SummaryMarketFundos   = "Fundos" // MarketFundos na carteira
	SummaryMarketTransito = "Valores em Trânsito"
)

// Allocation é uma linha de tabela de resumo.
type Allocation struct {
	Name    string
	Percent decimal.Decimal // em pontos percentuais: "12,34%" -> 12.34
	Value   decimal.Decimal
	Assets  int // só em Issuers: coluna "Quantidade de Ativos"
}

const visaoTitle = "Visão do patrimônio"

var reTotalPatrimonio = regexp.MustCompile(`^Total do patrimônio:\s*BRL\s+([0-9.,]+)$`)

// summaryPage descreve uma página de resumo: a tabela sem título que ela
// traz, achada pelos rótulos do cabeçalho. A primeira coluna é o nome, a
// segunda o percentual e a última o valor bruto.
type summaryPage struct {
	title, subtitle string
	labels          []string
	required        bool // Instituições e mercados existem em todo relatório
	dst             func(*Summary) *[]Allocation
}

// A Visão do patrimônio repete instituições e mercados lado a lado, com nomes
// truncados ("BTG Internacional Inve…"): as páginas próprias são a fonte.
// Liquidez, classes e emissores podem faltar numa carteira sem ativo onshore
// do tipo; aí as invariantes comparam com zero e acusam se não deveriam.
var summaryPages = []summaryPage{
	{title: "Instituições", subtitle: "Alocação por instituições", required: true,
		labels: []string{"Instituição", "Percentual", "Moeda", "Valor bruto"},
		dst:    func(s *Summary) *[]Allocation { return &s.Institutions }},
	{title: "Distribuição por mercado", subtitle: "Alocação dos ativos", required: true,
		labels: []string{"Mercados", "Percentual", "Moeda", "Valor bruto"},
		dst:    func(s *Summary) *[]Allocation { return &s.Markets }},
	{title: "Liquidez Onshore", subtitle: "Carteira por Liquidez Onshore",
		labels: []string{"Período", "Percentual", "Valor bruto"},
		dst:    func(s *Summary) *[]Allocation { return &s.Liquidity }},
	{title: "Classes de ativos Onshore", subtitle: "Alocação por Estratégia Onshore",
		labels: []string{"Classes/Estratégias", "Percentual", "Valor bruto"},
		dst:    func(s *Summary) *[]Allocation { return &s.Classes }},
	{title: "Renda Fixa Onshore", subtitle: "Alocação por Emissor",
		labels: []string{"Emissor", "Percentual", "Quantidade de Ativos", "Valor bruto"},
		dst:    func(s *Summary) *[]Allocation { return &s.Issuers }},
}

// parseSummary preenche r.Summary a partir das seções do relatório.
func parseSummary(r *Report, ss []Section) error {
	found := false
	for _, s := range ss {
		if s.Title != visaoTitle {
			continue
		}
		m := reTotalPatrimonio.FindStringSubmatch(s.Subtitle)
		if m == nil {
			return fmt.Errorf("página %q: linha \"Total do patrimônio\" ilegível: %q", visaoTitle, s.Subtitle)
		}
		total, err := ParseDecimal(m[1])
		if err != nil {
			return fmt.Errorf("página %q: total do patrimônio: %w", visaoTitle, err)
		}
		r.Summary.Total, found = total, true
	}
	if !found {
		return fmt.Errorf("página %q ausente", visaoTitle)
	}

	for _, p := range summaryPages {
		i := slices.IndexFunc(ss, func(s Section) bool { return s.Title == p.title && s.Subtitle == p.subtitle })
		if i < 0 {
			if p.required {
				return fmt.Errorf("página %q (%s) ausente", p.title, p.subtitle)
			}
			continue
		}
		as, err := summaryAllocations(ss[i], p)
		if err != nil {
			return fmt.Errorf("página %q (%s): %w", p.title, p.subtitle, err)
		}
		*p.dst(&r.Summary) = as
	}
	return nil
}

func summaryAllocations(s Section, p summaryPage) ([]Allocation, error) {
	tb, err := summaryTable(s, p.labels)
	if err != nil {
		return nil, err
	}
	last := len(p.labels) - 1
	var out []Allocation
	for n, row := range tb.Rows {
		a := Allocation{Name: row.Cells[0].Text()}
		var err error
		if a.Name == "" {
			err = fmt.Errorf("sem nome")
		}
		if err == nil {
			a.Percent, err = ParsePercent(row.Cells[1].Text())
		}
		if err == nil {
			a.Value, err = parseSummaryValue(row.Cells[last].Text())
		}
		if err == nil && p.labels[2] == "Quantidade de Ativos" {
			a.Assets, err = strconv.Atoi(row.Cells[2].Text())
		}
		if err != nil {
			return nil, fmt.Errorf("linha %d, página %d: %w", n+1, row.Page, err)
		}
		out = append(out, a)
	}
	return out, nil
}

// inferCash cria a conta corrente das instituições do resumo que não têm
// tabela nenhuma na carteira (specs/001): no relatório real são as que só têm
// saldo em conta (BTG Banking, um banco comercial). Roda depois das tabelas.
func inferCash(r *Report) {
	held := map[string]bool{}
	mark := func(inst string) { held[inst] = true }
	for _, x := range r.Stocks {
		mark(x.Institution)
	}
	for _, x := range r.REITs {
		mark(x.Institution)
	}
	for _, x := range r.ETFs {
		mark(x.Institution)
	}
	for _, x := range r.FixedIncome {
		mark(x.Institution)
	}
	for _, x := range r.Funds {
		mark(x.Institution)
	}
	for _, x := range r.Crypto {
		mark(x.Institution)
	}
	for _, x := range r.Cash {
		mark(x.Institution)
	}
	for _, x := range r.StockLending {
		mark(x.Institution)
	}
	for _, a := range r.Summary.Institutions {
		if !held[a.Name] {
			r.Cash = append(r.Cash, Cash{Institution: a.Name, Market: MarketContaCorrente,
				Date: r.ReferenceDate, Balance: a.Value, Inferred: true})
		}
	}
}

// parseSummaryValue lê o valor bruto de uma tabela de resumo, que às vezes
// vem com o símbolo da moeda ("R$ 1.234,56").
func parseSummaryValue(s string) (decimal.Decimal, error) {
	return ParseDecimal(strings.TrimPrefix(s, "R$ "))
}

// summaryTable lê a tabela sem título de uma página de resumo: o cabeçalho
// com exatamente os rótulos esperados, as linhas e a linha Total. O que vem
// antes do cabeçalho (a legenda do gráfico) é ignorado; uma linha em negrito
// antes do Total é erro, porque não há como saber a que tabela pertence.
func summaryTable(s Section, want []string) (Table, error) {
	ls := s.Lines
	for i := range ls {
		if !isHeaderStart(ls, i) {
			continue
		}
		cols, j := headerBand(ls, i)
		if got := labels(Table{Columns: cols}); !slices.Equal(got, want) {
			continue
		}
		tb := Table{Title: s.Title, Columns: cols, Pages: []int{ls[i].Page}}
		var data []Line
		for ; j < len(ls) && !isTotal(ls[j]); j++ {
			if hasBold(ls[j]) {
				return Table{}, fmt.Errorf("linha em negrito antes do Total, página %d: %q", ls[j].Page, ls[j].Text())
			}
			data = append(data, ls[j])
		}
		if j == len(ls) {
			return Table{}, fmt.Errorf("tabela %q sem linha Total", want)
		}
		rows, err := buildRows(cols, data)
		if err != nil {
			return Table{}, err
		}
		tb.Rows = rows
		return tb, nil
	}
	return Table{}, fmt.Errorf("cabeçalho %q não encontrado", want)
}
