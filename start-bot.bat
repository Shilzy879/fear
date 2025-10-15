@echo off
echo Checking for running processes...

REM Check for air.exe
tasklist /FI "IMAGENAME eq air.exe" 2>NUL | find /I /N "air.exe" >NUL
if "%ERRORLEVEL%"=="0" (
    echo Found running air.exe, terminating...
    taskkill /f /im air.exe
    timeout /t 2 /nobreak >nul
)

REM Check for go.exe
tasklist /FI "IMAGENAME eq go.exe" 2>NUL | find /I /N "go.exe" >NUL
if "%ERRORLEVEL%"=="0" (
    echo Found running go.exe, terminating...
    taskkill /f /im go.exe
    timeout /t 2 /nobreak >nul
)

REM Check for discord-bot.exe
tasklist /FI "IMAGENAME eq discord-bot.exe" 2>NUL | find /I /N "discord-bot.exe" >NUL
if "%ERRORLEVEL%"=="0" (
    echo Found running discord-bot.exe, terminating...
    taskkill /f /im discord-bot.exe
    timeout /t 2 /nobreak >nul
)

echo All processes cleared. Starting bot with air...
air