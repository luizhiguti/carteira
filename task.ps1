# PowerShell Task Runner — Espelho do Makefile para Windows PowerShell
# Uso: .\task.ps1 <comando>

param(
    [Parameter(Position=0)]
    [string]$Target = "help",
    [Parameter(ValueFromRemainingArguments=$true)]
    [string[]]$ExtraArgs
)

$ErrorActionPreference = "Stop"

# Carregar variáveis do .env se existir
if (Test-Path ".env") {
    Get-Content ".env" | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line.Contains("=")) {
            $parts = $line.Split("=", 2)
            $key = $parts[0].Trim()
            $val = $parts[1].Trim().Trim('"').Trim("'")
            [System.Environment]::SetEnvironmentVariable($key, $val, "Process")
        }
    }
}

# Auto-detect Go se ainda não estiver no PATH da sessão
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    if (Test-Path "C:\Program Files\Go\bin") {
        $env:PATH = "C:\Program Files\Go\bin;$env:PATH"
    }
}
$userGoBin = Join-Path $env:USERPROFILE "go\bin"
if ((Test-Path $userGoBin) -and ($env:PATH -notlike "*$userGoBin*")) {
    $env:PATH = "$userGoBin;$env:PATH"
}

function Show-Help {
    Write-Host "Comandos disponíveis (espelho do Makefile):" -ForegroundColor Cyan
    Write-Host "  .\task.ps1 db-up         - Sobe o Postgres e aguarda ficar pronto"
    Write-Host "  .\task.ps1 db-down       - Derruba o Postgres (mantém volume)"
    Write-Host "  .\task.ps1 db-logs       - Exibe logs do Postgres"
    Write-Host "  .\task.ps1 migrate       - Aplica migrations com goose"
    Write-Host "  .\task.ps1 migrate-down  - Desfaz a última migration"
    Write-Host "  .\task.ps1 sqlc          - Regenera queries tipadas com sqlc"
    Write-Host "  .\task.ps1 test          - Roda a suite de testes (go test ./... -race)"
    Write-Host "  .\task.ps1 golden        - Regenera golden files (go test ./internal/ingest/... -update)"
    Write-Host "  .\task.ps1 pdfdump      - Texto do PDF com dígitos mascarados (ex.: .\task.ps1 pdfdump -lines -page 15 testdata/real.pdf)"
    Write-Host "  .\task.ps1 api           - Sobe a API Go (go run ./cmd/api)"
    Write-Host "  .\task.ps1 web           - Sobe o frontend Next.js (npm run dev na pasta web)"
    Write-Host "  .\task.ps1 dev           - Sobe db + api (abra outro terminal para web)"
}

switch ($Target.ToLower()) {
    "help" {
        Show-Help
    }
    "db-up" {
        docker compose up -d db
        Write-Host "Aguardando Postgres inicializar..." -ForegroundColor Yellow
        $ready = $false
        for ($i = 0; $i -lt 30; $i++) {
            $check = docker compose exec -T db pg_isready -U carteira -d carteira 2>$null
            if ($LASTEXITCODE -eq 0) {
                $ready = $true
                break
            }
            Start-Sleep -Seconds 1
        }
        if ($ready) {
            Write-Host "db pronto em localhost:5433" -ForegroundColor Green
        } else {
            Write-Host "Aviso: timeout esperando pg_isready" -ForegroundColor Yellow
        }
    }
    "db-down" {
        docker compose down
    }
    "db-logs" {
        docker compose logs -f db
    }
    "migrate" {
        $dbUrl = $env:DATABASE_URL
        if (-not $dbUrl) {
            $dbUrl = "postgres://carteira:carteira@localhost:5433/carteira?sslmode=disable"
        }
        goose -dir migrations postgres "$dbUrl" up
    }
    "migrate-down" {
        $dbUrl = $env:DATABASE_URL
        if (-not $dbUrl) {
            $dbUrl = "postgres://carteira:carteira@localhost:5433/carteira?sslmode=disable"
        }
        goose -dir migrations postgres "$dbUrl" down
    }
    "sqlc" {
        sqlc generate
    }
    "test" {
        go test ./... -race
    }
    "golden" {
        go test ./internal/ingest/... -update
    }
    "pdfdump" {
        $dumpArgs = if ($ExtraArgs.Count -gt 0) { $ExtraArgs } else { @("testdata/fixture-sintetica.pdf") }
        go run ./cmd/pdfdump @dumpArgs
    }
    "api" {
        go run ./cmd/api
    }
    "web" {
        Push-Location web
        try {
            npm run dev
        } finally {
            Pop-Location
        }
    }
    "dev" {
        & $PSCommandPath db-up
        & $PSCommandPath api
    }
    default {
        Write-Host "Comando desconhecido: $Target" -ForegroundColor Red
        Show-Help
        exit 1
    }
}
