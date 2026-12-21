# Puts the commit of C:\hlabsetup\commit.bundle into the checkout, creating it
# the first time. Ignored files (build output, node_modules) stay. Not elevated.
param([string]$Sha, [string]$Dir = 'C:\Users\hlab\hlab')
$ErrorActionPreference = 'Continue'
function Git { & git.exe @args; if ($LASTEXITCODE -ne 0) { Write-Host "git $args failed: $LASTEXITCODE"; exit 1 } }
# A running dev service holds bin\hlabd.exe: stop the cloud and wait (cloud stop returns early).
$hlab = "$Dir\bin\hlab.exe"
if ((Get-Service hlab-dev -ErrorAction SilentlyContinue).Status -notin $null, 'Stopped') {
  Write-Host "stopping the dev cloud"; & $hlab cloud stop
  $end = (Get-Date).AddMinutes(10)
  while ((Get-Service hlab-dev).Status -ne 'Stopped') { if ((Get-Date) -gt $end) { Write-Host 'cloud did not stop'; exit 1 }; Start-Sleep 2 }
}
if (-not (Test-Path "$Dir\.git")) { Git init -q $Dir }
Git -C $Dir fetch -q --no-tags C:\hlabsetup\commit.bundle '+HEAD:refs/heads/handover'
$dirty = git -C $Dir status --porcelain
if ($dirty) { Write-Host 'changed or left behind in the checkout, discarded:'; $dirty | Select-Object -First 20 | Write-Host }
Git -C $Dir -c advice.detachedHead=false checkout -q --force --detach $Sha
Git -C $Dir clean -fdq
$now = git -C $Dir rev-parse HEAD
if ($now -ne $Sha) { Write-Host "HEAD is $now, not $Sha"; exit 1 }
Write-Host "HEAD $now; status lines after checkout: $(@(git -C $Dir status --porcelain).Count)"
exit 0
