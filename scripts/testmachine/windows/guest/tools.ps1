# Installs the Windows development tools of SPEC.md "Machine prerequisites"
# into C:\tools (portable archives, no winget). Run elevated over SSH as hlab.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = 'Tls12'
$t = 'C:\tools'
New-Item -ItemType Directory -Force "$t\bin", "$t\dl" | Out-Null

function Get-Asset($repo, $pattern) {
  $r = Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest"
  $a = $r.assets | Where-Object name -like $pattern | Select-Object -First 1
  if (-not $a) { throw "no asset $pattern in $repo $($r.tag_name)" }
  "$repo $($r.tag_name): $($a.name)" | Write-Host
  $a.browser_download_url
}
function Get-Zip($url, $dest) {
  $f = Join-Path "$t\dl" ([IO.Path]::GetFileName($url))
  Invoke-WebRequest $url -OutFile $f
  Expand-Archive $f $dest -Force
}

# Go (newest 1.x)
$gov = (Invoke-RestMethod 'https://go.dev/dl/?mode=json')[0].version
Write-Host "go $gov"
if (Test-Path "$t\go") { Remove-Item -Recurse -Force "$t\go" }
Get-Zip "https://go.dev/dl/$gov.windows-amd64.zip" $t

# Node.js 24 LTS (newest 24.x)
$n = ((Invoke-RestMethod https://nodejs.org/dist/index.json) | ForEach-Object { $_ } | Where-Object version -like 'v24.*' | Select-Object -First 1).version
Write-Host "node $n"
Get-Zip "https://nodejs.org/dist/$n/node-$n-win-x64.zip" $t
if (Test-Path "$t\node") { Remove-Item -Recurse -Force "$t\node" }
Rename-Item "$t\node-$n-win-x64" node

# Task, golangci-lint, hcloud, OpenTofu: single executables into C:\tools\bin
Get-Zip (Get-Asset go-task/task 'task_windows_amd64.zip') "$t\x-task"
Copy-Item "$t\x-task\task.exe" "$t\bin" -Force
Get-Zip (Get-Asset golangci/golangci-lint '*windows-amd64.zip') "$t\x-lint"
Copy-Item (Get-ChildItem -Recurse "$t\x-lint" -Filter golangci-lint.exe).FullName "$t\bin" -Force
Get-Zip (Get-Asset hetznercloud/cli 'hcloud-windows-amd64.zip') "$t\x-hcloud"
Copy-Item (Get-ChildItem -Recurse "$t\x-hcloud" -Filter hcloud.exe).FullName "$t\bin" -Force
Get-Zip (Get-Asset opentofu/opentofu 'tofu_*_windows_amd64.zip') "$t\x-tofu"
Copy-Item "$t\x-tofu\tofu.exe" "$t\bin" -Force

# Git (MinGit, for the clone and Go's VCS stamping)
if (Test-Path "$t\git") { Remove-Item -Recurse -Force "$t\git" }
Get-Zip (Get-Asset git-for-windows/git 'MinGit-*-64-bit.zip') "$t\git"

# .NET SDK for WiX as a dotnet tool
Invoke-WebRequest https://dot.net/v1/dotnet-install.ps1 -OutFile "$t\dl\dotnet-install.ps1"
& "$t\dl\dotnet-install.ps1" -Channel 10.0 -InstallDir "$t\dotnet" -NoPath

# PATH (machine) and DOTNET_ROOT
$add = "$t\go\bin;$t\node;$t\bin;$t\git\cmd;$t\dotnet"
$mp = [Environment]::GetEnvironmentVariable('Path', 'Machine')
if ($mp -notlike "*$t\bin*") { [Environment]::SetEnvironmentVariable('Path', "$mp;$add", 'Machine') }
[Environment]::SetEnvironmentVariable('DOTNET_ROOT', "$t\dotnet", 'Machine')
$up = [Environment]::GetEnvironmentVariable('Path', 'User')
$userAdd = "$env:USERPROFILE\go\bin;$env:USERPROFILE\.dotnet\tools"
if ($up -notlike '*.dotnet\tools*') { [Environment]::SetEnvironmentVariable('Path', "$up;$userAdd", 'User') }
$env:Path = "$mp;$add;$userAdd"; $env:DOTNET_ROOT = "$t\dotnet"

# WiX 7 and its extensions (setup.md)
dotnet tool install --global wix --version "7.*"
wix eula accept wix7
$wv = (wix --version).Split('+')[0]
wix extension add -g "WixToolset.Util.wixext/$wv"
wix extension add -g "WixToolset.BootstrapperApplications.wixext/$wv"

go version; node --version; task --version; golangci-lint --version; hcloud version; tofu version; git --version; wix --version
