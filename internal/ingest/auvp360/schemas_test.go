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
