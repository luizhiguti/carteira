package auvp360

import (
	"strings"
	"testing"
)

func tableOf(title string, lbls []string, rows ...[]string) Table {
	tb := Table{Institution: "BTG Investimentos", Title: title, Pages: []int{7}}
	for _, l := range lbls {
		tb.Columns = append(tb.Columns, Column{Label: l})
	}
	for _, r := range rows {
		row := Row{Page: 7}
		for _, c := range r {
			row.Cells = append(row.Cells, Cell{Lines: []Fragment{{Text: c, Size: 8}}})
		}
		tb.Rows = append(tb.Rows, row)
	}
	return tb
}

var acoesLabels = []string{"Ação", "Quantidade", "Preço", "Saldo bruto", "Atualização"}

func TestApplySchemaParsesRow(t *testing.T) {
	r := &Report{}
	err := applySchema(r, "Renda Variável", tableOf("Ações", acoesLabels, []string{"PETR4", "300,00", "38,14", "11.442,00", "11/03/26"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Stocks) != 1 || r.Stocks[0].Ticker != "PETR4" || r.Stocks[0].GrossValue.String() != "11442" {
		t.Errorf("Stocks = %+v", r.Stocks)
	}
}

// Validação de cabeçalho: é assim que se descobre que o layout mudou
// (plan.md, parseRows).
func TestApplySchemaRejectsChangedHeader(t *testing.T) {
	changed := []string{"Ação", "Quantidade", "Preço médio", "Saldo bruto", "Atualização"}
	err := applySchema(&Report{}, "Renda Variável", tableOf("Ações", changed))
	if err == nil || !strings.Contains(err.Error(), "cabeçalho") || !strings.Contains(err.Error(), "Preço médio") {
		t.Errorf("erro = %v, quer erro de cabeçalho citando o rótulo encontrado", err)
	}
}

// Tabela que o parser não conhece falha o import: descartá-la em silêncio
// deixaria o snapshot incompleto.
func TestApplySchemaRejectsUnknownTable(t *testing.T) {
	err := applySchema(&Report{}, "Renda Fixa", tableOf("COE", []string{"Produto", "Saldo"}))
	if err == nil || !strings.Contains(err.Error(), `"COE"`) {
		t.Errorf("erro = %v, quer tabela não suportada", err)
	}
}

// Critério de aceite 4: linha corrompida falha nomeando seção e linha.
func TestApplySchemaCellErrorNamesSectionTableRowColumn(t *testing.T) {
	err := applySchema(&Report{}, "Renda Variável", tableOf("Ações", acoesLabels,
		[]string{"PETR4", "300,00", "38,14", "11.442,00", "11/03/26"},
		[]string{"VALE3", "150,00", "61.20", "9.180,00", "11/03/26"},
	))
	if err == nil {
		t.Fatal("quer erro")
	}
	for _, want := range []string{`"Renda Variável"`, `"Ações"`, "linha 2", `"Preço"`, `"61.20"`, "página 7"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro %q não cita %s", err, want)
		}
	}
}

func TestApplySchemaRejectsImplausibleTicker(t *testing.T) {
	// Um ticker fora do formato B3 é sinal de coluna deslocada.
	err := applySchema(&Report{}, "Renda Variável", tableOf("Ações", acoesLabels,
		[]string{"300,00", "300,00", "38,14", "11.442,00", "11/03/26"}))
	if err == nil || !strings.Contains(err.Error(), "ticker") {
		t.Errorf("erro = %v, quer ticker inválido", err)
	}
}

func TestApplySchemaETFNeedsTickerLine(t *testing.T) {
	lbls := []string{"Ativo Exchange", "Quantidade", "Preço", "Preço Médio", "Custo base", "Saldo", "Atualização"}
	err := applySchema(&Report{}, "Internacional", tableOf("ETF", lbls,
		[]string{"Sem ticker", "1,00", "1,00", "1,00", "1,00", "1,00", "12/03/26"}))
	if err == nil || !strings.Contains(err.Error(), "TICKER | EXCHANGE") {
		t.Errorf("erro = %v, quer erro pela linha TICKER | EXCHANGE ausente", err)
	}
}

func TestApplySchemaStockLendingSide(t *testing.T) {
	lbls := []string{"Ação", "Quantidade", "Posição", "Data da operação", "Data de vencimento", "Taxa ano %",
		"Valor de referência", "Valor de repasse", "Valor contratado", "Resultado líquido"}
	row := []string{"PETR4", "300,00", "Credor", "10/03/26", "12/04/26", "0,05%", "38,14", "0,05", "11.442,00", "0,04"}
	err := applySchema(&Report{}, "Renda Variável", tableOf("Aluguel de Ações", lbls, row))
	if err == nil || !strings.Contains(err.Error(), "Credor") {
		t.Errorf("erro = %v, quer posição inválida (só Doador ou Tomador)", err)
	}
}

var fixedIncomeTestLabels = []string{"Produto Emissor", "Vencimento", "Taxa de aplicação", "Quantidade", "Preço",
	"Saldo líquido", "Saldo bruto", "Atualização"}

func fixedIncomeRow(product string) []string {
	return []string{product, "01/01/29", "12,35% a.a.", "3,40", "742,1180", "2.480,15", "2.523,20", "12/03/26"}
}

// Renda fixa bancária: lista fechada (specs/002). LCA e RDB entram com o tipo
// do título da tabela; um título não previsto falha o import.
func TestApplySchemaBankFixedIncomeClosedList(t *testing.T) {
	for title, kind := range map[string]string{"CDB": KindCDB, "LCA": KindLCA, "RDB": KindRDB} {
		r := &Report{}
		tb := tableOf(title, fixedIncomeTestLabels, fixedIncomeRow(title))
		tb.Rows[0].Cells[0].Lines = append(tb.Rows[0].Cells[0].Lines, Fragment{Text: "BANCO X S.A.", Size: 5.25})
		if err := applySchema(r, "Renda Fixa", tb); err != nil {
			t.Fatalf("%s: %v", title, err)
		}
		if g := r.FixedIncome[0]; g.Kind != kind || g.Series != "" || g.Issuer != "BANCO X S.A." {
			t.Errorf("%s: %+v", title, g)
		}
	}
	err := applySchema(&Report{}, "Renda Fixa", tableOf("LCI", fixedIncomeTestLabels))
	if err == nil || !strings.Contains(err.Error(), `"LCI"`) {
		t.Errorf("erro = %v, quer LCI não suportada", err)
	}
}

// Título público fora do BTG vem com a série nua no título. Só séries
// conhecidas: uma desconhecida falha em vez de virar Tesouro por engano.
func TestApplySchemaBareTesouroSeries(t *testing.T) {
	r := &Report{}
	tb := tableOf("LTN", fixedIncomeTestLabels, fixedIncomeRow("LTN"))
	tb.Rows[0].Cells[0].Lines = append(tb.Rows[0].Cells[0].Lines, Fragment{Text: "BACEN", Size: 5.25})
	if err := applySchema(r, "Renda Fixa", tb); err != nil {
		t.Fatal(err)
	}
	if g := r.FixedIncome[0]; g.Kind != KindTesouroDireto || g.Series != "LTN" {
		t.Errorf("LTN = %+v", g)
	}
	if err := applySchema(&Report{}, "Renda Fixa", tableOf("NTN-F", fixedIncomeTestLabels)); err == nil {
		t.Error("série nua desconhecida aceita")
	}
}

func TestApplySchemaFunds(t *testing.T) {
	lbls := []string{"Produto", "Liquidez", "Preço", "Quantidade de cotas", "Saldo bruto", "Atualização"}
	r := &Report{}
	tb := tableOf("Fundos de Investimento", lbls, []string{"ALFA FUNDO", "D+1", "1,28", "1.187,44", "1.519,92", "12/03/26"})
	if err := applySchema(r, "Fundos de Investimento", tb); err != nil {
		t.Fatal(err)
	}
	if len(r.Funds) != 1 || r.Funds[0].Name != "ALFA FUNDO" || r.Funds[0].Liquidity != "D+1" ||
		r.Funds[0].GrossValue.String() != "1519.92" {
		t.Errorf("Funds = %+v", r.Funds)
	}
	bad := tableOf("Fundos de Investimento", lbls, []string{"ALFA FUNDO", "", "1,28", "1.187,44", "1.519,92", "12/03/26"})
	if err := applySchema(&Report{}, "Fundos de Investimento", bad); err == nil || !strings.Contains(err.Error(), "liquidez") {
		t.Errorf("erro = %v, quer liquidez vazia rejeitada", err)
	}
}
