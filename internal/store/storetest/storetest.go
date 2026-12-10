// Package storetest dá a cada teste de integração um banco Postgres
// descartável com as migrations aplicadas.
//
// Sem DATABASE_URL o teste faz t.Skip, como o golden do relatório real. Com
// DATABASE_URL definida e o banco fora do ar, o teste falha: quem configurou o
// banco quer saber que ele caiu.
package storetest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx" para o goose
	"github.com/pressly/goose/v3"

	"github.com/luizhiguti/carteira/internal/store"
)

// Seed de 00012_seed.sql.
var (
	SeedAccount      = uuid.MustParse("00000000-0000-4000-8000-000000000001")
	SeedPortfolioEu  = uuid.MustParse("00000000-0000-4000-8000-000000000021")
	SeedPortfolioPai = uuid.MustParse("00000000-0000-4000-8000-000000000022")
	SeedPortfolioMae = uuid.MustParse("00000000-0000-4000-8000-000000000023")
)

// DB é um banco descartável, apagado no fim do teste.
type DB struct {
	Pool       *pgxpool.Pool
	Queries    *store.Queries
	Migrations *goose.Provider // já aplicado até a última versão
}

// New cria o banco, aplica todas as migrations e registra a limpeza.
func New(t testing.TB) *DB {
	t.Helper()
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		t.Skip("DATABASE_URL não definida: teste de integração pulado (make db-up e .env)")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("storetest: DATABASE_URL definida, mas o banco não responde: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })

	name := "carteira_test_" + randomHex(t)
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatalf("storetest: create database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "drop database if exists "+name+" with (force)"); err != nil {
			t.Errorf("storetest: drop database %s: %v", name, err)
		}
	})

	dbURL, err := withDatabase(base, name)
	if err != nil {
		t.Fatalf("storetest: %v", err)
	}

	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("storetest: sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migrationsDir(t)))
	if err != nil {
		t.Fatalf("storetest: goose: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("storetest: migrations up: %v", err)
	}

	pool, err := store.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("storetest: %v", err)
	}
	t.Cleanup(pool.Close)

	return &DB{Pool: pool, Queries: store.New(pool), Migrations: provider}
}

// withDatabase troca o banco do path da URL.
func withDatabase(raw, name string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("DATABASE_URL inválida")
	}
	u.Path = "/" + name
	return u.String(), nil
}

// migrationsDir sobe a partir do diretório do teste até achar o go.mod.
func migrationsDir(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "migrations")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("storetest: go.mod não encontrado acima do diretório do teste")
		}
		dir = parent
	}
}

func randomHex(t testing.TB) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
