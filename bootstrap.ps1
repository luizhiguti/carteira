# Bootstrap do backend (PowerShell para Windows)
# Execute uma vez na raiz do repo:
#   .\bootstrap.ps1 github.com/SEU_USUARIO/carteira
# Ou sem argumentos para usar o módulo padrão.
# O frontend é criado separadamente (ver PASSOS.md, Etapa 2).

param(
    [string]$Module = "github.com/SEU_USUARIO/carteira"
)

$ErrorActionPreference = "Stop"

Write-Host "==> Módulo Go: $Module" -ForegroundColor Cyan
Write-Host "    (passe outro como argumento se quiser: .\bootstrap.ps1 github.com/foo/bar)"

# ---------- estrutura ----------
$directories = @(
    "cmd/api",
    "cmd/spike",
    "internal/domain",
    "internal/ingest/auvp360",
    "internal/store/queries",
    "internal/api",
    "internal/blobstore",
    "migrations",
    "testdata",
    "storage" # Blobstore local, fora do git
)

foreach ($dir in $directories) {
    if (-not (Test-Path $dir)) {
        New-Item -ItemType Directory -Path $dir -Force | Out-Null
    }
}

# ---------- proteção de dados ----------
try {
    git config core.hooksPath scripts/hooks 2>$null
    Write-Host "==> hook pre-commit ativado" -ForegroundColor Green
} catch {
    Write-Host "!! não foi possível ativar o hook (rode 'git init' antes)" -ForegroundColor Yellow
}

# ---------- detecção do go ----------
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    if (Test-Path "C:\Program Files\Go\bin") {
        $env:PATH = "C:\Program Files\Go\bin;$env:PATH"
    }
}
$userGoBin = Join-Path $env:USERPROFILE "go\bin"
if ((Test-Path $userGoBin) -and ($env:PATH -notlike "*$userGoBin*")) {
    $env:PATH = "$userGoBin;$env:PATH"
}

# ---------- go ----------
if (-not (Test-Path "go.mod")) {
    Write-Host "==> Inicializando módulo Go..." -ForegroundColor Cyan
    go mod init $Module
}

Write-Host "==> Baixando dependências Go..." -ForegroundColor Cyan
go get github.com/ledongthuc/pdf
go get github.com/shopspring/decimal
go get github.com/jackc/pgx/v5
go get github.com/google/uuid
go get golang.org/x/crypto/bcrypt

# NÃO rode `go mod tidy` aqui. Nenhum código importa essas libs ainda, então
# tidy removeria todas de volta. Rode depois que houver código de verdade.

# ---------- ferramentas ----------
Write-Host "==> Instalando goose e sqlc..." -ForegroundColor Cyan
go install github.com/pressly/goose/v3/cmd/goose@latest
go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest

# ---------- placeholder pro spike compilar ----------
if (-not (Test-Path "cmd/spike/main.go")) {
    $spikeContent = @"
package main

import "fmt"

// Descartável. Ver specs/001-ingest-auvp360/plan.md, Fase 0.
// Apagar quando o parser de verdade existir.
func main() {
	fmt.Println("spike vazio — execute a Fase 0")
}
"@
    Set-Content -Path "cmd/spike/main.go" -Value $spikeContent -Encoding utf8
}

if (-not (Test-Path ".env") -and (Test-Path ".env.example")) {
    Copy-Item ".env.example" ".env"
    Write-Host "==> Criado arquivo .env a partir de .env.example" -ForegroundColor Green
}

Write-Host ""
Write-Host "==> Pronto." -ForegroundColor Green
Write-Host "    Faltam 2 coisas manuais:"
Write-Host "      1. Copiar o PDF do relatório para testdata/ (ele é gitignored)"
Write-Host "      2. Garantir que `$(go env GOPATH)/bin está no PATH"
Write-Host ""
Write-Host "    Depois: .\task.ps1 db-up (ou make db-up) && ver PASSOS.md"
