# Windows Helper Scripts (`LibreHardwareMonitor` + PawnIO)

`ondee` never bundles unsigned kernel drivers (`WinRing0`). On Windows, CPU utilization, RAM, network throughput, and
GPU metrics (`nvml.dll` / `PDH` + `D3DKMT`) work out of the box with zero extra software.

If you also want **CPU temperature (°C)** (and non-NVIDIA GPU temperature) on Windows, install a **PawnIO-signed** build
of [LibreHardwareMonitor](https://github.com/LibreHardwareMonitor/LibreHardwareMonitor/releases) (v0.9.5+) and run the
helper script below so it starts silently at login with loopback-only HTTP enabled (`127.0.0.1:8085`).

## Install Silent Autostart

Open PowerShell **as Administrator** and run:

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\install-lhm-autostart.ps1 -StartNow
```

If `LibreHardwareMonitor.exe` is in a custom directory or you want a different loopback port:

```powershell
.\install-lhm-autostart.ps1 `
  -LhmPath "D:\Apps\LibreHardwareMonitor\LibreHardwareMonitor.exe" `
  -Port 8085 `
  -StartNow
```

What the script configures:

- Updates `LibreHardwareMonitor.config` (creating a `.ondee.bak` backup first) to bind its web server strictly to
  `127.0.0.1:<Port>` and start minimized to the system tray.
- Registers a Windows Scheduled Task (`ondee-LibreHardwareMonitor`) triggered `AtLogOn` with `RunLevel Highest` (no UAC
  prompt on login).
- Verifies `http://127.0.0.1:<Port>/data.json` responds with valid sensor JSON when `-StartNow` is passed.

### Custom Port or Disabling LHM Probing

`ondee` probes `http://127.0.0.1:8085/data.json` automatically with exponential backoff (`15s → 60s`) when LHM is not
running. To override the loopback URL or disable LHM probing completely, edit `%AppData%\ondee\config.yaml`:

```yaml
windows:
  lhm_url: "http://127.0.0.1:8086/data.json" # or "off" to disable
```

## Uninstall

Open PowerShell **as Administrator** and run:

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\uninstall-lhm-autostart.ps1 -StopProcess
```
