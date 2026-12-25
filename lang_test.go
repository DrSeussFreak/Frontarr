package main

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

// Every dictionary in web/lang is sound: it parses, says what it is, and a
// sentence with values in it ({}) keeps the same number of them.
func TestLanguages(t *testing.T) {
	static, _ := fs.Sub(webFiles, "web")
	files, err := fs.Glob(static, "lang/*.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no dictionaries in web/lang:", err)
	}
	for _, f := range files {
		b, _ := fs.ReadFile(static, f)
		var d struct {
			Name, Code      string
			Strings, Pieces map[string]string
		}
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(f, err)
		}
		if d.Name == "" || "lang/"+d.Code+".json" != f || len(d.Strings) < 100 {
			t.Error(f, "name, code or strings missing")
		}
		for _, group := range []map[string]string{d.Strings, d.Pieces} {
			for k, v := range group {
				if strings.Count(k, "{}") != strings.Count(v, "{}") || strings.TrimSpace(v) == "" {
					t.Errorf("%s: %q -> %q", f, k, v)
				}
			}
		}
	}
	// The page loads the translator before everything else, with its version on it.
	page := string(versionedIndex(static))
	if i, j := strings.Index(page, `"i18n.js?v=`), strings.Index(page, `"app.js?v=`); i < 0 || j < i {
		t.Error("i18n.js isn't loaded before app.js")
	}
}
