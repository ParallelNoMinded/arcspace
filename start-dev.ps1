param([switch]$Build)

$PROJECT = "C:\Users\raft\Desktop\raft_architect\arcspace"

Write-Host "╔════════════════════════════════════════╗" -ForegroundColor Cyan
Write-Host "║    ArcSpace Dev Mode                    ║" -ForegroundColor Cyan
Write-Host "╚════════════════════════════════════════╝" -ForegroundColor Cyan
Write-Host ""

# Load .env into session
Get-Content "$PROJECT\.env" | ForEach-Object {
    if ($_ -match '^([^#=]+)="?(.+?)"?$') {
        Set-Item -Path "env:$($matches[1])" -Value $matches[2]
    }
}

# 1. Build frontend + copy dist
Write-Host "Building frontend..." -ForegroundColor Yellow
Set-Location "$PROJECT\frontend"
npm run build
if ($?) {
    Remove-Item -Recurse -Force "$PROJECT\backend\cmd\server\dist" -ErrorAction SilentlyContinue
    Copy-Item -Recurse -Path "$PROJECT\frontend\dist" -Destination "$PROJECT\backend\cmd\server\dist"
    Write-Host "  Frontend built & copied" -ForegroundColor Green
} else {
    Write-Host "  Frontend build failed!" -ForegroundColor Red
    exit 1
}

# 2. Start Go backend
Write-Host "Starting ArcSpace backend..." -ForegroundColor Yellow
if ($Build) {
    $goJob = Start-Job -ScriptBlock {
        param($wd) Set-Location $wd
        Write-Host "  Building..." -ForegroundColor Gray
        go build -o arcspace-dev.exe ./backend/cmd/server
        if ($?) {
            Write-Host "  Running arcspace-dev.exe..." -ForegroundColor Gray
            .\arcspace-dev.exe
        } else {
            Write-Host "  Build failed!" -ForegroundColor Red
        }
    } -ArgumentList $PROJECT
} else {
    $goJob = Start-Job -ScriptBlock {
        param($wd) Set-Location $wd
        go run ./backend/cmd/server
    } -ArgumentList $PROJECT
}
Write-Host "  Backend PID: $($goJob.Id)" -ForegroundColor Green

# 3. Start frontend (Vite dev server, optional)
Write-Host "Starting Vite frontend..." -ForegroundColor Yellow
$viteProc = Start-Process -WindowStyle Hidden -FilePath "npx" -ArgumentList "vite --port 3000" -WorkingDirectory "$PROJECT\frontend" -PassThru
Write-Host "  PID: $($viteProc.Id)" -ForegroundColor Green

Write-Host ""
Write-Host "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━" -ForegroundColor Cyan
Write-Host "  ArcSpace API  : http://localhost:8080  " -ForegroundColor White
Write-Host "  Frontend      : http://localhost:3000  " -ForegroundColor White
Write-Host "  Skills        : arcspace-mcp (3 tools) " -ForegroundColor White
Write-Host "  Providers     : github_models (default)" -ForegroundColor White
Write-Host "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━" -ForegroundColor Cyan
Write-Host ""
Write-Host "Press any key to stop all services..." -ForegroundColor DarkGray
$null = $Host.UI.RawUI.ReadKey("NoEcho,IncludeKeyDown")

# Cleanup
Write-Host "Stopping services..." -ForegroundColor Yellow
Stop-Process -Id $viteProc.Id -Force -ErrorAction SilentlyContinue
Stop-Job $goJob -Force -ErrorAction SilentlyContinue
Remove-Job $goJob -Force -ErrorAction SilentlyContinue
Write-Host "Done." -ForegroundColor Green
