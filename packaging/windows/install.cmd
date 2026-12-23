@echo off
rem Copies the installer off this folder first: programs started from a folder
rem that Windows marks as untrusted may not write anything.
setlocal
set "S=%~dp0panessh-setup-2.2.0-amd64.exe"
set "T=%TEMP%\PaneSSH-setup-%RANDOM%%RANDOM%"
if not exist "%S%" goto missing
mkdir "%T%" || goto failed
copy /y "%S%" "%T%\setup.exe" >nul || goto failed
start "" /wait "%T%\setup.exe" %*
rd /s /q "%T%"
exit /b 0
:missing
echo Not found: %S%
pause
exit /b 1
:failed
echo Cannot write to %TEMP%
pause
exit /b 1
