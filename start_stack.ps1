$ErrorActionPreference = "Stop"

Write-Host "🚀 Checking for Docker..." -ForegroundColor Cyan

# Try finding docker in standard Docker Desktop location
$DockerPath = "C:\Program Files\Docker\Docker\resources\bin\docker.exe"

if (-not (Test-Path $DockerPath)) {
    # Try finding in PATH
    $DockerPath = (Get-Command docker -ErrorAction SilentlyContinue).Source
}

if (-not $DockerPath) {
    Write-Host "❌ Docker not found! Please install Docker Desktop." -ForegroundColor Red
    Exit 1
}

Write-Host "✅ Found Docker at: $DockerPath" -ForegroundColor Green

# Use 'docker compose' (plugin) or 'docker-compose' (standalone)
# The 'docker.exe' usually has the 'compose' subcommand built-in for Docker Desktop.

Write-Host "🛠️  Building and Starting Microservices Stack..." -ForegroundColor Cyan
& $DockerPath compose up --build -d

if ($LASTEXITCODE -eq 0) {
    Write-Host "`n✅ All services started successfully!" -ForegroundColor Green
    Write-Host "   - Microservice 3: http://localhost:8082"
    Write-Host "   - Grafana: http://localhost:3000"
    Write-Host "   - Jaeger: http://localhost:16686"
} else {
    Write-Host "`n❌ Failed to start services." -ForegroundColor Red
}
