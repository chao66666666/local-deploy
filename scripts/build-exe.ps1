<#
.SYNOPSIS
    一键构建 LocalDeploy 便携版单文件 exe（免安装，双击即用）。

.DESCRIPTION
    内部调用 Wails v3 自带的 Task 运行器（无需单独安装 task 命令）：
        wails3 task build
    构建链路：go mod tidy -> npm install -> 生成 TS 绑定 -> Vite 生产构建 -> 生成图标与 .syso -> go build (-H windowsgui 无黑窗)。
    产物路径：bin\local-deploy.exe

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\build-exe.ps1

.EXAMPLE
    交叉编译 ARM64 版本：
    powershell -ExecutionPolicy Bypass -File scripts\build-exe.ps1 -Arch arm64
#>
# Author: zhangmengchao
param(
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64"
)

$ErrorActionPreference = "Stop"

# 定位项目根目录（本脚本位于 <root>\scripts\ 下）
$ProjectRoot = Split-Path -Parent $PSScriptRoot
Set-Location $ProjectRoot

Write-Host "============================================" -ForegroundColor Cyan
Write-Host " LocalDeploy 便携版构建脚本" -ForegroundColor Cyan
Write-Host " 项目目录: $ProjectRoot" -ForegroundColor Cyan
Write-Host " 目标架构: $Arch" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan

# 确保 wails3 可用（部分新装环境 PATH 尚未刷新，尝试常见 GOPATH/bin 路径）
$wailsCmd = Get-Command wails3 -ErrorAction SilentlyContinue
if (-not $wailsCmd) {
    $goCmd = Get-Command go -ErrorAction SilentlyContinue
    if ($goCmd) {
        $goPath = (& go env GOPATH 2>$null)
        if ($goPath) {
            $firstGoPath = ($goPath -split [IO.Path]::PathSeparator)[0].Trim()
            $candidateDir = Join-Path $firstGoPath "bin"
            $candidateExe = Join-Path $candidateDir "wails3.exe"
            if (Test-Path $candidateExe) {
                $env:Path = "$candidateDir;$env:Path"
                $wailsCmd = Get-Command wails3 -ErrorAction SilentlyContinue
            }
        }
    }
}

if (-not $wailsCmd) {
    Write-Host "[错误] 未在系统中找到 wails3 命令。" -ForegroundColor Red
    Write-Host "请先安装 Wails v3 CLI：" -ForegroundColor Yellow
    Write-Host "  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0" -ForegroundColor Yellow
    exit 1
}

$goCmd = Get-Command go -ErrorAction SilentlyContinue
if (-not $goCmd) {
    Write-Host "[错误] 未找到 go 命令，请确认 Go 已安装并加入 PATH。" -ForegroundColor Red
    exit 1
}

$npmCmd = Get-Command npm -ErrorAction SilentlyContinue
if (-not $npmCmd) {
    Write-Host "[错误] 未找到 npm 命令，请确认 Node.js 已安装并加入 PATH。" -ForegroundColor Red
    exit 1
}

Write-Host "`n[1/1] 执行 wails3 task build ..." -ForegroundColor Green
& wails3 task build ARCH=$Arch
if ($LASTEXITCODE -ne 0) {
    Write-Host "`n[错误] wails3 task build 执行失败，退出码 $LASTEXITCODE。" -ForegroundColor Red
    Write-Host "提示：若为 Go 依赖下载失败，可检查 GOPROXY（如 go env -w GOPROXY=https://goproxy.cn,direct）。" -ForegroundColor Yellow
    exit $LASTEXITCODE
}

$exePath = Join-Path $ProjectRoot "bin\local-deploy.exe"
if (-not (Test-Path $exePath)) {
    # 兼容 bin 下仅有一个 exe 的情况
    $found = Get-ChildItem (Join-Path $ProjectRoot "bin") -Filter *.exe -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($found) { $exePath = $found.FullName }
}

if (Test-Path $exePath) {
    $fileInfo = Get-Item $exePath
    $sizeMB = [Math]::Round($fileInfo.Length / 1MB, 2)
    Write-Host "`n============================================" -ForegroundColor Green
    Write-Host " 构建成功！" -ForegroundColor Green
    Write-Host " 产物路径: $($fileInfo.FullName)" -ForegroundColor White
    Write-Host " 文件大小: $sizeMB MB" -ForegroundColor White
    Write-Host " 修改时间: $($fileInfo.LastWriteTime)" -ForegroundColor White
    Write-Host "--------------------------------------------" -ForegroundColor Green
    Write-Host " 双击即可运行，可拷贝到任意目录使用。" -ForegroundColor Gray
    Write-Host " 数据库位置: %APPDATA%\LocalDeploy\deploy.db（移动 exe 不丢配置）" -ForegroundColor Gray
    Write-Host " 详细说明见项目根目录《打包说明.md》" -ForegroundColor Gray
    Write-Host "============================================`n" -ForegroundColor Green
} else {
    Write-Host "[警告] 未在 bin 目录下找到预期 exe 文件，请手动检查 bin 目录。" -ForegroundColor Yellow
    exit 1
}
