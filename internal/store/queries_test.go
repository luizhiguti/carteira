package store

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Lint de escopo sobre internal/store/queries (ADR 0003, mitigação do
// account_id denormalizado; CLAUDE.md, regras inegociáveis). Roda sem banco.

// clientTables são as tabelas com dado de cliente. assets e institutions são
// referência global, sources é o registro de parsers. users fica de fora: o
// login procura por e-mail antes de existir account — a query de auth da
// Etapa 7 vai precisar de exceção explícita aqui, não de um furo silencioso.
var clientTables = map[string]bool{
	"accounts":                true,
	"memberships":             true,
	"portfolios":              true,
	"snapshots":               true,
	"positions":               true,
	"stock_lending_contracts": true,
	"import_warnings":         true,
}

var (
	reQueryName  = regexp.MustCompile(`(?m)^--\s*name:\s*(\w+)\s+:\w+`)
	reTableRef   = regexp.MustCompile(`\b(?:from|join|into|update)\s+(\w+)`)
	reInsertCols = regexp.MustCompile(`^insert\s+into\s+\w+\s*\(([^)]*)\)`)
	reWhere      = regexp.MustCompile(`\bwhere\b([\s\S]*)`)
	reAccountID  = regexp.MustCompile(`\baccount_id\b`)
	reSum        = regexp.MustCompile(`\bsum\s*\(`)
	rePortfolio  = regexp.MustCompile(`\b(?:portfolio_id|snapshot_id)\b`)
	reLineComm   = regexp.MustCompile(`--[^\n]*`)
	reSpaces     = regexp.MustCompile(`\s+`)
)

type query struct {
	file, name, sql string
}

// lintQuery devolve as violações de escopo de uma query, já sem comentários e
// em minúsculas.
func lintQuery(sql string) []string {
	var out []string
	client := false
	for _, m := range reTableRef.FindAllStringSubmatch(sql, -1) {
		if clientTables[m[1]] {
			client = true
		}
	}
	if client {
		if cols := reInsertCols.FindStringSubmatch(sql); cols != nil {
			if !reAccountID.MatchString(cols[1]) {
				out = append(out, "insert em tabela de cliente sem account_id nas colunas")
			}
		} else if w := reWhere.FindStringSubmatch(sql); w == nil || !reAccountID.MatchString(w[1]) {
			out = append(out, "tabela de cliente sem account_id no where")
		}
	}
	if reSum.MatchString(sql) {
		if w := reWhere.FindStringSubmatch(sql); w == nil || !rePortfolio.MatchString(w[1]) {
			out = append(out, "sum sem portfolio_id ou snapshot_id no where: carteiras nunca são somadas")
		}
	}
	return out
}

// normalize tira comentários e colapsa espaço, em minúsculas.
func normalize(sql string) string {
	sql = reLineComm.ReplaceAllString(sql, "")
	return strings.TrimSpace(reSpaces.ReplaceAllString(strings.ToLower(sql), " "))
}

func loadQueries(t *testing.T) []query {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("queries", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("nenhum arquivo em internal/store/queries")
	}
	var qs []query
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		locs := reQueryName.FindAllStringSubmatchIndex(src, -1)
		for i, loc := range locs {
			end := len(src)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			qs = append(qs, query{
				file: filepath.Base(f),
				name: src[loc[2]:loc[3]],
				sql:  normalize(src[loc[1]:end]),
			})
		}
	}
	return qs
}

func TestQueriesAreScopedByAccount(t *testing.T) {
	qs := loadQueries(t)
	for _, q := range qs {
		for _, v := range lintQuery(q.sql) {
			t.Errorf("%s %s: %s", q.file, q.name, v)
		}
	}
	t.Logf("%d queries verificadas", len(qs))
}

// O lint em si: casos que precisam ser pegos e casos que precisam passar.
func TestLintQuery(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		bad  bool
	}{
		{"select escopado", "select id from snapshots where account_id = $1 and id = $2", false},
		{"select com alias", "select p.id from positions p join assets a on a.id = p.asset_id where p.account_id = $1", false},
		{"select sem where", "select id from portfolios", true},
		{"where sem account_id", "select id from snapshots where portfolio_id = $1", true},
		{"account_id só no select", "select account_id from snapshots where id = $1", true},
		{"join em tabela de cliente", "select a.id from assets a join positions p on p.asset_id = a.id where a.id = $1", true},
		{"update escopado", "update snapshots set superseded_at = now() where account_id = $1 and id = $2", false},
		{"update sem escopo", "update snapshots set superseded_at = now() where id = $1", true},
		{"delete sem escopo", "delete from positions where snapshot_id = $1", true},
		{"insert com account_id", "insert into positions (account_id, snapshot_id) values ($1, $2)", false},
		{"insert sem account_id", "insert into positions (snapshot_id, asset_id) values ($1, $2)", true},
		{"referência global", "select id from assets where asset_key = $1", false},
		{"insert global", "insert into institutions (slug, name) values ($1, $2) on conflict (slug) do update set slug = excluded.slug returning id", false},
		{"sum por carteira", "select sum(p.gross_value) from positions p join snapshots s on s.id = p.snapshot_id where p.account_id = $1 and s.portfolio_id = $2", false},
		{"sum só por account", "select sum(gross_value) from positions where account_id = $1", true},
	}
	for _, c := range cases {
		got := lintQuery(normalize(c.sql))
		if bad := len(got) > 0; bad != c.bad {
			t.Errorf("%s: violações %v, esperava violação = %v", c.name, got, c.bad)
		}
	}
}
