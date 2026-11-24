@echo off
cd /d "%~dp0"
if exist "%~dp0runtime\node.exe" (
  "%~dp0runtime\node.exe" "%~dp0server.cjs"
  pause
  exit /b
)
where node >nul 2>nul
if errorlevel 1 (echo Install Pixi and/or run from Pixi environment to run Conmi Live.& pause& exit /b 1)
if not exist "%~dp0native\Conmi.Live.exe" (
  powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0Build.ps1"
  if errorlevel 1 (pause& exit /b 1)
)
node server.cjs
pause
