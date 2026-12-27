@echo off
setlocal EnableExtensions DisableDelayedExpansion
title YaoLink Unlock 3.2 - emergency stop
set "BIN=%SystemRoot%\System32"
if defined PROCESSOR_ARCHITEW6432 set "BIN=%SystemRoot%\Sysnative"
set "ID={2AA7A276-632C-485D-87CD-6FD94FFCB023}"
set "KEY=HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\Credential Providers\%ID%"
"%BIN%\reg.exe" query "%KEY%" /ve /reg:64 | "%BIN%\findstr.exe" /L /C:"YaoLink Unlock 3.2 Preview" >nul
if errorlevel 1 (
 echo The YaoLink login entry was not found. No change made.
 echo Use Computer Control in YaoLink for a complete uninstall.
 pause
 exit /b 1
)
echo This removes ONLY the YaoLink Unlock sign-in tile and requests a service stop.
echo Run as administrator. No system sign-in provider or account will be changed.
"%BIN%\choice.exe" /C YN /N /M "Proceed? [Y/N] "
if not "%ERRORLEVEL%"=="1" exit /b 1
"%BIN%\reg.exe" delete "%KEY%" /f /reg:64
if errorlevel 1 (
 echo Could not remove the tile. Check administrator permissions.
 pause
 exit /b 2
)
"%BIN%\sc.exe" stop YaoLinkUnlock
echo The YaoLink sign-in entry has been removed. Use the manager to uninstall.
echo Pairing and the encrypted local record may remain. Uninstall through YaoLink component management.
pause
