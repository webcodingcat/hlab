// Package disks builds the file names of the disks in the data folder. The
// extension comes from the platform (Platform.DiskExt, without the dot), so
// no other package writes a disk extension itself.
package disks

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// VolumeID is the volume ID of a volume disk path (volume-<id>.<ext>); ok is
// false for any other path.
func VolumeID(path string) (id int64, ok bool) {
	name := filepath.Base(path)
	rest, found := strings.CutPrefix(name, "volume-")
	if !found {
		return 0, false
	}
	num, _, _ := strings.Cut(rest, ".")
	id, err := strconv.ParseInt(num, 10, 64)
	return id, err == nil && id > 0
}

// Server is the system disk of server id: <data>/disks/server-<id>.<ext>.
func Server(data string, id int64, ext string) string {
	return filepath.Join(data, "disks", fmt.Sprintf("server-%d.%s", id, ext))
}

// ServerRescue is the rescue disk of server id:
// <data>/disks/server-<id>-rescue.<ext>.
func ServerRescue(data string, id int64, ext string) string {
	return filepath.Join(data, "disks", fmt.Sprintf("server-%d-rescue.%s", id, ext))
}

// Volume is the disk of volume id: <data>/volumes/volume-<id>.<ext>.
func Volume(data string, id int64, ext string) string {
	return filepath.Join(data, "volumes", fmt.Sprintf("volume-%d.%s", id, ext))
}

// Image is the disk of image (snapshot) id: <data>/images/image-<id>.<ext>.
func Image(data string, id int64, ext string) string {
	return filepath.Join(data, "images", fmt.Sprintf("image-%d.%s", id, ext))
}

// ImageGlob matches the disks of all images in the data folder.
func ImageGlob(data, ext string) string {
	return filepath.Join(data, "images", "image-*."+ext)
}
