# Starts the dev cloud, asks its API, stops it and waits until the service has stopped. Not elevated.
$h = 'C:\Users\hlab\hlab\bin\hlab.exe'; $t = Get-Date
"elevated: $(([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole('Administrators')); service path: $((Get-CimInstance Win32_Service -Filter "Name='hlab-dev'").PathName)"
(go version -m C:\Users\hlab\hlab\bin\hlabd.exe | Select-String "vcs\.").Line.Trim()
& $h cloud start 2>&1 | Select-Object -Last 5; $rc = $LASTEXITCODE
$end = (Get-Date).AddMinutes(20)
while (($s = (& $h cloud status --output json | ConvertFrom-Json).state) -ne 'running') { if ($s -eq 'refused' -or (Get-Date) -gt $end) { "state $s, start rc $rc"; exit 1 }; Start-Sleep 2 }
"running after $([int]((Get-Date)-$t).TotalSeconds) s"
Get-Process hlabd | ForEach-Object { "hlabd pid $($_.Id) started $($_.StartTime)" }
$c = curl.exe -s -o NUL -w '%{http_code}' http://api.hetzner.internal/v1/servers
"API without token: HTTP $c"; $ok = $c -eq '401'
& $h cloud stop 2>&1 | Select-Object -Last 2
$end = (Get-Date).AddMinutes(10)
while ((Get-Service hlab-dev).Status -ne 'Stopped') { if ((Get-Date) -gt $end) { 'did not stop'; exit 1 }; Start-Sleep 2 }
"stopped after $([int]((Get-Date)-$t).TotalSeconds) s"
if (-not $ok) { exit 1 }; exit 0
