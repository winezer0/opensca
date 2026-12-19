package cache

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingCacheReader struct{ sent bool }

func (r *failingCacheReader) Read(p []byte) (int, error) {
	if !r.sent {
		r.sent = true
		return copy(p, "partial"), nil
	}
	return 0, io.ErrUnexpectedEOF
}

func TestSaveDoesNotPublishIncompleteCache(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new cache", true: "existing valid cache"}[existing], func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "entry")
			if existing {
				if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if Save(path, &failingCacheReader{}) {
				t.Fatal("failed copy reported success")
			}
			data, err := os.ReadFile(path)
			if existing && (err != nil || string(data) != "old") {
				t.Fatalf("valid cache lost: %q %v", data, err)
			}
			if !existing && !os.IsNotExist(err) {
				t.Fatalf("incomplete cache published: %q %v", data, err)
			}
			files, err := os.ReadDir(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if existing {
				want = 1
			}
			if len(files) != want {
				t.Fatalf("temporary cache leaked: %v", files)
			}
		})
	}
}

func TestSaveAtomicallyReplacesValidCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "entry")
	for _, value := range []string{"old", "new"} {
		if !Save(path, strings.NewReader(value)) {
			t.Fatal("valid cache save failed")
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != value {
			t.Fatalf("cache=%q err=%v", data, err)
		}
	}
}

func TestSaveCannotReplaceDirectory(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "entry")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if Save(path, strings.NewReader("complete")) {
		t.Fatal("rename failure reported success")
	}
	files, err := os.ReadDir(parent)
	if err != nil || len(files) != 1 || !files[0].IsDir() {
		t.Fatalf("target changed or temporary file leaked: %v %v", files, err)
	}
}
