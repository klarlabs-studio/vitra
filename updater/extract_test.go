package updater

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// zipped is an archive with its entries in the given order.
func zipped(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h, body := &zip.FileHeader{Name: e.name}, e.body
		switch {
		case e.link != "":
			h.SetMode(fs.ModeSymlink | 0o777)
			body = e.link
		case e.dir:
			h.Name += "/"
			h.SetMode(fs.ModeDir | 0o755)
		default:
			h.SetMode(0o644)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallArchive_Links(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	for name, tc := range map[string]struct {
		entries []entry
		ok      bool
	}{
		"to a file":         {[]entry{{name: "app/bin", body: "x"}, {name: "app/run", link: "bin"}}, true},
		"before its target": {[]entry{{name: "app/run", link: "lib/bin"}, {name: "app/lib/bin", body: "x"}}, true},
		"as in a framework": {[]entry{
			{name: "app/F/Versions/A/F", body: "x"},
			{name: "app/F/Versions/Current", link: "A"},
			{name: "app/F/F", link: "Versions/Current/F"},
		}, true},
		"file below a link": {[]entry{{name: "app/lib", dir: true}, {name: "app/l", link: "lib"}, {name: "app/l/f", body: "x"}}, true},
		"up and back in":    {[]entry{{name: "app/a/f", body: "x"}, {name: "app/b/l", link: "../a/f"}}, true},
		"from the top":      {[]entry{{name: "./", dir: true}, {name: "./app/bin", body: "x"}, {name: "./app/run", link: "bin"}}, true},
		"to nothing":        {[]entry{{name: "app/bin", body: "x"}, {name: "app/l", link: "missing"}}, true},
		"two links, then a file": {[]entry{
			{name: "app/a/b", dir: true}, {name: "app/a/b/c", link: "../.."}, {name: "app/l", link: "a/b/c/../.."}, {name: "app/l/f", body: "x"},
		}, false},
		"two links, then a directory": {[]entry{
			{name: "app/a/b", dir: true}, {name: "app/a/b/c", link: "../.."}, {name: "app/l", link: "a/b/c/../.."}, {name: "app/l/d", dir: true},
		}, false},
		"two links, then a link": {[]entry{
			{name: "app/a/b", dir: true}, {name: "app/a/b/c", link: "../.."}, {name: "app/l", link: "a/b/c/../.."}, {name: "app/l/n", link: "f"},
		}, false},
		"two links": {[]entry{
			{name: "app/a/b", dir: true}, {name: "app/a/b/c", link: "../.."}, {name: "app/l", link: "a/b/c/../.."},
		}, false},
		"two links, the other way round": {[]entry{
			{name: "app/l", link: "a/b/c/../.."}, {name: "app/a/b", dir: true}, {name: "app/a/b/c", link: "../.."},
		}, false},
		"beside the installed folder": {[]entry{{name: "app/f", body: "x"}, {name: "app/l", link: ".."}}, false},
		"up":                          {[]entry{{name: "app/f", body: "x"}, {name: "app/l", link: "../../f"}}, false},
		"absolute":                    {[]entry{{name: "app/f", body: "x"}, {name: "app/l", link: "/etc/hosts"}}, false},
		"absolute, to nothing":        {[]entry{{name: "app/f", body: "x"}, {name: "app/l", link: "/no/such/file"}}, false},
		"to itself":                   {[]entry{{name: "app/f", body: "x"}, {name: "app/l", link: "l"}}, false},
	} {
		for kind, pack := range map[string]func(*testing.T, []entry) []byte{"tar.gz": tarGz, "zip": zipped} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				dir := t.TempDir()
				dest := filepath.Join(dir, "installs", "app")
				if err := os.Mkdir(filepath.Dir(dest), 0o755); err != nil {
					t.Fatal(err)
				}
				err := installArchive(kind, pack(t, tc.entries), dest)
				if (err == nil) != tc.ok {
					t.Errorf("error %v, want accepted: %v", err, tc.ok)
				}
				want := 0
				if tc.ok {
					want = 1
				}
				for at, n := range map[string]int{dir: 1, filepath.Dir(dest): want} {
					got, err := os.ReadDir(at)
					if err != nil {
						t.Fatal(err)
					}
					if len(got) != n {
						t.Errorf("%d entries beside the install, want %d: %v", len(got), n, got)
					}
				}
			})
		}
	}
}
