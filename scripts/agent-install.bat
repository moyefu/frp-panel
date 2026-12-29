@echo off
setlocal enabledelayedexpansion

set "SCRIPT_DIR=%~dp0"
set "PS_SCRIPT=%SCRIPT_DIR%agent-install.ps1"

if exist "%PS_SCRIPT%" (
  powershell -NoProfile -ExecutionPolicy Bypass -File "%PS_SCRIPT%" %*
  exit /b %ERRORLEVEL%
)

set "PS_URL=https://github.com/moyefu/frp-panel/releases/latest/download/frp-panel-agent-install.ps1"
if not "%FRPP_INSTALL_SCRIPT_URL%"=="" set "PS_URL=%FRPP_INSTALL_SCRIPT_URL%"

set "TMP_PS=%TEMP%\frp-panel-agent-install-%RANDOM%.ps1"
echo Downloading installer script from: %PS_URL%
curl -fsSL "%PS_URL%" -o "%TMP_PS%"
if errorlevel 1 (
  echo Failed to download agent-install.ps1. You can set FRPP_INSTALL_SCRIPT_URL or download it manually. >&2
  exit /b 1
)

powershell -NoProfile -ExecutionPolicy Bypass -File "%TMP_PS%" %*
set "EXIT_CODE=%ERRORLEVEL%"
del /q "%TMP_PS%" >nul 2>&1
exit /b %EXIT_CODE%
