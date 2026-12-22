# WSL2 with Ubuntu 24.04 and the tools of setup.md. Run over SSH as hlab.
$ErrorActionPreference = 'Continue'
$d = 'Ubuntu-24.04'
# The inbox wsl.exe is a stub that cannot install itself over SSH: install the MSI.
wsl --version *> $null
if ($LASTEXITCODE -ne 0) {
  $ProgressPreference = 'SilentlyContinue'
  $r = Invoke-RestMethod https://api.github.com/repos/microsoft/WSL/releases/latest
  $a = $r.assets | Where-Object name -like '*x64.msi' | Select-Object -First 1
  Invoke-WebRequest $a.browser_download_url -OutFile C:\hlabsetup\wsl.msi
  Start-Process msiexec -Wait -ArgumentList '/i C:\hlabsetup\wsl.msi /qn /norestart'
}
wsl --set-default-version 2
wsl --install -d $d --no-launch --web-download
wsl -l -v
wsl -d $d -u root -- bash -c "id hlab >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo hlab; echo 'hlab ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/hlab; printf '[boot]\nsystemd=true\n[user]\ndefault=hlab\n' > /etc/wsl.conf"
wsl --terminate $d
wsl --set-default $d
wsl -d $d -u root -- bash -c "apt-get update -q && DEBIAN_FRONTEND=noninteractive apt-get install -y -q rsync borgbackup smbclient lftp curl ca-certificates >/dev/null && echo apt-ok"
wsl -d $d -- bash -lc "curl -LsSf https://astral.sh/uv/install.sh | sh >/dev/null && ~/.local/bin/uv tool install 'ansible-core>=2.22.0,<3' --with 'hcloud>=2.27.0,<3' && ~/.local/bin/ansible-galaxy collection install 'hetzner.hcloud:>=7.2.0,<8.0.0'"
wsl -d $d -- bash -lc "whoami; lsb_release -ds; ansible --version | head -1; ansible-galaxy collection list hetzner.hcloud | tail -1; rsync --version | head -1; borg --version; smbclient --version; lftp --version | head -1"
wsl --version
# Written files must reach the disk before anything restarts Windows: a WSL VM
# killed by a restart within about 30 s of the install leaves the new files empty.
wsl -d $d -u root -- sync
wsl --shutdown
