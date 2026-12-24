# The checked Linux systems of the test machine, one table for every Linux script (sourced).
# name, SSH port, install family (install/<family>.sh), desktop session
TM_SYSTEMS="cachyos kubuntu-26.04 ubuntu-26.04 debian-13 mint-27"
_tm_row() {
  case $1 in
    cachyos)       echo "2241 cachyos plasma" ;;
    kubuntu-26.04) echo "2242 kubuntu plasma" ;;
    ubuntu-26.04)  echo "2243 ubuntu gnome" ;;
    debian-13)     echo "2244 debian xfce" ;;
    mint-27)       echo "2245 mint cinnamon" ;;
    *) return 1 ;;
  esac
}
# sys_setup <system>: (the port plus HLAB_TM_LINUX_PORT_OFFSET, default 0) sets SYS, PORT, FAMILY, DESKTOP, V (the VM folder) and returns 1 for an unknown system
sys_setup() {
  local row
  row=$(_tm_row "$1") || return 1
  SYS=$1; read -r PORT FAMILY DESKTOP <<<"$row"
  PORT=$((PORT + ${HLAB_TM_LINUX_PORT_OFFSET:-0}))
  V=${HLAB_TM_LINUX_VMS:-$HOME/vm/linux}/$SYS
  return 0
}
