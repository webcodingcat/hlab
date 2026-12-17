package storageagent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/webcodingcat/hlab/internal/agentapi"
)

// sshdConfigFile is the one sshd configuration of the storage VM, written
// whole by the agent; agentBinary is where the storage VM installs
// hlab-agent, inside /usr so that the chroots see it.
const (
	sshdConfigFile = "/etc/ssh/sshd_config"
	agentBinary    = "/usr/local/sbin/hlab-agent"
)

// Groups of the storage VM's accounts that sshd_config refers to.
const (
	GroupLogin    = "hlab-login"    // every account of doc not skipped (AllowGroups)
	GroupSSH      = "hlab-ssh"      // accounts with SSH on (port 23 allowed)
	GroupSSHRO    = "hlab-ssh-ro"   // accounts with SSH on that are read-only
	GroupWrite    = "hlab-write"    // accounts that may write (port 22 without -R)
	GroupInternal = "hlab-internal" // accounts not reachable externally
)

// SSHDGroups returns the sorted members of every group above (each group
// present, possibly empty) for the boxes and subaccounts of doc not in
// skipped; a skipped box takes its subaccounts with it. A box's own
// account is never read-only.
func SSHDGroups(doc agentapi.Storage, skipped map[string]bool) map[string][]string {
	g := map[string][]string{}
	for _, n := range []string{GroupLogin, GroupSSH, GroupSSHRO, GroupWrite, GroupInternal} {
		g[n] = []string{}
	}
	add := func(user string, a agentapi.Access) {
		g[GroupLogin] = append(g[GroupLogin], user)
		if !a.ReadOnly {
			g[GroupWrite] = append(g[GroupWrite], user)
		}
		if a.SSH {
			g[GroupSSH] = append(g[GroupSSH], user)
			if a.ReadOnly {
				g[GroupSSHRO] = append(g[GroupSSHRO], user)
			}
		}
		if !a.ReachableExternally {
			g[GroupInternal] = append(g[GroupInternal], user)
		}
	}
	for _, b := range doc.Boxes {
		if skipped[b.User] {
			continue
		}
		add(b.User, agentapi.Access{SSH: b.Access.SSH, ReachableExternally: b.Access.ReachableExternally})
		for _, s := range b.Subaccounts {
			if !skipped[s.User] {
				add(s.User, s.Access)
			}
		}
	}
	for _, m := range g {
		slices.Sort(m)
	}
	return g
}

// SSHDConfig returns the whole sshd configuration of the storage VM. It
// names no account: access follows membership of the groups above, which
// sshd reads at every login, so box and account changes need no reload
// (E117, E118). It depends only on doc.HostNet and doc.PublicRange.
//
// Port 22 runs internal-sftp in the account's chroot, read-only unless the
// account is in hlab-write; port 23 runs hlab-agent storage-shell for
// accounts in hlab-ssh (with -ro in hlab-ssh-ro) and refuses the others.
// Keys come from hlab-agent storage-keys on both ports. Accounts in
// hlab-internal are refused for sources outside the public range or inside
// the host's transit network. Only accounts in hlab-login may log in.
//
// sshd applies the first value of a keyword among the matching Match
// blocks over the global one, so the specific blocks come first.
func SSHDConfig(doc agentapi.Storage) string {
	var c strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&c, format+"\n", args...) }
	line("# Written by hlab-agent (role storage); every apply replaces it.")
	line("Port 22")
	line("Port 23")
	line("PermitRootLogin no")
	line("PasswordAuthentication yes")
	line("KbdInteractiveAuthentication no")
	line("PubkeyAuthentication yes")
	line("UsePAM yes")
	line("AuthorizedKeysFile none")
	line("AuthorizedKeysCommand %s storage-keys %%u", agentBinary)
	line("AuthorizedKeysCommandUser root")
	line("DisableForwarding yes")
	line("PermitTTY no")
	line("PermitUserRC no")
	line("PermitTunnel no")
	line("PrintMotd no")
	line("ChrootDirectory %s/%%u", chrootBase)
	line("Subsystem sftp internal-sftp")
	line("ForceCommand internal-sftp -R -d %s", chrootHome)
	line("AllowGroups %s", GroupLogin)

	line("Match Group %s Address %s", GroupInternal, doc.HostNet.Masked())
	line("\tDenyUsers *")
	if doc.PublicRange.IsValid() {
		line("Match Group %s Address *,!%s", GroupInternal, doc.PublicRange.Masked())
		line("\tDenyUsers *")
	}
	line("Match LocalPort 23 User *,!root")
	line("\tAllowGroups %s", GroupSSH)
	line("Match LocalPort 23 Group %s", GroupSSHRO)
	line("\tForceCommand %s storage-shell -ro", agentBinary)
	line("Match LocalPort 23")
	line("\tForceCommand %s storage-shell", agentBinary)
	line("Match LocalPort 22 Group %s", GroupWrite)
	line("\tForceCommand internal-sftp -d %s", chrootHome)
	return c.String()
}
