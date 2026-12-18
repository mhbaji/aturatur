# Build aturatur.exe (single file, no console window, icon embedded).
# Run from the project folder:  .\build.ps1
# If PowerShell blocks scripts:  powershell -ExecutionPolicy Bypass -File .\build.ps1

function Step($name, [scriptblock]$cmd, [switch]$Optional) {
    Write-Host "==> $name" -ForegroundColor Cyan
    & $cmd
    if ($LASTEXITCODE -ne 0) {
        if ($Optional) {
            Write-Host "!! $name failed (skipped, not required)" -ForegroundColor Yellow
        } else {
            Write-Host "!! FAILED at step: $name (exit code $LASTEXITCODE)" -ForegroundColor Red
            exit 1
        }
    }
}

Set-Location $PSScriptRoot

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "Go is not installed or not in PATH. Install Go 1.22+ from https://go.dev/dl then reopen PowerShell." -ForegroundColor Red
    exit 1
}
go version

# 1. Fetch dependencies and create go.sum (needs internet, first run only)
Step "go mod tidy" { go mod tidy }

# 2. Embed icon + manifest (optional: the build still works without it, just no icon)
Step "embed icon (go-winres)" {
    go run github.com/tc-hib/go-winres@latest make --in winres/winres.json --out cmd/app/rsrc
} -Optional

# 3. Tests
Step "go test" { go test ./... }

# 4. Build (-H windowsgui hides the console; -s -w shrinks the file)
$env:CGO_ENABLED = "0"
Step "go build" { go build -trimpath -ldflags "-H windowsgui -s -w" -o aturatur.exe ./cmd/app }

Write-Host "Done: $PSScriptRoot\aturatur.exe" -ForegroundColor Green
