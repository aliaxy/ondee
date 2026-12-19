<#
.SYNOPSIS
    Configures LibreHardwareMonitor (PawnIO-signed build) for silent elevated autostart
    with loopback-only HTTP telemetry for ondee.

.DESCRIPTION
    1. Locates LibreHardwareMonitor.exe (or uses -LhmPath).
    2. Enables the built-in HTTP sensor server bound strictly to 127.0.0.1:<Port>
       and starts minimized to the system tray.
    3. Registers a Windows Scheduled Task (AtLogOn, RunLevel Highest) so CPU MSR/SMBus
       temperature sensors work at login without UAC prompts or unsigned kernel drivers.

.EXAMPLE
    .\install-lhm-autostart.ps1 -StartNow

.EXAMPLE
    .\install-lhm-autostart.ps1 -LhmPath "C:\Tools\LibreHardwareMonitor\LibreHardwareMonitor.exe" -Port 8085 -StartNow
#>
[CmdletBinding()]
param(
    [string]$LhmPath = "",
    [ValidateRange(1024, 65535)]
    [int]$Port = 8085,
    [string]$TaskName = "ondee-LibreHardwareMonitor",
    [switch]$StartNow
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Test-IsAdministrator {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($identity)
    return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

function Resolve-LhmExecutable {
    param([string]$ExplicitPath)

    if ($ExplicitPath -ne "") {
        $resolved = Resolve-Path -LiteralPath $ExplicitPath -ErrorAction Stop
        if (-not (Test-Path -LiteralPath $resolved.Path -PathType Leaf)) {
            throw "LibreHardwareMonitor executable not found at: $ExplicitPath"
        }
        return $resolved.Path
    }

    $candidates = @(
        (Join-Path $env:ProgramFiles "LibreHardwareMonitor\LibreHardwareMonitor.exe"),
        (Join-Path ${env:ProgramFiles(x86)} "LibreHardwareMonitor\LibreHardwareMonitor.exe"),
        (Join-Path $env:LOCALAPPDATA "Programs\LibreHardwareMonitor\LibreHardwareMonitor.exe"),
        (Join-Path $env:USERPROFILE "scoop\apps\librehardwaremonitor\current\LibreHardwareMonitor.exe"),
        "C:\Tools\LibreHardwareMonitor\LibreHardwareMonitor.exe"
    )
    foreach ($cand in $candidates) {
        if ($cand -and (Test-Path -LiteralPath $cand -PathType Leaf)) {
            return $cand
        }
    }

    $cmd = Get-Command "LibreHardwareMonitor.exe" -ErrorAction SilentlyContinue
    if ($cmd) {
        return $cmd.Source
    }

    throw "Could not auto-detect LibreHardwareMonitor.exe. Pass -LhmPath <path-to-LibreHardwareMonitor.exe>."
}

function Set-LhmAppSetting {
    param(
        [xml]$XmlDoc,
        [System.Xml.XmlElement]$AppSettingsNode,
        [string]$Key,
        [string]$Value
    )

    $existing = $AppSettingsNode.SelectSingleNode("add[@key='$Key']")
    if ($null -ne $existing) {
        $existing.SetAttribute("value", $Value)
    } else {
        $node = $XmlDoc.CreateElement("add")
        $node.SetAttribute("key", $Key)
        $node.SetAttribute("value", $Value)
        [void]$AppSettingsNode.AppendChild($node)
    }
}

function Update-LhmConfig {
    param(
        [string]$ExePath,
        [int]$ListenPort
    )

    $dir = Split-Path -Parent $ExePath
    $cfgPath = Join-Path $dir "LibreHardwareMonitor.config"
    $backupPath = "$cfgPath.ondee.bak"

    [xml]$doc = $null
    if (Test-Path -LiteralPath $cfgPath -PathType Leaf) {
        if (-not (Test-Path -LiteralPath $backupPath)) {
            Copy-Item -LiteralPath $cfgPath -Destination $backupPath
            Write-Host "Backed up existing LHM config to $backupPath"
        }
        $doc = [xml](Get-Content -LiteralPath $cfgPath -Raw -Encoding UTF8)
    } else {
        $doc = [xml]'<?xml version="1.0" encoding="utf-8"?><configuration><appSettings /></configuration>'
    }

    $root = $doc.DocumentElement
    if ($null -eq $root) {
        throw "Invalid XML in $cfgPath"
    }
    $appSettings = $root.SelectSingleNode("appSettings")
    if ($null -eq $appSettings) {
        $appSettings = $doc.CreateElement("appSettings")
        [void]$root.AppendChild($appSettings)
    }

    Set-LhmAppSetting -XmlDoc $doc -AppSettingsNode $appSettings -Key "runWebServerMenuItem" -Value "true"
    Set-LhmAppSetting -XmlDoc $doc -AppSettingsNode $appSettings -Key "listenerIp" -Value "127.0.0.1"
    Set-LhmAppSetting -XmlDoc $doc -AppSettingsNode $appSettings -Key "listenerPort" -Value "$ListenPort"
    Set-LhmAppSetting -XmlDoc $doc -AppSettingsNode $appSettings -Key "startMinMenuItem" -Value "true"
    Set-LhmAppSetting -XmlDoc $doc -AppSettingsNode $appSettings -Key "minTrayMenuItem" -Value "true"
    Set-LhmAppSetting -XmlDoc $doc -AppSettingsNode $appSettings -Key "minCloseMenuItem" -Value "true"

    $doc.Save($cfgPath)
    Write-Host "Updated $cfgPath (loopback 127.0.0.1:$ListenPort, minimized to tray)."
}

if (-not (Test-IsAdministrator)) {
    Write-Error "Please run this script from an elevated PowerShell prompt (Run as Administrator)."
    exit 1
}

$exePath = Resolve-LhmExecutable -ExplicitPath $LhmPath
$workDir = Split-Path -Parent $exePath
Write-Host "Using LibreHardwareMonitor: $exePath"

# Stop running instance briefly so config changes are not overwritten on exit.
$running = Get-Process -Name "LibreHardwareMonitor" -ErrorAction SilentlyContinue
if ($running) {
    Write-Host "Stopping running LibreHardwareMonitor instance before updating config..."
    $running | Stop-Process -Force
    Start-Sleep -Milliseconds 500
}

Update-LhmConfig -ExePath $exePath -ListenPort $Port

$currentUser = [Security.Principal.WindowsIdentity]::GetCurrent().Name
$action = New-ScheduledTaskAction -Execute $exePath -WorkingDirectory $workDir
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $currentUser
$principal = New-ScheduledTaskPrincipal -UserId $currentUser -LogonType Interactive -RunLevel Highest
$settings = New-ScheduledTaskSettingsSet `
    -AllowStartIfOnBatteries `
    -DontStopIfGoingOnBatteries `
    -ExecutionTimeLimit ([TimeSpan]::Zero) `
    -MultipleInstances IgnoreNew `
    -RestartCount 3 `
    -RestartInterval (New-TimeSpan -Minutes 1)

Register-ScheduledTask `
    -TaskName $TaskName `
    -Action $action `
    -Trigger $trigger `
    -Principal $principal `
    -Settings $settings `
    -Description "Silent elevated autostart for LibreHardwareMonitor (PawnIO) loopback sensor feed used by ondee." `
    -Force | Out-Null

Write-Host "Registered Scheduled Task '$TaskName' for $currentUser (AtLogOn, Highest)."

if ($Port -ne 8085) {
    Write-Host ""
    Write-Host "Custom port configured. Add the following to %AppData%\ondee\config.yaml:"
    Write-Host "windows:"
    Write-Host "  lhm_url: `"http://127.0.0.1:$Port/data.json`""
}

if ($StartNow) {
    Start-ScheduledTask -TaskName $TaskName
    $endpoint = "http://127.0.0.1:$Port/data.json"
    Write-Host "Started '$TaskName'. Probing $endpoint ..."

    $ready = $false
    for ($i = 0; $i -lt 20; $i++) {
        Start-Sleep -Milliseconds 500
        try {
            $resp = Invoke-WebRequest -Uri $endpoint -UseBasicParsing -TimeoutSec 2
            if ($resp.StatusCode -eq 200 -and $resp.Content -match '"Children"') {
                $ready = $true
                break
            }
        } catch {
            # Wait for LHM HTTP listener startup.
        }
    }

    if ($ready) {
        Write-Host "OK: LibreHardwareMonitor HTTP sensor feed is live at $endpoint"
    } else {
        Write-Warning "Scheduled task started, but $endpoint did not respond within 10s. Check Task Scheduler or LHM tray."
    }
}
