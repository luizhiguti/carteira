package auvp360

import (
	"time"

	"github.com/shopspring/decimal"
)

// Report é o relatório Visão 360° parseado: metadados da capa, câmbio e as
// posições de cada tabela da carteira, tipadas, como o PDF as imprime. Não
// conhece persistência nem account (CLAUDE.md): é entrada para o serviço de
// import, que reconcilia e monta o snapshot.
//
// Valores monetários em BRL, como impressos (internacional já vem
// convertido). Datas sem fuso, à meia-noite UTC.
type Report struct {
	ReferenceDate time.Time // "Atualização:" do cabeçalho das páginas da carteira
	GeneratedAt   time.Time // "Gerado em", hora de Brasília (UTC-3)
	PeriodStart   time.Time
	PeriodEnd     time.Time
	AccountMasked string // como impressa na capa, mascarada
	RiskProfile   string

	// Rodapé de câmbio. Opcional (fx_rate é anulável no specs/002): sem o
	// rodapé, FXRateDate fica zero.
	FXRate     decimal.Decimal
	FXRateDate time.Time

	Stocks       []Equity // Ações
	REITs        []Equity // Fundos Imobiliários
	ETFs         []ETF
	FixedIncome  []FixedIncome // CDB, LCA, RDB e Tesouro Direto, na ordem do relatório
	Funds        []Fund
	Crypto       []Crypto
	Cash         []Cash
	StockLending []StockLending // Aluguel de Ações: não é posição patrimonial (specs/002)

	Summary Summary // páginas de resumo: o outro lado da reconciliação
}

const (
	KindCDB           = "CDB"
	KindLCA           = "LCA"
	KindRDB           = "RDB"
	KindTesouroDireto = "TESOURO_DIRETO"

	// Mercados: subtítulos das páginas "Carteira de Investimentos".
	MarketRendaFixa     = "Renda Fixa"
	MarketRendaVariavel = "Renda Variável"
	MarketInternacional = "Internacional"
	MarketCripto        = "CriptoAtivos"
	MarketContaCorrente = "Conta Corrente"
	MarketFundos        = "Fundos de Investimento" // "Fundos" nas páginas de resumo

	SideDoador  = "DOADOR"
	SideTomador = "TOMADOR"
)

// Equity é uma linha de Ações ou Fundos Imobiliários. Sem preço médio nem
// custo: limitação da fonte.
type Equity struct {
	Institution string
	Ticker      string
	Quantity    decimal.Decimal
	Price       decimal.Decimal
	GrossValue  decimal.Decimal
	PricedAt    time.Time // coluna Atualização (renda variável vem D-1)
}

// ETF é uma linha da tabela de ETF internacional, a única com custo.
type ETF struct {
	Institution string
	Name        string
	Ticker      string
	Exchange    string
	Quantity    decimal.Decimal
	Price       decimal.Decimal
	AvgPrice    decimal.Decimal
	CostBasis   decimal.Decimal
	GrossValue  decimal.Decimal
	PricedAt    time.Time
}

// FixedIncome é um título de renda fixa bancária (CDB, LCA, RDB) ou do
// Tesouro. Sem identificador estável no PDF: a chave é derivada (specs/002).
type FixedIncome struct {
	Institution string
	Kind        string // KindCDB, KindLCA, KindRDB ou KindTesouroDireto
	Series      string // Tesouro: "NTNB-P", "LTN", do título da tabela; vazio nos bancários
	Product     string
	Issuer      string
	Maturity    time.Time // como veio: vencimento implausível não é corrigido
	RateText    string    // taxa de aplicação como impressa: "CDI", "IPCA + 6,21%"
	Quantity    decimal.Decimal
	Price       decimal.Decimal
	NetValue    decimal.Decimal // saldo líquido
	GrossValue  decimal.Decimal // saldo bruto
	PricedAt    time.Time
}

// Fund é uma linha de Fundos de Investimento. Sem CNPJ no PDF: a chave é o
// nome normalizado (specs/002).
type Fund struct {
	Institution string
	Name        string // como impresso, linhas da célula unidas
	Liquidity   string // prazo de resgate como impresso: "D+1"
	Price       decimal.Decimal
	Quantity    decimal.Decimal // quantidade de cotas
	GrossValue  decimal.Decimal
	PricedAt    time.Time
}

// Crypto é uma linha de CriptoAtivos. Quantidade com até 14 casas.
type Crypto struct {
	Institution string
	Product     string // "XBT BITCOIN (XBT)"
	Code        string // "XBT"
	Quantity    decimal.Decimal
	Invested    decimal.Decimal // valor investido, acumulado
	GrossValue  decimal.Decimal
	PricedAt    time.Time // sem coluna de data: a data de referência (cripto vem D0)
}

// Cash é o saldo de uma conta corrente, onshore ou internacional.
//
// Inferred: a instituição só tem saldo em conta e o PDF não lhe dá tabela na
// carteira, só a lista nos resumos. O saldo é o valor dela no resumo, a data é
// a de referência, e a invariante H7 confere que o dinheiro está mesmo no
// mercado Conta Corrente.
type Cash struct {
	Institution string
	Market      string // MarketContaCorrente ou MarketInternacional
	Date        time.Time
	Balance     decimal.Decimal
	Inferred    bool
}

// StockLending é um contrato de aluguel de ações. As ações emprestadas já
// estão em Stocks; só NetResult entra no total de Renda Variável (H4).
type StockLending struct {
	Institution     string
	Ticker          string
	Quantity        decimal.Decimal
	Side            string // SideDoador ou SideTomador
	OperationDate   time.Time
	MaturityDate    time.Time
	AnnualRate      decimal.Decimal // em pontos percentuais: "0,05%" -> 0.05
	ReferenceValue  decimal.Decimal
	TransferValue   decimal.Decimal // valor de repasse
	ContractedValue decimal.Decimal
	NetResult       decimal.Decimal
}
