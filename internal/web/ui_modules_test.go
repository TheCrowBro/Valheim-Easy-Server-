package web

import (
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"testing"
)

// importRe finds the files a module loads: `from './x.js'`, a bare
// `import './x.js'` and `import('./x.js')`. Game modules are loaded by a
// path built at run time (games.js), so they are covered by the loop over
// every file below instead.
var importRe = regexp.MustCompile(`(?:from|import)\s*\(?\s*['"](\.{1,2}/[^'"]+)['"]`)

// TestPanelServesIndexAndEveryModule: the page loads, and every script
// under ui/assets (the shell, and each game's module) is served as
// JavaScript and imports only files that exist. A typo in an import path
// would otherwise show only as a blank panel in a browser.
func TestPanelServesIndexAndEveryModule(t *testing.T) {
	ts := newTestServer(t)

	rec := ts.do("GET", "/", "127.0.0.1", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `/assets/app.js`) {
		t.Fatalf("index = %d, without the app script", rec.Code)
	}

	var scripts []string
	err := fs.WalkDir(uiFiles, "ui/assets", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".js") {
			scripts = append(scripts, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(scripts) < 10 {
		t.Fatalf("found only %d scripts", len(scripts))
	}
	for _, p := range scripts {
		url := "/" + strings.TrimPrefix(p, "ui/")
		rec := ts.do("GET", url, "127.0.0.1", nil, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d", url, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
			t.Errorf("%s is served as %q; the browser refuses a module with another type", url, ct)
		}
		src := rec.Body.String()
		for _, m := range importRe.FindAllStringSubmatch(src, -1) {
			target := path.Join(path.Dir(p), m[1])
			if _, err := fs.Stat(uiFiles, target); err != nil {
				t.Errorf("%s imports %s, which does not exist", url, m[1])
			}
		}
		if !strings.Contains(src, "export") && !strings.Contains(src, "import") {
			t.Errorf("%s is not an ES module", url)
		}
	}
}
