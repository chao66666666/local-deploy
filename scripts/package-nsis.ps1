<#
.SYNOPSIS
    构建 LocalDeploy 的 NSIS 安装包（生成安装向导 exe）。

.PARAMETER InstallScope
    安装作用域：
      user    - 仅当前用户安装到 %LOCALAPPDATA%\Programs（默认，免管理员 UAC 弹窗）
      machine - 所有用户安装到 Program Files（安装时需管理员权限）

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\package-nsis.ps1

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\package-nsis.ps1 -InstallScope machine
#>
# Author: zhangmengchao
param(
    [ValidateSet("user", "machine")]
    [string]$InstallScope = "user"
)

$ErrorActionPreference = "Stop"

$ProjectRoot = Split-Path -Parent $PSScriptRoot
Set-Location $ProjectRoot

Write-Host "============================================" -ForegroundColor Cyan
Write-Host " LocalDeploy NSIS 安装包构建脚本" -ForegroundColor Cyan
Write-Host " 安装范围: $InstallScope" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan

# 查找 makensis（优先 PATH，其次默认安装目录）
$makensis = Get-Command makensis -ErrorAction SilentlyContinue
if (-not $makensis) {
    $candidatePaths = @(
        "C:\Program Files (x86)\NSIS\makensis.exe",
        "C:\Program Files\NSIS\makensis.exe",
        "$env:USERPROFILE\scoop\apps\nsis\current\makensis.exe",
        "$env:LOCALAPPDATA\Programs\NSIS\makensis.exe"
    )
    foreach ($p in $candidatePaths) {
        if (Test-Path $p) {
            $nsisDir = Split-Path -Parent $p
            $env:Path = "$nsisDir;$env:Path"
            $makensis = Get-Command makensis -ErrorAction SilentlyContinue
            Write-Host "已自动找到 NSIS 编译器: $p" -ForegroundColor Green
            break
        }
    }
}

if (-not $makensis) {
    Write-Host "`n[未安装 NSIS] 当前电脑尚未安装 NSIS，无法生成安装向导。" -ForegroundColor Yellow
    Write-Host "解决方法（任选其一，安装后重新运行本脚本即可）：" -ForegroundColor White
    Write-Host "  方法一（推荐，图形界面安装）：" -ForegroundColor White
    Write-Host "    1. 打开 NSIS 官网下载页：https://nsis.sourceforge.io/Download" -ForegroundColor Cyan
    Write-Host "    2. 下载并运行最新版 NSIS 3.x 安装包（如 nsis-3.xx-setup.exe），一路默认「Next」完成安装。" -ForegroundColor White
    Write-Host "    3. 无需手动配置 PATH，本脚本会自动在 C:\Program Files (x86)\NSIS 查找 makensis.exe。" -ForegroundColor White
    Write-Host "  方法二（使用命令行包管理器，需本机已装 scoop）：" -ForegroundColor White
    Write-Host "    scoop install nsis" -ForegroundColor Cyan
    Write-Host "`n提示：不安装 NSIS 也不影响使用便携版！直接运行 scripts\build-exe.ps1 即可获得免安装单文件 bin\local-deploy.exe。" -ForegroundColor Green
    exit 1
}

# 检查 wails3
$wailsCmd = Get-Command wails3 -ErrorAction SilentlyContinue
if (-not $wailsCmd) {
    $goPath = (& go env GOPATH 2>$null)
    if ($goPath) {
        $candidateDir = Join-Path ($goPath -split [IO.Path]::PathSeparator)[0].Trim() "bin"
        if (Test-Path (Join-Path $candidateDir "wails3.exe")) {
            $env:Path = "$candidateDir;$env:Path"
        }
    }
}
if (-not (Get-Command wails3 -ErrorAction SilentlyContinue)) {
    Write-Host "[错误] 未找到 wails3 命令，请先安装 Wails v3 CLI 并确保其在 PATH 中。" -ForegroundColor Red
    exit 1
}

Write-Host "`n开始执行 wails3 task package（内部会先完成生产构建并生成 WebView2 引导器）..." -ForegroundColor Green
& wails3 task package INSTALL_SCOPE=$InstallScope
if ($LASTEXITCODE -ne 0) {
    Write-Host "`n[错误] NSIS 打包失败，退出码 $LASTEXITCODE。" -ForegroundColor Red
    exit $LASTEXITCODE
}

$installerFiles = Get-ChildItem (Join-Path $ProjectRoot "bin") -Filter *installer*.exe -ErrorAction SilentlyContinue | Sort-Object LastWriteTime -Descending
if (-not $installerFiles -or $installerFiles.Count -eq 0) {
    $installerFiles = Get-ChildItem (Join-Path $ProjectRoot "build\windows\nsis") -Filter *installer*.exe -ErrorAction SilentlyContinue
}

if ($installerFiles -and $installerFiles.Count -gt 0) {
    Write-Host "`n============================================" -ForegroundColor Green
    Write-Host " 安装包构建成功！" -ForegroundColor Green
    foreach ($f in $installerFiles) {
        $sizeMB = [Math]::Round($f.Length / 1MB, 2)
        Write-Host " 文件路径: $($f.FullName) ($sizeMB MB)" -ForegroundColor White
    }
    Write-Host " 说明：安装向导为中文界面，包含桌面/开始菜单快捷方式与卸载程序。" -ForegroundColor Gray
    Write-Host " 卸载软件不会删除 %APPDATA%\LocalDeploy 中的项目与服务器数据。" -ForegroundColor Gray
    Write-Host "============================================`n" -ForegroundColor Green
} else {
    Write-Host "`n[警告] 命令已执行完毕，但未找到 *installer*.exe，请检查 bin 与 build\windows\nsis 目录。" -ForegroundColor Yellow
}
