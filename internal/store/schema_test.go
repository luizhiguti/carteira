package store_test

import (
	"context"
	"testing"

	"github.com/luizhiguti/carteira/internal/store"
	"github.com/luizhiguti/carteira/internal/store/storetest"
)

// Testes do schema das migrations (specs/002): ida e volta, seed, FKs
// compostas e índices únicos.

func TestMigrationsRoundTrip(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()

	if _, err := db.Migrations.DownTo(ctx, 0); err != nil {
		t.Fatalf("down até zero: %v", err)
	}
	var tables int
	if err := db.Pool.QueryRow(ctx,
		`select count(*) from information_schema.tables
		  where table_schema = 'public' and table_name <> 'goose_db_version'`,
	).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Errorf("down até zero deixou %d tabelas", tables)
	}

	if _, err := db.Migrations.Up(ctx); err != nil {
		t.Fatalf("up de novo: %v", err)
	}
	ps, err := db.Queries.ListPortfolios(ctx, storetest.SeedAccount)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 3 {
		t.Errorf("seed depois do round trip: %d carteiras, esperava 3", len(ps))
	}
}

func TestSeed(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()

	ps, err := db.Queries.ListPortfolios(ctx, storetest.SeedAccount)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range ps {
		got[p.ID.String()] = p.Name
		if p.TargetCadence != "MONTHLY" {
			t.Errorf("carteira %s: cadência %q", p.Name, p.TargetCadence)
		}
	}
	want := map[string]string{
		storetest.SeedPortfolioEu.String():  "Eu",
		storetest.SeedPortfolioPai.String(): "Pai",
		storetest.SeedPortfolioMae.String(): "Mãe",
	}
	for id, name := range want {
		if got[id] != name {
			t.Errorf("carteira %s: %q, esperava %q", id, got[id], name)
		}
	}

	src, err := db.Queries.GetSource(ctx, "AUVP_360")
	if err != nil {
		t.Fatalf("fonte AUVP_360: %v", err)
	}
	if src.ParserID != "auvp360" || !src.Enabled {
		t.Errorf("fonte AUVP_360: %+v", src)
	}

	// Repositório público: o seed não pode ter credencial que funcione.
	rows, err := db.Pool.Query(ctx,
		`select u.email, u.password_hash, m.role from users u
		   join memberships m on m.user_id = u.id
		  where m.account_id = $1`, storetest.SeedAccount)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n, owners := 0, 0
	for rows.Next() {
		var email, hash, role string
		if err := rows.Scan(&email, &hash, &role); err != nil {
			t.Fatal(err)
		}
		n++
		if role == "owner" {
			owners++
		}
		if hash != "!" {
			t.Errorf("usuário %s: password_hash do seed deveria ser '!'", email)
		}
		if len(email) < len(".invalid") || email[len(email)-len(".invalid"):] != ".invalid" {
			t.Errorf("usuário %s: e-mail do seed deveria ser .invalid", email)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 3 || owners != 1 {
		t.Errorf("memberships do seed: %d usuários, %d owners; esperava 3 e 1", n, owners)
	}
}

// O account_id denormalizado é garantido pelo banco, não pelo chamador.
func TestCompositeForeignKeys(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	other, otherPortfolio := otherAccount(t, db)

	t.Run("snapshot com account de outra carteira", func(t *testing.T) {
		_, err := db.Queries.InsertSnapshot(ctx, store.InsertSnapshotParams{
			AccountID:     storetest.SeedAccount,
			PortfolioID:   otherPortfolio,
			ReferenceDate: date(2026, 3, 31),
			SourceID:      "AUVP_360",
			FileSha256:    "x", ContentSha256: "x", FileName: "x.pdf", StorageKey: "x",
			TotalGross: dec(t, "1"),
		})
		if pgCode(err) != foreignKeyViolation {
			t.Errorf("esperava violação de FK, veio %v", err)
		}
	})

	snap := insertSnapshot(t, db, storetest.SeedAccount, storetest.SeedPortfolioEu, date(2026, 3, 31))
	asset := upsertAsset(t, db, "BR:TEST3", "TEST3")
	inst := upsertInstitution(t, db, "BANCO_FICTICIO")

	t.Run("posição com account diferente do snapshot", func(t *testing.T) {
		_, err := db.Queries.InsertPositions(ctx, []store.InsertPositionsParams{{
			AccountID: other, SnapshotID: snap, AssetID: asset, InstitutionID: inst,
			Quantity: dec(t, "1"), GrossValue: dec(t, "1"), PricedAt: date(2026, 3, 30),
		}})
		if pgCode(err) != foreignKeyViolation {
			t.Errorf("esperava violação de FK, veio %v", err)
		}
	})

	t.Run("aluguel com account diferente do snapshot", func(t *testing.T) {
		_, err := db.Queries.InsertStockLendingContracts(ctx, []store.InsertStockLendingContractsParams{{
			AccountID: other, SnapshotID: snap, AssetID: asset, InstitutionID: inst,
			Quantity: dec(t, "1"), Side: "DOADOR",
			OperationDate: date(2026, 1, 5), MaturityDate: date(2026, 6, 5),
			NetResult: dec(t, "0.01"),
		}})
		if pgCode(err) != foreignKeyViolation {
			t.Errorf("esperava violação de FK, veio %v", err)
		}
	})

	t.Run("warning com account diferente do snapshot", func(t *testing.T) {
		_, err := db.Queries.InsertImportWarnings(ctx, []store.InsertImportWarningsParams{{
			AccountID: other, SnapshotID: snap, Code: "S1", Message: "x",
		}})
		if pgCode(err) != foreignKeyViolation {
			t.Errorf("esperava violação de FK, veio %v", err)
		}
	})
}

func TestUniqueIndexes(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	ref := date(2026, 4, 30)
	first := insertSnapshot(t, db, storetest.SeedAccount, storetest.SeedPortfolioEu, ref)

	t.Run("dois ativos na mesma data", func(t *testing.T) {
		_, err := db.Queries.InsertSnapshot(ctx, store.InsertSnapshotParams{
			AccountID: storetest.SeedAccount, PortfolioID: storetest.SeedPortfolioEu,
			ReferenceDate: ref, SourceID: "AUVP_360",
			FileSha256: "outro-arquivo", ContentSha256: "c", FileName: "b.pdf", StorageKey: "b",
			TotalGross: dec(t, "1"),
		})
		if pgCode(err) != uniqueViolation {
			t.Errorf("esperava violação de unicidade, veio %v", err)
		}
	})

	t.Run("supersede libera a data", func(t *testing.T) {
		n, err := db.Queries.SupersedeSnapshot(ctx, store.SupersedeSnapshotParams{AccountID: storetest.SeedAccount, ID: first})
		if err != nil || n != 1 {
			t.Fatalf("SupersedeSnapshot: %d linhas, %v", n, err)
		}
		insertSnapshot(t, db, storetest.SeedAccount, storetest.SeedPortfolioEu, ref, withHash("outro-arquivo"))
	})

	t.Run("mesmo arquivo na mesma carteira, mesmo superseded", func(t *testing.T) {
		_, err := db.Queries.InsertSnapshot(ctx, store.InsertSnapshotParams{
			AccountID: storetest.SeedAccount, PortfolioID: storetest.SeedPortfolioEu,
			ReferenceDate: date(2026, 5, 31), SourceID: "AUVP_360",
			FileSha256: "file-2026-04-30", ContentSha256: "c", FileName: "a.pdf", StorageKey: "a",
			TotalGross: dec(t, "1"),
		})
		if pgCode(err) != uniqueViolation {
			t.Errorf("esperava violação de unicidade, veio %v", err)
		}
	})

	t.Run("mesmo arquivo em outra carteira", func(t *testing.T) {
		insertSnapshot(t, db, storetest.SeedAccount, storetest.SeedPortfolioPai, ref)
	})
}
