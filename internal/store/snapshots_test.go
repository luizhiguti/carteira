package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/luizhiguti/carteira/internal/store"
	"github.com/luizhiguti/carteira/internal/store/storetest"
)

// Uploads chegam fora de ordem: a série é ordenada por reference_date, nunca
// por imported_at (specs/002, Ordem de chegada).
func TestListActiveSnapshotsOrdersByReferenceDate(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	acc, pf := storetest.SeedAccount, storetest.SeedPortfolioEu

	jun := insertSnapshot(t, db, acc, pf, date(2026, 6, 30))
	insertSnapshot(t, db, acc, pf, date(2026, 3, 31))
	insertSnapshot(t, db, acc, pf, date(2026, 8, 7))
	if _, err := db.Queries.SupersedeSnapshot(ctx, store.SupersedeSnapshotParams{AccountID: acc, ID: jun}); err != nil {
		t.Fatal(err)
	}
	insertSnapshot(t, db, acc, pf, date(2026, 6, 30), withHash("junho-v2"))
	// Outra carteira da mesma account não entra na série.
	insertSnapshot(t, db, acc, storetest.SeedPortfolioMae, date(2026, 5, 15))

	rows, err := db.Queries.ListActiveSnapshots(ctx, store.ListActiveSnapshotsParams{AccountID: acc, PortfolioID: pf})
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{date(2026, 3, 31), date(2026, 6, 30), date(2026, 8, 7)}
	if len(rows) != len(want) {
		t.Fatalf("%d snapshots ativos, esperava %d", len(rows), len(want))
	}
	for i, r := range rows {
		if !r.ReferenceDate.Equal(want[i]) {
			t.Errorf("posição %d: %s, esperava %s", i, r.ReferenceDate.Format(time.DateOnly), want[i].Format(time.DateOnly))
		}
	}
	if rows[1].ID == jun {
		t.Error("o snapshot superseded de junho continua na série")
	}
}

func TestGetPreviousActiveSnapshot(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	acc, pf := storetest.SeedAccount, storetest.SeedPortfolioEu

	mar := insertSnapshot(t, db, acc, pf, date(2026, 3, 31))
	insertSnapshot(t, db, acc, pf, date(2026, 8, 7))

	// Backfill de junho: o anterior é março, não o importado por último.
	prev, err := db.Queries.GetPreviousActiveSnapshot(ctx, store.GetPreviousActiveSnapshotParams{
		AccountID: acc, PortfolioID: pf, ReferenceDate: date(2026, 6, 30),
	})
	if err != nil {
		t.Fatal(err)
	}
	if prev.ID != mar || prev.ContentSha256 != "content-2026-03-31" {
		t.Errorf("anterior a junho: %+v, esperava março", prev)
	}

	_, err = db.Queries.GetPreviousActiveSnapshot(ctx, store.GetPreviousActiveSnapshotParams{
		AccountID: acc, PortfolioID: pf, ReferenceDate: date(2026, 3, 31),
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("nada antes de março: esperava ErrNoRows, veio %v", err)
	}
}

func TestGetSnapshotByFileHashIncludesSuperseded(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	acc, pf := storetest.SeedAccount, storetest.SeedPortfolioEu

	id := insertSnapshot(t, db, acc, pf, date(2026, 3, 31))
	if _, err := db.Queries.SupersedeSnapshot(ctx, store.SupersedeSnapshotParams{AccountID: acc, ID: id}); err != nil {
		t.Fatal(err)
	}
	got, err := db.Queries.GetSnapshotByFileHash(ctx, store.GetSnapshotByFileHashParams{
		AccountID: acc, PortfolioID: pf, FileSha256: "file-2026-03-31",
	})
	if err != nil {
		t.Fatalf("reenvio do arquivo superseded deveria ser achado (409): %v", err)
	}
	if got.ID != id || got.SupersededAt == nil {
		t.Errorf("GetSnapshotByFileHash: %+v", got)
	}

	act, err := db.Queries.GetActiveSnapshotByDate(ctx, store.GetActiveSnapshotByDateParams{
		AccountID: acc, PortfolioID: pf, ReferenceDate: date(2026, 3, 31),
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("sem ativo em março depois do supersede: veio %+v, %v", act, err)
	}

	n, err := db.Queries.SupersedeSnapshot(ctx, store.SupersedeSnapshotParams{AccountID: acc, ID: id})
	if err != nil || n != 0 {
		t.Errorf("supersede repetido: %d linhas, %v; esperava 0", n, err)
	}
}
