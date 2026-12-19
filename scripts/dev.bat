@echo off
setlocal

rem Fast full-auto hot-reload dev launcher (delegates orchestration to scripts\dev-launch.mjs).
rem Usage: scripts\dev.bat [options, e.g. -devserver localhost:34116 --bindings -browser]
rem Note: run "go mod tidy" manually after changing go.mod dependencies.

set "ROOT_DIR=%~dp0.."
for %%I in ("%ROOT_DIR%") do set "ROOT_DIR=%%~fI"

where go >nul 2>nul
if errorlevel 1 (
    echo [ERROR] Go toolchain was not found. Install Go and add go to PATH.
    exit /b 1
)

where node >nul 2>nul
if errorlevel 1 (
    echo [ERROR] Node.js was not found. Install Node.js and add node to PATH.
    exit /b 1
)

node "%ROOT_DIR%\scripts\dev-launch.mjs" %*
exit /b %ERRORLEVEL%
