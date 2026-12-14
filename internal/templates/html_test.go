package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestItemControls(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		folder, readOnly, preview bool
	}{
		{"notes & ideas.txt", false, false, true},
		{"photo.png", false, true, false},
		{"readme.md", false, true, true},
		{"nested.txt", true, false, false},
		{"archive", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name)
			var err error
			if tc.folder {
				err = os.Mkdir(path, 0700)
			} else {
				err = os.WriteFile(path, []byte("hello"), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			entry := fs.FileInfoToDirEntry(info)
			var row string
			if tc.folder {
				row = CreateFolderRow(entry, "", info, tc.readOnly)
			} else {
				row = CreateFileRow(entry, "", info, nil, tc.readOnly, func(n int64) (float64, string) { return float64(n), "bytes" })
			}
			for fragment, want := range map[string]bool{
				`data-action="more"`:     true,
				`data-action="download"`: !tc.folder,
				`data-action="open"`:     !tc.folder,
				`href="/?path=`:          tc.folder,
				`data-writable="true"`:   !tc.readOnly,
				`data-preview="true"`:    tc.preview,
				`data-path="` + CreateEncodedPath("", tc.name) + `"`: true,
				`onclick=`:              false,
				`notes &amp; ideas.txt`: strings.Contains(tc.name, "&"),
			} {
				if strings.Contains(row, fragment) != want {
					t.Errorf("expected %q present=%v in %s", fragment, want, row)
				}
			}
		})
	}
}
