#!/usr/bin/env bash
# desktop-prepare.sh <system>: runs in the guest as tester, in the desktop session's reach (desktop.sh feeds it over
# SSH). Removes the first-login screens for good and turns screen lock and display power-off off (E203, E194).
set -euo pipefail
export XDG_RUNTIME_DIR=/run/user/$(id -u)
export DBUS_SESSION_BUS_ADDRESS=unix:path=$XDG_RUNTIME_DIR/bus
export DISPLAY=${DISPLAY:-:0}
kw() {
  local t
  t=$(command -v kwriteconfig6 || command -v kwriteconfig5) || { echo "no kwriteconfig found" >&2; return 1; }
  "$t" "$@"
}
plasma() {
  kw --file kscreenlockerrc --group Daemon --key Autolock false
  kw --file kscreenlockerrc --group Daemon --key LockOnResume false
  local g
  for g in AC Battery LowBattery; do
    kw --file powerdevilrc --group $g --group Display --key TurnOffDisplayIdleTimeoutSec -- -1
    kw --file powerdevilrc --group $g --group Display --key DimDisplayWhenIdle false
    kw --file powerdevilrc --group $g --group SuspendAndShutdown --key AutoSuspendAction 0
  done
  pkill -f plasma-welcome || true
}
gnome() {
  gsettings set org.gnome.desktop.session idle-delay 0
  gsettings set org.gnome.desktop.screensaver lock-enabled false
  gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-ac-type nothing
}
case ${1:-} in
  kubuntu-26.04)
    kw --file plasma-welcomerc --group General --key LastSeenVersion 99.0.0
    plasma ;;
  cachyos)
    rm -f ~/.config/autostart/cachyos-hello.desktop; pkill -f cachyos-hello || true
    plasma ;;
  ubuntu-26.04)
    mkdir -p ~/.config/gnome-initial-setup
    touch ~/.config/gnome-initial-setup/upgrade-26.04-done ~/.config/gnome-initial-setup-done
    pkill -f gnome-initial-setup || true
    gnome ;;
  mint-27)
    mkdir -p ~/.linuxmint/mintwelcome; touch ~/.linuxmint/mintwelcome/norun.flag; pkill -f mintwelcome || true
    gsettings set org.cinnamon.desktop.session idle-delay 0
    gsettings set org.cinnamon.desktop.screensaver lock-enabled false
    gsettings set org.cinnamon.settings-daemon.plugins.power sleep-display-ac 0
    gsettings set org.cinnamon.settings-daemon.plugins.power sleep-inactive-ac-timeout 0 ;;
  debian-13)
    xfconf-query -c xfce4-screensaver -n -t bool -p /saver/enabled -s false
    xfconf-query -c xfce4-screensaver -n -t bool -p /lock/enabled -s false
    xfconf-query -c xfce4-power-manager -n -t bool -p /xfce4-power-manager/dpms-enabled -s false
    xset s off -dpms 2>/dev/null || true ;;
  *) echo "usage: desktop-prepare.sh <system>" >&2; exit 2 ;;
esac
