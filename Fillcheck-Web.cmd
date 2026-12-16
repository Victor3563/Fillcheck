@echo off
setlocal
cd /d "%~dp0"
echo Fillcheck - http://127.0.0.1:8765/
echo Open this address in your browser. To stop the server press Ctrl+C.
"%~dp0fillcheck.exe" web
if errorlevel 1 pause
