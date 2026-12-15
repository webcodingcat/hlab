//go:build linux

package profile

var (
	release = Profile{
		Name:        "release",
		ServiceName: "hlabd.service",
		DataDirName: "hlab",
		Tag:         "hlab",
		Group:       "hlab",
		Socket:      "/run/hlab/hlab.sock",
	}
	dev = Profile{
		Name:        "dev",
		ServiceName: "hlabd-dev.service",
		DataDirName: "hlab-dev",
		Tag:         "hlabdev",
		Group:       "hlab-dev",
		Socket:      "/run/hlab-dev/hlab.sock",
	}
)

// DefaultDataFolder is the default storage.data_folder of the current
// profile: /var/lib/<n>/data.
func DefaultDataFolder() string {
	return "/var/lib/" + Current().DataDirName + "/data"
}
