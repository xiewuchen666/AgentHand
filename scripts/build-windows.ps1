<#
.SYNOPSIS
    一键构建 Windows 桌面版 AgentHand.exe、独立 CLI agenthand-cli.exe 与 WSL 文件助手，并打包到 dist/ 目录。
.EXAMPLE
    .\scripts\build-windows.ps1 -Version "1.0.0"
#>
param(
    [string]$Version = "1.0.1",
    [string]$GitHubRepo = "xiewuchen666/AgentHand",
    [switch]$SkipFrontend
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot

try {
    $commit = (git rev-parse --short=12 HEAD 2>$null)
    if (-not $commit) { $commit = "unknown" }
    $commit = $commit.Trim()
    $buildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    $ldflags = "-s -w -X agenthand/internal/buildinfo.Version=$Version -X agenthand/internal/buildinfo.Commit=$commit -X agenthand/internal/buildinfo.BuildDate=$buildDate -X agenthand/internal/buildinfo.GitHubRepo=$GitHubRepo"

    if (-not $SkipFrontend) {
        Write-Host "==> [1/4] 构建 React 前端..." -ForegroundColor Cyan
        Push-Location frontend
        npm install
        npm run build
        Pop-Location
    }

    Write-Host "==> [2/4] 构建 Windows 桌面端 AgentHand.exe..." -ForegroundColor Cyan
    $wails = Join-Path (go env GOPATH) "bin\wails.exe"
    if (-not (Test-Path $wails)) {
        throw "未找到 Wails CLI ($wails)，请先执行: go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1"
    }
    & $wails build -skipbindings -s -platform windows/amd64 -ldflags "$ldflags"
    if ($LASTEXITCODE -ne 0) { throw "Wails 构建失败" }

    $stageDir = Join-Path $RepoRoot "dist\windows-amd64"
    Remove-Item -Recurse -Force $stageDir -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force -Path $stageDir | Out-Null
    Copy-Item "build\bin\AgentHand.exe" (Join-Path $stageDir "AgentHand.exe")

    Write-Host "==> [3/4] 构建 CLI、无控制台管理员宿主与 WSL Helper..." -ForegroundColor Cyan
    # Windows 文件系统不区分大小写，无头 CLI 命名为 agenthand-cli.exe 避免覆盖桌面版 AgentHand.exe
    go build -ldflags "$ldflags" -o (Join-Path $stageDir "agenthand-cli.exe") .\cmd\agenthand
    if ($LASTEXITCODE -ne 0) { throw "agenthand-cli.exe 构建失败" }
    go build -ldflags "$ldflags -H=windowsgui" -o (Join-Path $stageDir "agenthand-admin-host.exe") .\cmd\agenthand-admin-host
    if ($LASTEXITCODE -ne 0) { throw "agenthand-admin-host.exe 构建失败" }

    $env:GOOS = "linux"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    go build -ldflags "$ldflags" -o (Join-Path $stageDir "agenthand-wsl-helper") .\cmd\agenthand-wsl-helper
    if ($LASTEXITCODE -ne 0) { throw "agenthand-wsl-helper 构建失败" }
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue

    Write-Host "==> [4/4] 打包发布压缩包..." -ForegroundColor Cyan
    $zipPath = Join-Path $RepoRoot "dist\AgentHand-v$Version-windows-amd64.zip"
    Remove-Item -Force $zipPath -ErrorAction SilentlyContinue
    Compress-Archive -Path "$stageDir\*" -DestinationPath $zipPath -Force

    Write-Host "`n构建完成！" -ForegroundColor Green
    Get-Item $zipPath | Select-Object FullName, Length, LastWriteTime
} finally {
    Pop-Location
}
