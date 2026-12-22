# Zero-dependency PowerShell example: send a notification to ondee Notification Center.
param(
    [string]$Title = "Build Finished",
    [string]$Body = "All checks passed cleanly.",
    [string]$Source = "PowerShell",
    [ValidateSet("info", "warn", "crit")]
    [string]$Level = "info",
    [string]$Url = "http://127.0.0.1:9090"
)

$payload = @{
    title  = $Title
    body   = $Body
    source = $Source
    level  = $Level
} | ConvertTo-Json -Compress

Invoke-RestMethod -Method Post -Uri "$($Url.TrimEnd('/'))/api/notify" `
    -ContentType "application/json; charset=utf-8" `
    -Body ([System.Text.Encoding]::UTF8.GetBytes($payload))
