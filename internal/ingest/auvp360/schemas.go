package auvp360

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// tableSchema descreve um tipo de tabela da carteira: como reconhecê-la pelo
// título, o cabeçalho exato esperado e como converter cada linha.
type tableSchema struct {
	name    string
	matches func(title string) bool
	labels  []string
	row     func(r *Report, c *rowCtx)
}

var (
	reB3Ticker   = regexp.MustCompile(`^[A-Z]{4}[0-9]{1,2}$`)
	reCryptoCode = regexp.MustCompile(`\(([A-Z0-9]+)\)$`)
)

const tesouroPrefix = "TESOURO DIRETO - "

// bankFixedIncome são os títulos de renda fixa bancária com o layout do CDB.
// Lista fechada (specs/002): um título novo (LCI…) falha o import até entrar
// aqui e no spec.
var bankFixedIncome = map[string]string{"CDB": KindCDB, "LCA": KindLCA, "RDB": KindRDB}

// bareTesouroSeries são as séries do Tesouro que outras instituições imprimem
// no título sem tesouroPrefix ("LTN"). Só as já vistas num relatório real.
var bareTesouroSeries = []string{"LTN"}

func tesouroSeries(title string) (string, bool) {
	if s, ok := strings.CutPrefix(title, tesouroPrefix); ok {
		return s, true
	}
	return title, slices.Contains(bareTesouroSeries, title)
}

func titleIs(t string) func(string) bool { return func(s string) bool { return s == t } }

var equityLabels = []string{"Ação", "Quantidade", "Preço", "Saldo bruto", "Atualização"}

var fixedIncomeLabels = []string{"Produto Emissor", "Vencimento", "Taxa de aplicação", "Quantidade", "Preço",
	"Saldo líquido", "Saldo bruto", "Atualização"}

var schemas = []tableSchema{
	{name: "Ações", matches: titleIs("Ações"), labels: equityLabels,
		row: func(r *Report, c *rowCtx) { r.Stocks = append(r.Stocks, c.equity()) }},
	{name: "Fundos Imobiliários", matches: titleIs("Fundos Imobiliários"), labels: equityLabels,
		row: func(r *Report, c *rowCtx) { r.REITs = append(r.REITs, c.equity()) }},
	{name: "ETF", matches: titleIs("ETF"),
		labels: []string{"Ativo Exchange", "Quantidade", "Preço", "Preço Médio", "Custo base", "Saldo", "Atualização"},
		row: func(r *Report, c *rowCtx) {
			name, tick, exch := c.cell(0).Main(), "", ""
			parts := strings.Split(c.cell(0).Secondary(), "|")
			if len(parts) == 2 {
				tick, exch = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
			}
			if name == "" || tick == "" || exch == "" {
				c.fail(0, fmt.Errorf("célula sem nome ou sem a linha TICKER | EXCHANGE: %q", c.cell(0).Text()))
			}
			r.ETFs = append(r.ETFs, ETF{
				Institution: c.table.Institution, Name: name, Ticker: tick, Exchange: exch,
				Quantity: c.dec(1), Price: c.dec(2), AvgPrice: c.dec(3), CostBasis: c.dec(4), GrossValue: c.dec(5),
				PricedAt: c.date(6),
			})
		}},
	{name: "Renda fixa bancária", labels: fixedIncomeLabels,
		matches: func(t string) bool { _, ok := bankFixedIncome[t]; return ok },
		row: func(r *Report, c *rowCtx) {
			r.FixedIncome = append(r.FixedIncome, c.fixedIncome(bankFixedIncome[c.table.Title], ""))
		}},
	{name: "Tesouro Direto", labels: fixedIncomeLabels,
		matches: func(t string) bool { _, ok := tesouroSeries(t); return ok },
		row: func(r *Report, c *rowCtx) {
			series, _ := tesouroSeries(c.table.Title)
			r.FixedIncome = append(r.FixedIncome, c.fixedIncome(KindTesouroDireto, series))
		}},
	{name: "Fundos de Investimento", matches: titleIs("Fundos de Investimento"),
		labels: []string{"Produto", "Liquidez", "Preço", "Quantidade de cotas", "Saldo bruto", "Atualização"},
		row: func(r *Report, c *rowCtx) {
			name, liq := c.cell(0).Text(), c.cell(1).Text()
			if name == "" {
				c.fail(0, fmt.Errorf("fundo sem nome"))
			}
			if liq == "" {
				c.fail(1, fmt.Errorf("liquidez vazia"))
			}
			r.Funds = append(r.Funds, Fund{
				Institution: c.table.Institution, Name: name, Liquidity: liq,
				Price: c.dec(2), Quantity: c.dec(3), GrossValue: c.dec(4), PricedAt: c.date(5),
			})
		}},
	{name: "CriptoAtivos", matches: titleIs("CriptoAtivos"),
		labels: []string{"Produto", "Quantidade disponível", "Valor investido", "Saldo bruto"},
		row: func(r *Report, c *rowCtx) {
			product := c.cell(0).Text()
			code := ""
			if m := reCryptoCode.FindStringSubmatch(product); m != nil {
				code = m[1]
			} else {
				c.fail(0, fmt.Errorf("produto sem código entre parênteses: %q", product))
			}
			r.Crypto = append(r.Crypto, Crypto{
				Institution: c.table.Institution, Product: product, Code: code,
				Quantity: c.dec(1), Invested: c.dec(2), GrossValue: c.dec(3),
				PricedAt: r.ReferenceDate,
			})
		}},
	{name: "Conta Corrente", matches: titleIs("Conta Corrente de Investimentos"), labels: []string{"Data", "Saldo"},
		row: func(r *Report, c *rowCtx) {
			r.Cash = append(r.Cash, Cash{Institution: c.table.Institution, Market: c.market, Date: c.date(0), Balance: c.dec(1)})
		}},
	{name: "Aluguel de Ações", matches: titleIs("Aluguel de Ações"),
		labels: []string{"Ação", "Quantidade", "Posição", "Data da operação", "Data de vencimento", "Taxa ano %",
			"Valor de referência", "Valor de repasse", "Valor contratado", "Resultado líquido"},
		row: func(r *Report, c *rowCtx) {
			side := ""
			switch p := c.cell(2).Text(); p {
			case "Doador":
				side = SideDoador
			case "Tomador":
				side = SideTomador
			default:
				c.fail(2, fmt.Errorf("posição %q, esperado Doador ou Tomador", p))
			}
			r.StockLending = append(r.StockLending, StockLending{
				Institution: c.table.Institution, Ticker: c.ticker(0), Quantity: c.dec(1), Side: side,
				OperationDate: c.date(3), MaturityDate: c.date(4), AnnualRate: c.percent(5),
				ReferenceValue: c.dec(6), TransferValue: c.dec(7), ContractedValue: c.dec(8), NetResult: c.dec(9),
			})
		}},
}

