#!/usr/bin/env bash
set -euo pipefail

# Bootstrap do backend. Rode uma vez, na raiz do repo:
#   bash bootstrap.sh github.com/SEU_USUARIO/carteira
# O frontend é criado separadamente (ver PASSOS.md, Etapa 2).

MODULE="${1:-github.com/SEU_USUARIO/carteira}"

echo "==> Módulo Go: $MODULE"
echo "    (passe outro como argumento se quiser: ./bootstrap.sh github.com/foo/bar)"

# ---------- estrutura ----------
mkdir -p cmd/api cmd/spike
mkdir -p internal/domain
mkdir -p internal/ingest/auvp360
mkdir -p internal/store/queries
mkdir -p internal/api
mkdir -p internal/blobstore
mkdir -p migrations
mkdir -p testdata
mkdir -p storage          # Blobstore local, fora do git

# ---------- proteção de dados ----------
git config core.hooksPath scripts/hooks 2>/dev/null \
  && echo "==> hook pre-commit ativado" \
  || echo "!! não foi possível ativar o hook (rode 'git init' antes)"

# ---------- detecção do go no Windows ----------
if ! command -v go >/dev/null 2>&1; then
  if [ -d "/c/Program Files/Go/bin" ]; then
    export PATH="/c/Program Files/Go/bin:$PATH"
  fi
fi
if command -v go >/dev/null 2>&1; then
  GOPATH_BIN="$(go env GOPATH 2>/dev/null)/bin"
  if [ -n "$GOPATH_BIN" ]; then
    export PATH="$GOPATH_BIN:$PATH"
  fi
fi

# ---------- go ----------
if [ ! -f go.mod ]; then
  go mod init "$MODULE"
fi

go get github.com/ledongthuc/pdf
go get github.com/shopspring/decimal
go get github.com/jackc/pgx/v5
go get github.com/google/uuid
go get golang.org/x/crypto/bcrypt

# NÃO rode `go mod tidy` aqui. Nenhum código importa essas libs ainda, então
# tidy removeria todas de volta. Rode depois que houver código de verdade.

# ---------- ferramentas ----------
echo "==> Instalando goose e sqlc em \$(go env GOPATH)/bin"
go install github.com/pressly/goose/v3/cmd/goose@latest
go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest

# ---------- placeholder pro spike compilar ----------
if [ ! -f cmd/spike/main.go ]; then
cat > cmd/spike/main.go << 'GO'
package main

import "fmt"

// Descartável. Ver specs/001-ingest-auvp360/plan.md, Fase 0.
// Apagar quando o parser de verdade existir.
func main() {
	fmt.Println("spike vazio — peça ao Claude Code para implementar a Fase 0")
}
GO
fi

cp -n .env.example .env 2>/dev/null || true

echo
echo "==> Pronto."
echo "    Faltam 2 coisas manuais:"
echo "      1. Copiar o PDF do relatório para testdata/ (ele é gitignored)"
echo "      2. Garantir que \$(go env GOPATH)/bin está no PATH"
echo
echo "    Depois: make db-up && ver PASSOS.md"
