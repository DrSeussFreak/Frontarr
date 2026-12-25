package main

import (
	"encoding/json"
	"testing"
)

func TestBrowsePlexFolders(t *testing.T) {
	a, _, _, do := setup(t)
	var d struct {
		Path, Up string
		Folders  []plexFolder
	}
	code, b := do("GET", "/api/libraries/browse", nil)
	json.Unmarshal([]byte(b), &d)
	if code != 200 || len(d.Folders) != 2 || d.Folders[0].Path != "/data" || d.Up != "" {
		t.Fatal(code, b)
	}
	code, b = do("GET", "/api/libraries/browse?path=%2Fdata", nil)
	json.Unmarshal([]byte(b), &d)
	if code != 200 || len(d.Folders) != 2 || d.Folders[0].Title != "Films" || d.Path != "/data" || d.Up != "/" {
		t.Fatal(code, b)
	}
	for in, want := range map[string]string{"/data/films": "/data", "/data/films/": "/data", "/data": "/", "/": "", "": "", `D:\Films\Kids`: `D:\Films`, `D:\Films`: `D:\`, `D:\`: "", `\\nas\share\films`: `\\nas\share`} {
		if got := folderAbove(in); got != want {
			t.Errorf("above %q: %q, want %q", in, got, want)
		}
	}
	// Only the owner looks around the server's disks.
	a.st.db.Exec(`UPDATE users SET owner=0`)
	if code, _ := do("GET", "/api/libraries/browse", nil); code == 200 {
		t.Error("someone who isn't the owner saw the folders")
	}
}
