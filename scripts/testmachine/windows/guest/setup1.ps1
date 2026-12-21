# First logon (FirstLogonCommands, elevated, as the local account hlab).
# Arg 0: drive of the setup medium, e.g. "E:".
param([string]$Media = "E:")
$ErrorActionPreference = "Continue"
New-Item -ItemType Directory -Force C:\hlabsetup | Out-Null
Copy-Item "$Media\hlabsetup\*" C:\hlabsetup -Force
Start-Transcript -Path C:\hlabsetup\setup1.log -Append
"start $(Get-Date -Format o)" | Out-File C:\hlabsetup\times.txt -Append

# No sleep, no screen timeout, network private.
powercfg /change standby-timeout-ac 0
powercfg /change monitor-timeout-ac 0
powercfg /hibernate off
Get-NetConnectionProfile | Set-NetConnectionProfile -NetworkCategory Private

# OpenSSH server: the Windows capability first, the GitHub MSI as fallback.
$cap = Get-WindowsCapability -Online -Name 'OpenSSH.Server*'
"capability before: $($cap.Name) $($cap.State)"
if ($cap.State -ne 'Installed') {
  try { Add-WindowsCapability -Online -Name $cap.Name -ErrorAction Stop } catch { "capability failed: $_" }
}
if (-not (Get-Service sshd -ErrorAction SilentlyContinue)) {
  "falling back to the Win32-OpenSSH MSI"
  $rel = Invoke-RestMethod https://api.github.com/repos/PowerShell/Win32-OpenSSH/releases/latest
  $url = ($rel.assets | Where-Object name -like '*Win64*.msi' | Select-Object -First 1).browser_download_url
  Invoke-WebRequest $url -OutFile C:\hlabsetup\openssh.msi
  Start-Process msiexec -Wait -ArgumentList '/i C:\hlabsetup\openssh.msi /qn'
}
Set-Service sshd -StartupType Automatic
Start-Service sshd
New-ItemProperty -Path HKLM:\SOFTWARE\OpenSSH -Name DefaultShell -Value 'C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe' -PropertyType String -Force
$ak = 'C:\ProgramData\ssh\administrators_authorized_keys'
Copy-Item C:\hlabsetup\authorized_keys $ak -Force
icacls $ak /inheritance:r /grant 'Administrators:F' /grant 'SYSTEM:F'
New-NetFirewallRule -Name hlab-tm-ssh -DisplayName 'SSH (hlab test VM)' -Direction Inbound -Protocol TCP -LocalPort 22 -Action Allow -Profile Any -ErrorAction SilentlyContinue

# The account is a developer in Hyper-V Administrators (SID, the name is localised).
Add-LocalGroupMember -SID S-1-5-32-578 -Member hlab -ErrorAction SilentlyContinue
# Hyper-V and WSL2 features; the reboot finishes them.
Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V-All -All -NoRestart
Enable-WindowsOptionalFeature -Online -FeatureName VirtualMachinePlatform -All -NoRestart
Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Windows-Subsystem-Linux -All -NoRestart

"setup1 done $(Get-Date -Format o)" | Out-File C:\hlabsetup\times.txt -Append
Stop-Transcript
Restart-Computer -Force
