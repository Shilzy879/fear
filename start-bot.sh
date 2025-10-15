#!/bin/bash

echo "Starting Discord Bot..."

# Check if config.env exists
if [ ! -f "config.env" ]; then
    echo "Error: config.env file not found!"
    echo "Please create config.env with your Discord bot token."
    exit 1
fi

# Check if bot executable exists
if [ ! -f "discord-bot" ]; then
    echo "Bot executable not found. Building..."
    ./build.sh
    if [ $? -ne 0 ]; then
        echo "Build failed!"
        exit 1
    fi
fi

echo "Starting bot..."
./discord-bot






