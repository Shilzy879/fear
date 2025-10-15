# Process detection and cleanup script
Write-Host "Checking for running processes..." -ForegroundColor Yellow

# Function to check and kill process
function Stop-ProcessIfRunning {
    param($ProcessName)
    
    $processes = Get-Process -Name $ProcessName -ErrorAction SilentlyContinue
    if ($processes) {
        Write-Host "Found running $ProcessName, terminating..." -ForegroundColor Red
        Stop-Process -Name $ProcessName -Force
        Start-Sleep -Seconds 2
    } else {
        Write-Host "No $ProcessName processes found" -ForegroundColor Green
    }
}

# Check and kill processes
Stop-ProcessIfRunning "air"
Stop-ProcessIfRunning "go"
Stop-ProcessIfRunning "discord-bot"

Write-Host "All processes cleared. Starting bot with air..." -ForegroundColor Green
air






