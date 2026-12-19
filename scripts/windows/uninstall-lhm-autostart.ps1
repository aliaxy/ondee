<#
.SYNOPSIS
    Removes the ondee LibreHardwareMonitor Scheduled Task.

.DESCRIPTION
    Cleanly stops and unregisters the Scheduled Task created by install-lhm-autostart.ps1
    without deleting LibreHardwareMonitor itself or its configuration backups.

.EXAMPLE
    .\uninstall-lhm-autostart.ps1

.EXAMPLE
    .\uninstall-lhm-autostart.ps1 -StopProcess
#>
[CmdletBinding()]
param(
    [string]$TaskName = "ondee-LibreHardwareMonitor",
    [switch]$StopProcess
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Test-IsAdministrator {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($identity)
    return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

if (-not (Test-IsAdministrator)) {
    Write-Error "Please run this script from an elevated PowerShell prompt (Run as Administrator)."
    exit 1
}

$task = Get-ScheduledTask -TaskName $TaskName -ErrorAction SilentlyContinue
if ($null -ne $task) {
    try {
        Stop-ScheduledTask -TaskName $TaskName -ErrorAction SilentlyContinue
    } catch {
        # Ignore if task is not running.
    }
    Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false
    Write-Host "Removed Scheduled Task '$TaskName'."
} else {
    Write-Host "Scheduled Task '$TaskName' was not found (already removed)."
}

if ($StopProcess) {
    $procs = Get-Process -Name "LibreHardwareMonitor" -ErrorAction SilentlyContinue
    if ($procs) {
        $procs | Stop-Process -Force
        Write-Host "Stopped LibreHardwareMonitor process."
    }
}
