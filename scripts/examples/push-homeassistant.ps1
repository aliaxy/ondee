<#
.SYNOPSIS
    Fetches a Home Assistant entity state and pushes it to a local ondee server.

.DESCRIPTION
    Zero-dependency Windows PowerShell example using Home Assistant's REST API
    (/api/states/<entity_id>) and ondee's loopback Push API.

    Set HA_URL and HA_TOKEN environment variables (or pass -HaUrl and -HaToken).

.EXAMPLE
    $env:HA_URL = "http://homeassistant.local:8123"
    $env:HA_TOKEN = "<long-lived-access-token>"
    .\push-homeassistant.ps1 -EntityId "sensor.office_temperature" -PushId "office_temp" -Label "OFFICE"

.EXAMPLE
    .\push-homeassistant.ps1 -EntityId "sensor.desk_power" -IntervalSec 30 -Ttl 90
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$EntityId,
    [string]$PushId = "ha_sensor",
    [string]$Label = "",
    [ValidateRange(0, 86400)]
    [int]$Ttl = 180,
    [ValidateRange(0, 3600)]
    [int]$IntervalSec = 0,
    [string]$Color = "#38BDF8",
    [string]$HaUrl = $(if ($env:HA_URL) { $env:HA_URL } else { "" }),
    [string]$HaToken = $(if ($env:HA_TOKEN) { $env:HA_TOKEN } else { "" }),
    [string]$OndeUrl = $(if ($env:ONDEE_URL) { $env:ONDEE_URL } else { "http://127.0.0.1:9090" })
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($HaUrl) -or [string]::IsNullOrWhiteSpace($HaToken)) {
    throw "Set HA_URL and HA_TOKEN environment variables or pass -HaUrl and -HaToken."
}

$haHeaders = @{
    Authorization = "Bearer $HaToken"
    Accept        = "application/json"
}
$haEndpoint = "{0}/api/states/{1}" -f $HaUrl.TrimEnd("/"), [Uri]::EscapeDataString($EntityId)
$ondeeEndpoint = "{0}/api/push/{1}?ttl={2}" -f $OndeUrl.TrimEnd("/"), [Uri]::EscapeDataString($PushId), $Ttl

function Push-Once {
    $state = Invoke-RestMethod -Method Get -Uri $haEndpoint -Headers $haHeaders
    $val = [string]$state.state
    if ([string]::IsNullOrWhiteSpace($val)) {
        $val = "--"
    }

    $unit = ""
    if ($null -ne $state.attributes -and $state.attributes.PSObject.Properties["unit_of_measurement"]) {
        $unit = [string]$state.attributes.unit_of_measurement
    }
    $friendly = $EntityId
    if ($null -ne $state.attributes -and $state.attributes.PSObject.Properties["friendly_name"]) {
        $friendly = [string]$state.attributes.friendly_name
    }

    $cardLabel = if ($Label -ne "") { $Label } else { $friendly.ToUpperInvariant() }
    $payload = [ordered]@{
        kind  = "metric"
        label = $cardLabel
        value = $val
        unit  = $unit
        sub   = $friendly
        level = "ok"
        color = $Color
    }

    $body = $payload | ConvertTo-Json -Compress
    Invoke-RestMethod -Method Post -Uri $ondeeEndpoint -ContentType "application/json; charset=utf-8" -Body $body | Out-Null
    Write-Host ("Pushed [{0}] {1}{2} <- {3}" -f $PushId, $val, $unit, $EntityId)
}

if ($IntervalSec -le 0) {
    Push-Once
    exit 0
}

Write-Host ("Polling {0} every {1}s (Ctrl+C to stop)..." -f $EntityId, $IntervalSec)
while ($true) {
    try {
        Push-Once
    } catch {
        Write-Warning ("Push failed: {0}" -f $_.Exception.Message)
    }
    Start-Sleep -Seconds $IntervalSec
}
