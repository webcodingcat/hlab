// Command tmscreen drives and reads the desktop of a test machine VM over QMP: the tray steps and the
// screenshot sheet of "task tm:linux:tray".
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/webcodingcat/hlab/tools/tmscreen/sheet"
)

var desktops = map[string]bool{"plasma": true, "gnome": true, "cinnamon": true, "xfce": true}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: tmscreen notice|tray -qmp <sock> -desktop <plasma|gnome|cinnamon|xfce> -out <dir>
       tmscreen sheet -out <file.html> -title <text> <run dir> <system>...`)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	sock := fs.String("qmp", "", "QMP socket")
	desktop := fs.String("desktop", "", "desktop")
	out := fs.String("out", "", "output directory (file for sheet)")
	title := fs.String("title", "", "sheet title")
	if len(os.Args) < 3 || fs.Parse(os.Args[2:]) != nil {
		usage()
	}
	var ok bool
	var err error
	switch cmd {
	case "notice", "tray":
		if *sock == "" || *out == "" || !desktops[*desktop] {
			usage()
		}
		if cmd == "notice" {
			ok, err = notice(*sock, *out)
		} else {
			ok, err = runTray(*sock, *desktop, *out)
		}
	case "sheet":
		if *out == "" || fs.NArg() < 2 {
			usage()
		}
		ok, err = true, writeSheet(*out, *title, fs.Arg(0), fs.Args()[1:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tmscreen:", err)
		os.Exit(1)
	}
	if !ok {
		os.Exit(1)
	}
}

func writeSheet(file, title, dir string, systems []string) error {
	entries, err := sheet.Load(dir, systems)
	if err != nil {
		return err
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	if err := sheet.Write(f, title, entries); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
