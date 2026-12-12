@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

echo ========================================================
echo   Minecraft Mod Config Backup - Portable Production Build
echo ========================================================

cd /d "%~dp0"

where go >nul 2>&1
if errorlevel 1 (
    if exist "C:\Program Files\Go\bin\go.exe" (
        set "PATH=%PATH%;C:\Program Files\Go\bin"
    ) else (
        echo [ERROR] Go compiler not found!
        exit /b 1
    )
)

set "PKG_MGR=pnpm"
where pnpm >nul 2>&1
if errorlevel 1 (
    where npm >nul 2>&1
    if errorlevel 1 (
        echo [ERROR] Neither pnpm nor npm found!
        exit /b 1
    ) else (
        set "PKG_MGR=npm"
    )
)

set "APP_VERSION=%~1"
if "!APP_VERSION!"=="" (
    for /f "delims=" %%V in ('powershell -NoProfile -Command "(Get-Content -Raw 'wails.json' | ConvertFrom-Json).info.productVersion" 2^>nul') do set "APP_VERSION=%%V"
)
if "!APP_VERSION!"=="" set "APP_VERSION=2.0.0"
if /i "!APP_VERSION:~0,1!"=="v" set "APP_VERSION=!APP_VERSION:~1!"

set "FILE_VERSION="
for /f "tokens=1 delims=-+" %%V in ("!APP_VERSION!") do set "FILE_VERSION=%%V"
if "!FILE_VERSION!"=="" set "FILE_VERSION=2.0.0"

echo   Version: !APP_VERSION! (file-version: !FILE_VERSION!)
echo ========================================================

echo [1/3] Building production frontend bundle via Vite...
cd frontend
call !PKG_MGR! run build
if errorlevel 1 (
    echo [ERROR] Frontend build failed!
    cd ..
    exit /b 1
)
cd ..

echo [2/3] Generating Windows resources (rsrc_windows_amd64.syso)...
where go-winres >nul 2>&1
if errorlevel 1 (
    if exist "%USERPROFILE%\go\bin\go-winres.exe" (
        set "PATH=%PATH%;%USERPROFILE%\go\bin"
    ) else (
        echo Installing go-winres...
        go install github.com/tc-hib/go-winres@latest
        if errorlevel 1 (
            echo [ERROR] Failed to install go-winres!
            exit /b 1
        )
        set "PATH=%PATH%;%USERPROFILE%\go\bin"
    )
)
go-winres simply --arch amd64 --icon img/ico.ico --manifest gui --product-version !APP_VERSION! --file-version !FILE_VERSION! --product-name "Minecraft Mod Config Backup" --file-description "Minecraft Mod Config Backup & Restore Desktop Application" --copyright "Copyright 2026" --original-filename mcmodsbackup.exe
if errorlevel 1 (
    echo [ERROR] go-winres failed!
    exit /b 1
)

echo [3/3] Compiling portable single-file executable mcmodsbackup.exe...
go build -tags "desktop,production" -ldflags "-s -w -H windowsgui -X mcmodsbackup/internal/version.Version=!APP_VERSION!" -o mcmodsbackup.exe .
if errorlevel 1 (
    echo [ERROR] Go compilation failed!
    exit /b 1
)

for %%F in (mcmodsbackup.exe) do set size=%%~zF
set /a sizeMB=!size! / 1048576
echo ========================================================
echo   BUILD SUCCESSFUL!
echo   Output: %~dp0mcmodsbackup.exe (~!sizeMB! MB)
echo ========================================================
exit /b 0
