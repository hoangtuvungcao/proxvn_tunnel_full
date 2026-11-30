@echo off
rem Run the ProxVN server in the foreground (Windows, for testing).
cd /d "%~dp0\.."
if not exist .env echo No .env found - copy .env.server.example to .env (defaults are used otherwise).
bin\server\proxvn-server-windows-amd64.exe -port 8881
pause
