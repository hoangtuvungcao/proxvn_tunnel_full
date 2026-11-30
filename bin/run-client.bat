@echo off
rem Start the ProxVN client. With no arguments it opens the guided setup.
rem Example: run-client.bat http 3000
cd /d "%~dp0"
client\proxvn-windows-amd64.exe %*
if errorlevel 1 pause
