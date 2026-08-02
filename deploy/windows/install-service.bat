@echo off
REM Install CustomDNS as a Windows service using sc.exe.
REM Run from an elevated (Administrator) Command Prompt (not PowerShell).
REM The binary must be an SCM-aware build of custom-dns (serve talks to the service manager).
REM Adjust paths to match your install location.

set BIN=C:\Program Files\CustomDNS\custom-dns.exe
set CONFIG=C:\ProgramData\CustomDNS\client.yaml

sc.exe stop CustomDNS >nul 2>&1
sc.exe delete CustomDNS >nul 2>&1

sc.exe create CustomDNS binPath= "\"%BIN%\" serve -config \"%CONFIG%\"" start= auto DisplayName= "Custom DNS Sync"
if errorlevel 1 (
  echo Failed to create service.
  exit /b 1
)
sc.exe description CustomDNS "Syncs OS hosts file from the Custom DNS server"
sc.exe start CustomDNS
echo Installed service CustomDNS.
echo Tray UI: "%BIN%" tray
