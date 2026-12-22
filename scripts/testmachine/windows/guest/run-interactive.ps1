# Runs a .cmd file or program as the logged-on user hlab in the console session,
# not elevated (scheduled task, logon type Interactive, run level Limited),
# with output in a log file. Returns at once; poll the .done file (exit code).
# No .done file: still running, ended by the -Hours limit, or the guest restarted.
# Usage: run-interactive.ps1 -Name <task> -Command <.cmd file or program with arguments> -Dir <working dir> [-Hours n]
param([string]$Name, [string]$Command, [string]$Dir = 'C:\Users\hlab', [int]$Hours = 6)
$ErrorActionPreference = 'Stop'
$log = "C:\hlabsetup\$Name.log"; $done = "C:\hlabsetup\$Name.done"; $bat = "C:\hlabsetup\$Name.cmd"
Unregister-ScheduledTask -TaskName $Name -Confirm:$false -ErrorAction SilentlyContinue
Remove-Item $log, $done -ErrorAction SilentlyContinue
# "call": a .cmd started without it never returns here. The .done file appears complete (move).
Set-Content -Encoding ASCII $bat "@echo off`r`ncd /d $Dir`r`ncall $Command > $log 2>&1`r`n> $done.tmp echo %errorlevel%`r`nmove /y $done.tmp $done > nul`r`n"
$a = New-ScheduledTaskAction -Execute cmd.exe -Argument "/c $bat" -WorkingDirectory $Dir
$p = New-ScheduledTaskPrincipal -UserId "$env:COMPUTERNAME\hlab" -LogonType Interactive -RunLevel Limited
$s = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Hours $Hours) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName $Name -Action $a -Principal $p -Settings $s | Out-Null
Start-ScheduledTask -TaskName $Name
"started $Name"
