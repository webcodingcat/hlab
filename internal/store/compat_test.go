package store_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/disks"
	"github.com/webcodingcat/hlab/internal/store"
)

// The fixture testdata/v0.1.0-state.sql is a state written by hlab v0.1.0.
// It was made once in a worktree of tag v0.1.0: a small program there
// opened a new state with v0.1.0's store.Open, created project "web" with a
// token and an action, and stored one document of every resource type
// with store.Put. Each document was a value of v0.1.0's record type
// (servers.Record, volumes.Record, images.Record, sshkeys.Key,
// placementgroups.Group, the Record types of networks, firewalls,
// floatingips, primaryips, loadbalancers, certificates and zones, and
// storageboxes.Record, SubaccountRecord and SnapshotRecord), so the JSON
// is v0.1.0's encoding. Disk paths are written as v0.1.0's filepath.Join
// builds them on Windows, with the data folder replaced by the placeholder
// @DATA@. `sqlite3 state.db .dump` gave the SQL; `.dump` does not keep
// `PRAGMA user_version`, so the file ends with it.
const fixtureDataPlaceholder = "@DATA@"

// v010ServerDisk is the system disk of server 1 as v0.1.0's servers module
// names it (reconcile.go: <data>\disks\server-<id>.vhdx). v0.1.0 keeps it
// in the VM, not in the state, so it is not in the fixture.
const v010ServerDisk = `@DATA@\disks\server-1.vhdx`

// loadFixture writes the v0.1.0 state into a new SQLite file with
// dataFolder in place of the placeholder, and returns the file's path.
func loadFixture(t *testing.T, dataFolder string) string {
	t.Helper()
	dump, err := os.ReadFile(filepath.Join("testdata", "v0.1.0-state.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// The placeholder sits inside JSON strings inside SQL string literals.
	var enc bytes.Buffer
	e := json.NewEncoder(&enc)
	e.SetEscapeHTML(false)
	if err := e.Encode(dataFolder); err != nil {
		t.Fatal(err)
	}
	inJSON := strings.TrimSuffix(strings.TrimSpace(enc.String()), `"`)[1:]
	inSQL := strings.ReplaceAll(inJSON, "'", "''")
	path := filepath.Join(t.TempDir(), "state.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(strings.ReplaceAll(string(dump), fixtureDataPlaceholder, inSQL)); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return path
}

// schemaOf returns every entry of sqlite_master of the SQLite file at path.
func schemaOf(t *testing.T, path string) []string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(`SELECT type || ' ' || name || ' ' || tbl_name || ': ' || COALESCE(sql, '') FROM sqlite_master ORDER BY type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

type storedDoc struct {
	kind      string
	id        int64
	projectID int64
	doc       []byte
}

// docsOf returns every resource document of the SQLite file at path.
func docsOf(t *testing.T, path string) []storedDoc {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(`SELECT kind, id, COALESCE(project_id, 0), doc FROM resources ORDER BY kind, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []storedDoc
	for rows.Next() {
		var d storedDoc
		var doc string
		if err := rows.Scan(&d.kind, &d.id, &d.projectID, &doc); err != nil {
			t.Fatal(err)
		}
		d.doc = []byte(doc)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// fromWindows turns a path v0.1.0 wrote on Windows into a path of this
// platform: unchanged on Windows, backslashes as separators elsewhere.
func fromWindows(p string) string {
	return filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))
}

func testPLAT03(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	path := loadFixture(t, data)
	schema := schemaOf(t, path)
	docs := docsOf(t, path)
	if len(docs) == 0 {
		t.Fatal("the fixture holds no resource documents")
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("Open of the v0.1.0 state: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	var rescue, volume, image string
	err = st.Tx(func(tx store.Tx) error {
		for _, d := range docs {
			got, err := store.Get[json.RawMessage](tx, d.kind, d.projectID, d.id)
			if err != nil {
				t.Errorf("Get(%s %d): %v", d.kind, d.id, err)
				continue
			}
			if !bytes.Equal(got, d.doc) {
				t.Errorf("Get(%s %d) =\n%s\nwant\n%s", d.kind, d.id, got, d.doc)
			}
		}
		var srv struct {
			Hlab struct {
				Rescue struct {
					DiskPath string `json:"disk_path"`
				} `json:"rescue"`
			} `json:"_hlab"`
		}
		var withPath struct {
			Hlab struct {
				Path string `json:"path"`
			} `json:"_hlab"`
		}
		for _, r := range []struct {
			kind string
			id   int64
			doc  any
			out  *string
			from func() string
		}{
			{"servers", 1, &srv, &rescue, func() string { return srv.Hlab.Rescue.DiskPath }},
			{"volumes", 3, &withPath, &volume, func() string { return withPath.Hlab.Path }},
			{"images", 4, &withPath, &image, func() string { return withPath.Hlab.Path }},
		} {
			raw, err := store.Get[json.RawMessage](tx, r.kind, 1, r.id)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, r.doc); err != nil {
				return err
			}
			*r.out = r.from()
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read the v0.1.0 state: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	if v := userVersion(t, path); v != 2 {
		t.Errorf("user_version after Open = %d, want 2", v)
	}
	if got := schemaOf(t, path); strings.Join(got, "\n") != strings.Join(schema, "\n") {
		t.Errorf("schema after Open =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(schema, "\n"))
	}

	for _, c := range []struct {
		name, got, want string
	}{
		{"server", disks.Server(data, 1, "vhdx"), fromWindows(strings.ReplaceAll(v010ServerDisk, fixtureDataPlaceholder, data))},
		{"rescue", disks.ServerRescue(data, 1, "vhdx"), fromWindows(rescue)},
		{"volume", disks.Volume(data, 3, "vhdx"), fromWindows(volume)},
		{"image", disks.Image(data, 4, "vhdx"), fromWindows(image)},
	} {
		if c.got != c.want {
			t.Errorf("%s disk = %s, want %s (v0.1.0)", c.name, c.got, c.want)
		}
	}
}
