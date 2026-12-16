//go:build linux

package linux

// FirewallFacts is what the firewall check reads.
type FirewallFacts struct {
	BridgeNFCallIptables bool // /proc/sys/net/bridge/bridge-nf-call-iptables is 1
	UFW                  bool // /etc/ufw/ufw.conf has ENABLED=yes
	Firewalld            bool // org.fedoraproject.FirewallD1 has an owner
	DockerUser           bool // chain DOCKER-USER exists in table ip filter
}
