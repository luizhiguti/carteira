package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/luizhiguti/carteira/internal/store"
	"github.com/luizhiguti/carteira/internal/store/storetest"
)

// Dinheiro nunca é float: numeric ida e volta por decimal.Decimal sem perder
// uma casa. 14 casas em quantidade (cripto), 8 em valores.
func TestPositionsDecimalRoundTrip(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	acc := storetest.SeedAccount
	snap := insertSnapshot(t, db, acc, storetest.SeedPortfolioEu, date(2026, 3, 31))
	inst := upsertInstitution(t, db, "CORRETORA_FICTICIA")
	asset, err := db.Queries.UpsertAsset(ctx, store.UpsertAssetParams{
		AssetKey: "CRYPTO:TST", Ticker: ptr("TST"), Name: "TST TESTCOIN (TST)",
		Market: "CRIPTO", AssetType: "CRIPTO", Currency: "BRL",
	})
	if err != nil {
		t.Fatal(err)
	}

	qty := dec(t, "0.12345678901234")
	gross := dec(t, "123456789012.12345678")
	cost := dec(t, "0.00000001")
	if _, err := db.Queries.InsertPositions(ctx, []store.InsertPositionsParams{{
		AccountID: acc, SnapshotID: snap, AssetID: asset, InstitutionID: inst,
		Quantity: qty, GrossValue: gross,
		CostBasis: decimal.NullDecimal{Decimal: cost, Valid: true},
		PricedAt:  date(2026, 3, 31),
	}}); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Queries.ListPositions(ctx, store.ListPositionsParams{AccountID: acc, SnapshotID: snap})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("%d posições, esperava 1", len(rows))
	}
	r := rows[0]
	if !r.Quantity.Equal(qty) || r.Quantity.String() != "0.12345678901234" {
		t.Errorf("quantidade: %s", r.Quantity)
	}
	if !r.GrossValue.Equal(gross) || r.GrossValue.String() != "123456789012.12345678" {
		t.Errorf("saldo bruto: %s", r.GrossValue)
	}
	if !r.CostBasis.Valid || !r.CostBasis.Decimal.Equal(cost) {
		t.Errorf("custo: %+v", r.CostBasis)
	}
	if r.Price.Valid || r.NetValue.Valid || r.AvgPrice.Valid {
		t.Errorf("colunas não informadas deveriam ser nulas: %+v", r)
	}
}