// applySchema converte uma tabela da seção de mercado market e acrescenta
// suas linhas ao relatório. Falha se a tabela é desconhecida, se o cabeçalho
// não é o esperado ou se qualquer célula não converte — sempre nomeando
// seção, tabela, linha e coluna.
func applySchema(r *Report, market string, tb Table) error {
	i := slices.IndexFunc(schemas, func(s tableSchema) bool { return s.matches(tb.Title) })
	if i < 0 {
		return fmt.Errorf("seção %q: tabela %q não suportada", market, tb.Title)
	}
	sc := schemas[i]
	if got := labels(tb); !slices.Equal(got, sc.labels) {
		return fmt.Errorf("seção %q, tabela %q: cabeçalho %q, esperado %q (o layout do relatório mudou?)",
			market, tb.Title, got, sc.labels)
	}
	for n, row := range tb.Rows {
		c := &rowCtx{market: market, table: tb, row: row, n: n + 1}
		sc.row(r, c)
		if c.err != nil {
			return c.err
		}
	}
	return nil
}

func labels(tb Table) []string {
	out := make([]string, len(tb.Columns))
	for k, c := range tb.Columns {
		out[k] = c.Label
	}
	return out
}

// rowCtx lê as células de uma linha guardando o primeiro erro, com contexto.
type rowCtx struct {
	market string
	table  Table
	row    Row
	n      int // número da linha na tabela, a partir de 1
	err    error
}

func (c *rowCtx) cell(k int) Cell { return c.row.Cells[k] }

func (c *rowCtx) fail(k int, err error) {
	if c.err == nil {
		c.err = fmt.Errorf("seção %q, tabela %q, linha %d, página %d, coluna %q: %w",
			c.market, c.table.Title, c.n, c.row.Page, c.table.Columns[k].Label, err)
	}
}

func (c *rowCtx) dec(k int) decimal.Decimal {
	d, err := ParseDecimal(c.cell(k).Text())
	if err != nil {
		c.fail(k, err)
	}
	return d
}

func (c *rowCtx) percent(k int) decimal.Decimal {
	d, err := ParsePercent(c.cell(k).Text())
	if err != nil {
		c.fail(k, err)
	}
	return d
}

func (c *rowCtx) date(k int) time.Time {
	d, err := ParseDate(c.cell(k).Text())
	if err != nil {
		c.fail(k, err)
	}
	return d
}

// ticker valida o formato B3: fora dele é sinal de coluna deslocada.
func (c *rowCtx) ticker(k int) string {
	t := c.cell(k).Text()
	if !reB3Ticker.MatchString(t) {
		c.fail(k, fmt.Errorf("ticker fora do formato B3: %q", t))
	}
	return t
}

func (c *rowCtx) equity() Equity {
	return Equity{
		Institution: c.table.Institution, Ticker: c.ticker(0),
		Quantity: c.dec(1), Price: c.dec(2), GrossValue: c.dec(3), PricedAt: c.date(4),
	}
}

func (c *rowCtx) fixedIncome(kind, series string) FixedIncome {
	product, issuer := c.cell(0).Main(), c.cell(0).Secondary()
	if product == "" || issuer == "" {
		c.fail(0, fmt.Errorf("célula sem produto ou sem emissor (fonte menor): %q", c.cell(0).Text()))
	}
	return FixedIncome{
		Institution: c.table.Institution, Kind: kind, Series: series, Product: product, Issuer: issuer,
		Maturity: c.date(1), RateText: c.cell(2).Text(),
		Quantity: c.dec(3), Price: c.dec(4), NetValue: c.dec(5), GrossValue: c.dec(6), PricedAt: c.date(7),
	}
}
