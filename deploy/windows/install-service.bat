@echo off
REM Install CustomDNS as a Windows service using sc.exe.
REM Run from an elevated (Administrator) command prompt.
REM Adjust paths to match your install location.

set BIN=C:\Program Files\CustomDNS\custom-dns.exe
set CONFIG=C:\ProgramData\CustomDNS\client.yaml

sc create CustomDNS binPath= "\"%BIN%\" serve -config \"%CONFIG%\"" start= auto DisplayName= "Custom DNS Sync"
sc description CustomDNS "Syncs OS hosts file from the Custom DNS server"
sc start CustomDNS
echo Installed. Tray UI: "%BIN%" tray
