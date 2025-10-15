@echo off
echo Building Discord Bot (Go)...

REM Check if Go is installed
go version >nul 2>&1
if %errorlevel% neq 0 (
    echo Error: Go is not installed or not in PATH
    echo Please install Go from https://golang.org/dl/
    pause
    exit /b 1
)

REM Download dependencies
echo Downloading dependencies...
go mod tidy

REM Build the bot
echo Building bot...
go build -o discord-bot.exe main.go

if %errorlevel% equ 0 (
    echo Build successful! Run discord-bot.exe to start the bot.
) else (
    echo Build failed!
    pause
    exit /b 1
)

pause