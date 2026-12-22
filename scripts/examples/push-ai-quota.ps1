<#
.SYNOPSIS
    Pushes an AI quota / usage ring widget to a local ondee server.

.DESCRIPTION
    Zero-dependency Windows PowerShell example using built-in Invoke-RestMethod.
    Bind PushId (default: "ai_quota") to a "Push" card in the ondee Home 4x2 editor,
    or omit mounting to display it automatically on a trailing Push page.

.EXAMPLE
    .\push-ai-quota.ps1 -Used 68 -Limit 100 -Sub "Resets in 4h"

.EXAMPLE
    .\push-ai-quota.ps1 -Label "Claude" -PushId "claude_quota" -Used 42 -Limit 50 -Ttl 600
#>
[CmdletBinding()]
param(
    [double]$Used = 68,
    [double]$Limit = 100,
    [string]$Label = "AI QUOTA",
    [string]$PushId = "ai_quota",
    [string]$Sub = "",
    [ValidateRange(0, 86400)]
    [int]$Ttl = 300,
    [string]$OndeUrl = $(if ($env:ONDEE_URL) { $env:ONDEE_URL } else { "http://127.0.0.1:9090" })
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

if ($Limit -le 0) {
    throw "Limit must be greater than 0."
}

$ratio = [Math]::Min(1.0, [Math]::Max(0.0, $Used / $Limit))
$pct = [Math]::Round($ratio * 100)
$level = if ($ratio -ge 0.90) { "crit" } elseif ($ratio -ge 0.75) { "warn" } else { "ok" }
$subText = if ($Sub -ne "") { $Sub } else { "{0:0.##} / {1:0.##}" -f $Used, $Limit }

$payload = [ordered]@{
    kind     = "ring"
    label    = $Label
    value    = "$pct"
    unit     = "%"
    sub      = $subText
    progress = [Math]::Round($ratio, 4)
    level    = $level
    color    = "#A78BFA"
}

$endpoint = "{0}/api/push/{1}?ttl={2}" -f $OndeUrl.TrimEnd("/"), [Uri]::EscapeDataString($PushId), $Ttl
$body = $payload | ConvertTo-Json -Compress

Invoke-RestMethod -Method Post -Uri $endpoint -ContentType "application/json; charset=utf-8" -Body $body | Out-Null
Write-Host ("Pushed [{0}] {1}% ({2}) -> {3}" -f $PushId, $pct, $level, $endpoint)
