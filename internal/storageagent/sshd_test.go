package storageagent_test

import (
	"maps"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/agentapi"
	"github.com/webcodingcat/hlab/internal/storageagent"
)

// sshdGroups are the groups sshd_config refers to.
var sshdGroups = []string{
	storageagent.GroupLogin, storageagent.GroupSSH, storageagent.GroupSSHRO,
	storageagent.GroupWrite, storageagent.GroupInternal,
}

// membership turns account -> groups into group -> sorted accounts, with
// every group of sshdGroups present.
func membership(of map[string][]string) map[string][]string {
	out := map[string][]string{}
	for _, g := range sshdGroups {
		out[g] = []string{}
	}
	for user, groups := range of {
		for _, g := range groups {
			out[g] = append(out[g], user)
		}
	}
	for _, g := range sshdGroups {
		slices.Sort(out[g])
	}
	return out
}

// testSSHD: the sshd configuration names no account and depends only on
// the host's addresses, and SSHDGroups puts each account into the groups
// its access settings ask for.
func testSSHD(t *testing.T) {
	base := protocolDoc()

	other := protocolDoc()
	ob := box("u100005", "198.19.0.25")
	ob.Hashes = account(ob.User)
	ob.Access = agentapi.Access{SSH: true, ReadOnly: true}
	ob.Subaccounts = []agentapi.Subaccount{{User: "u100005-sub1", HomeDir: "x", Hashes: account("u100005-sub1"),
		Access: agentapi.Access{SSH: true, ReachableExternally: true}}}
	b1 := other.Boxes[1]
	b1.Access = agentapi.Access{SSH: true, ReachableExternally: true}
	other.Boxes = []agentapi.Box{b1, ob}

	hostNet := protocolDoc()
	hostNet.HostNet = netip.MustParsePrefix("198.19.0.4/30")
	publicRange := protocolDoc()
	publicRange.PublicRange = netip.MustParsePrefix("198.18.0.0/15")

	configs := []struct {
		name string
		a, b agentapi.Storage
		same bool
	}{
		{"boxes_and_access_ignored", base, other, true},
		{"host_net_changes", base, hostNet, false},
		{"public_range_changes", base, publicRange, false},
	}
	for _, c := range configs {
		t.Run("config/"+c.name, func(t *testing.T) {
			ca, cb := storageagent.SSHDConfig(c.a), storageagent.SSHDConfig(c.b)
			for _, doc := range []agentapi.Storage{c.a, c.b} {
				conf := storageagent.SSHDConfig(doc)
				for _, b := range doc.Boxes {
					users := []string{b.User}
					for _, s := range b.Subaccounts {
						users = append(users, s.User)
					}
					for _, u := range users {
						if strings.Contains(conf, u) {
							t.Errorf("sshd configuration names account %s:\n%s", u, conf)
						}
					}
				}
			}
			if (ca == cb) != c.same {
				t.Errorf("configurations equal = %v, want %v\nfirst:\n%s\nsecond:\n%s", ca == cb, c.same, ca, cb)
			}
		})
	}

	roBox := box("u100010", "198.19.0.30")
	roBox.Access = agentapi.Access{SSH: true, ReadOnly: true, ReachableExternally: true}
	roBox.Subaccounts = []agentapi.Subaccount{
		{User: "u100010-sub1", HomeDir: "ro", Access: agentapi.Access{SSH: true, ReadOnly: true}},
		{User: "u100010-sub2", HomeDir: "rw", Access: agentapi.Access{SSH: true, ReachableExternally: true}},
	}
	roDoc := protocolDoc()
	roDoc.Boxes = []agentapi.Box{roBox}

	// The accounts of protocolDoc and their groups.
	login, ssh, ro, write, internal := storageagent.GroupLogin, storageagent.GroupSSH,
		storageagent.GroupSSHRO, storageagent.GroupWrite, storageagent.GroupInternal
	b0 := map[string][]string{
		"u100000":      {login, ssh, write},
		"u100000-sub1": {login, internal},
		"u100000-sub2": {login, write},
		"u100000-sub3": {login, write},
	}
	rest := map[string][]string{
		"u100001": {login, write, internal},
		"u100002": {login, write, internal},
	}
	join := func(ms ...map[string][]string) map[string][]string {
		out := map[string][]string{}
		for _, m := range ms {
			for k, v := range m {
				out[k] = v
			}
		}
		return out
	}
	withoutSub1 := join(b0, rest)
	delete(withoutSub1, "u100000-sub1")

	groups := []struct {
		name    string
		doc     agentapi.Storage
		skipped map[string]bool
		want    map[string][]string
	}{
		{"by_access", base, nil, join(b0, rest)},
		{"ssh_and_read_only", roDoc, nil, map[string][]string{
			"u100010":      {login, ssh, write},
			"u100010-sub1": {login, ssh, ro, internal},
			"u100010-sub2": {login, ssh, write},
		}},
		{"skipped_box", base, map[string]bool{"u100000": true}, rest},
		{"skipped_subaccount", base, map[string]bool{"u100000-sub1": true}, withoutSub1},
	}
	for _, c := range groups {
		t.Run("groups/"+c.name, func(t *testing.T) {
			got := storageagent.SSHDGroups(c.doc, c.skipped)
			want := membership(c.want)
			if len(got) != len(sshdGroups) {
				t.Errorf("groups %v, want exactly %v", slices.Sorted(maps.Keys(got)), sshdGroups)
			}
			for _, g := range sshdGroups {
				members, ok := got[g]
				if !ok {
					t.Errorf("group %s missing", g)
					continue
				}
				if !slices.Equal(members, want[g]) {
					t.Errorf("group %s = %v, want %v", g, members, want[g])
				}
			}
		})
	}
}