func TestListPositionsJoinsAssetAndInstitution(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	acc := storetest.SeedAccount
	snap := insertSnapshot(t, db, acc, storetest.SeedPortfolioEu, date(2026, 3, 31))
	inst := upsertInstitution(t, db, "BANCO_FICTICIO")
	fund, err := db.Queries.UpsertAsset(ctx, store.UpsertAssetParams{
		AssetKey: "FUNDO:FUNDO_FICTICIO_RF", Name: "FUNDO FICTÍCIO RF",
		Market: "FUNDOS", AssetType: "FUNDO", Currency: "BRL",
	})
	if err != nil {
		t.Fatal(err)
	}
	cash, err := db.Queries.UpsertAsset(ctx, store.UpsertAssetParams{
		AssetKey: "CC:BANCO_FICTICIO", Name: "Conta corrente",
		Market: "CONTA_CORRENTE", AssetType: "CONTA_CORRENTE", Currency: "BRL",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Queries.InsertPositions(ctx, []store.InsertPositionsParams{
		{
			AccountID: acc, SnapshotID: snap, AssetID: fund, InstitutionID: inst,
			Quantity: dec(t, "10"), GrossValue: dec(t, "200.00"),
			PricedAt: date(2026, 3, 31), RedemptionText: ptr("D+1"),
		},
		{
			AccountID: acc, SnapshotID: snap, AssetID: cash, InstitutionID: inst,
			Quantity: dec(t, "1"), GrossValue: dec(t, "50.00"),
			PricedAt: date(2026, 3, 31), Inferred: true,
		},
	}); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Queries.ListPositions(ctx, store.ListPositionsParams{AccountID: acc, SnapshotID: snap})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("%d posições, esperava 2", len(rows))
	}
	f, c := rows[0], rows[1] // maior saldo primeiro
	if f.AssetKey != "FUNDO:FUNDO_FICTICIO_RF" || f.RedemptionText == nil || *f.RedemptionText != "D+1" || f.Inferred {
		t.Errorf("fundo: %+v", f)
	}
	if c.AssetKey != "CC:BANCO_FICTICIO" || !c.Inferred || c.InstitutionSlug != "BANCO_FICTICIO" {
		t.Errorf("conta corrente inferida: %+v", c)
	}
}

// Referência global: a mesma chave resolve para a mesma linha, sem
// sobrescrever atributos (specs/002, plan: ponto aberto para a Etapa 6).
func TestUpsertReferenceIsIdempotent(t *testing.T) {
	db := storetest.New(t)
	a1 := upsertAsset(t, db, "BR:TEST3", "NOME ORIGINAL")
	a2 := upsertAsset(t, db, "BR:TEST3", "NOME NOVO")
	if a1 != a2 {
		t.Errorf("mesma asset_key, ids diferentes: %s, %s", a1, a2)
	}
	var name string
	if err := db.Pool.QueryRow(context.Background(), `select name from assets where id = $1`, a1).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "NOME ORIGINAL" {
		t.Errorf("upsert sobrescreveu o nome: %q", name)
	}
	if i1, i2 := upsertInstitution(t, db, "BANCO_FICTICIO"), upsertInstitution(t, db, "BANCO_FICTICIO"); i1 != i2 {
		t.Errorf("mesmo slug, ids diferentes: %s, %s", i1, i2)
	}
}

// Com o account_id de outra account, nenhuma leitura enxerga nada e nenhuma
// escrita pega (CLAUDE.md, escopo por account_id; specs/003, 404 e não 403).
func TestReadsAreIsolatedByAccount(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	acc, pf := storetest.SeedAccount, storetest.SeedPortfolioEu
	other, _ := otherAccount(t, db)

	snap := insertSnapshot(t, db, acc, pf, date(2026, 3, 31))
	asset := upsertAsset(t, db, "BR:TEST3", "TEST3")
	inst := upsertInstitution(t, db, "BANCO_FICTICIO")
	if _, err := db.Queries.InsertPositions(ctx, []store.InsertPositionsParams{{
		AccountID: acc, SnapshotID: snap, AssetID: asset, InstitutionID: inst,
		Quantity: dec(t, "100"), GrossValue: dec(t, "1000.00"), PricedAt: date(2026, 3, 30),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Queries.InsertStockLendingContracts(ctx, []store.InsertStockLendingContractsParams{{
		AccountID: acc, SnapshotID: snap, AssetID: asset, InstitutionID: inst,
		Quantity: dec(t, "50"), Side: "DOADOR",
		OperationDate: date(2026, 1, 5), MaturityDate: date(2026, 6, 5),
		TransferValue: decimal.NullDecimal{Decimal: dec(t, "0.10"), Valid: true},
		NetResult:     dec(t, "0.08"),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Queries.InsertImportWarnings(ctx, []store.InsertImportWarningsParams{{
		AccountID: acc, SnapshotID: snap, Code: "S1", Message: "aviso fictício",
	}}); err != nil {
		t.Fatal(err)
	}

	// Sanidade: a dona enxerga tudo.
	if ls, err := db.Queries.ListStockLendingContracts(ctx, store.ListStockLendingContractsParams{AccountID: acc, SnapshotID: snap}); err != nil || len(ls) != 1 || !ls[0].TransferValue.Valid {
		t.Fatalf("dona deveria ver o aluguel com repasse: %+v, %v", ls, err)
	}

	noRows := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s com outra account: esperava ErrNoRows, veio %v", name, err)
		}
	}
	empty := func(name string, n int, err error) {
		t.Helper()
		if err != nil || n != 0 {
			t.Errorf("%s com outra account: %d linhas, %v; esperava 0", name, n, err)
		}
	}

	_, err := db.Queries.GetPortfolio(ctx, store.GetPortfolioParams{AccountID: other, ID: pf})
	noRows("GetPortfolio", err)
	_, err = db.Queries.GetSnapshot(ctx, store.GetSnapshotParams{AccountID: other, ID: snap})
	noRows("GetSnapshot", err)
	_, err = db.Queries.GetSnapshotByFileHash(ctx, store.GetSnapshotByFileHashParams{AccountID: other, PortfolioID: pf, FileSha256: "file-2026-03-31"})
	noRows("GetSnapshotByFileHash", err)
	_, err = db.Queries.GetActiveSnapshotByDate(ctx, store.GetActiveSnapshotByDateParams{AccountID: other, PortfolioID: pf, ReferenceDate: date(2026, 3, 31)})
	noRows("GetActiveSnapshotByDate", err)
	_, err = db.Queries.GetPreviousActiveSnapshot(ctx, store.GetPreviousActiveSnapshotParams{AccountID: other, PortfolioID: pf, ReferenceDate: date(2026, 12, 31)})
	noRows("GetPreviousActiveSnapshot", err)

	pfs, err := db.Queries.ListPortfolios(ctx, other)
	if err != nil || len(pfs) != 1 || pfs[0].ID == pf {
		t.Errorf("ListPortfolios com outra account deveria ver só a carteira dela: %+v, %v", pfs, err)
	}
	ss, err := db.Queries.ListActiveSnapshots(ctx, store.ListActiveSnapshotsParams{AccountID: other, PortfolioID: pf})
	empty("ListActiveSnapshots", len(ss), err)
	ps, err := db.Queries.ListPositions(ctx, store.ListPositionsParams{AccountID: other, SnapshotID: snap})
	empty("ListPositions", len(ps), err)
	ls, err := db.Queries.ListStockLendingContracts(ctx, store.ListStockLendingContractsParams{AccountID: other, SnapshotID: snap})
	empty("ListStockLendingContracts", len(ls), err)
	ws, err := db.Queries.ListImportWarnings(ctx, store.ListImportWarningsParams{AccountID: other, SnapshotID: snap})
	empty("ListImportWarnings", len(ws), err)

	n, err := db.Queries.SupersedeSnapshot(ctx, store.SupersedeSnapshotParams{AccountID: other, ID: snap})
	empty("SupersedeSnapshot", int(n), err)

	// E o snapshot da dona continua ativo.
	got, err := db.Queries.GetSnapshot(ctx, store.GetSnapshotParams{AccountID: acc, ID: snap})
	if err != nil || got.SupersededAt != nil {
		t.Errorf("snapshot da dona foi afetado: %+v, %v", got, err)
	}
}
