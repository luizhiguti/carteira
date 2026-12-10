package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/luizhiguti/carteira/internal/store"
	"github.com/luizhiguti/carteira/internal/store/storetest"
)

// Valores fictícios (ADR 0004): nenhum número aqui vem de carteira real.

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func dec(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func ptr[T any](v T) *T { return &v }

// otherAccount cria uma segunda account com uma carteira, para os testes de
// isolamento.
func otherAccount(t *testing.T, db *storetest.DB) (account, portfolio uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := db.Pool.QueryRow(ctx, `insert into accounts (name) values ('Outra') returning id`).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx,
		`insert into portfolios (account_id, name) values ($1, 'Outra carteira') returning id`, account,
	).Scan(&portfolio); err != nil {
		t.Fatal(err)
	}
	return account, portfolio
}

type snapOpt func(*store.InsertSnapshotParams)

func withHash(h string) snapOpt { return func(p *store.InsertSnapshotParams) { p.FileSha256 = h } }

// insertSnapshot grava um snapshot fictício na carteira, com hash de arquivo
// derivado da data se não for dado.
func insertSnapshot(t *testing.T, db *storetest.DB, account, portfolio uuid.UUID, ref time.Time, opts ...snapOpt) uuid.UUID {
	t.Helper()
	p := store.InsertSnapshotParams{
		AccountID:     account,
		PortfolioID:   portfolio,
		ReferenceDate: ref,
		SourceID:      "AUVP_360",
		FileSha256:    "file-" + ref.Format("2006-01-02"),
		ContentSha256: "content-" + ref.Format("2006-01-02"),
		FileName:      "relatorio.pdf",
		StorageKey:    "teste/" + ref.Format("2006-01-02") + ".pdf",
		TotalGross:    dec(t, "1000.00"),
	}
	for _, o := range opts {
		o(&p)
	}
	row, err := db.Queries.InsertSnapshot(context.Background(), p)
	if err != nil {
		t.Fatalf("InsertSnapshot %s: %v", ref.Format("2006-01-02"), err)
	}
	return row.ID
}

func upsertInstitution(t *testing.T, db *storetest.DB, slug string) uuid.UUID {
	t.Helper()
	id, err := db.Queries.UpsertInstitution(context.Background(), store.UpsertInstitutionParams{Slug: slug, Name: slug})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func upsertAsset(t *testing.T, db *storetest.DB, key, name string) uuid.UUID {
	t.Helper()
	id, err := db.Queries.UpsertAsset(context.Background(), store.UpsertAssetParams{
		AssetKey: key, Name: name, Market: "RENDA_VARIAVEL", AssetType: "ACAO", Currency: "BRL",
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// pgCode devolve o SQLSTATE de um erro do Postgres, ou "" se não for um.
func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

const (
	foreignKeyViolation = "23503"
	uniqueViolation     = "23505"
)
