#!/bin/bash

echo "Building Discord Bot (Go)..."

# Check if Go is installed
if ! command -v go &> /dev/null; then
    echo "Error: Go is not installed or not in PATH"
    echo "Please install Go from https://golang.org/dl/"
    exit 1
fi

# Download dependencies
echo "Downloading dependencies..."
go mod tidy

# Build the bot
echo "Building bot..."
go build -o discord-bot main.go

if [ $? -eq 0 ]; then
    echo "Build successful! Run ./discord-bot to start the bot."
    chmod +x discord-bot
else
    echo "Build failed!"
    exit 1
fi