package cmd

import (
	"io/fs"
	"regexp"
	"testing"
)

// The embedded UI is the committed output of `make web`. This guards against
// committing an index.html whose hashed assets were not committed with it.
func TestEmbeddedWebBuildIsComplete(t *testing.T) {
	index, err := fs.ReadFile(webFS, "web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	refs := regexp.MustCompile(`(?:src|href)="/(assets/[^"]+)"`).FindAllSubmatch(index, -1)
	if len(refs) == 0 {
		t.Fatal("embedded index.html references no /assets/ files; run `make web`")
	}
	for _, ref := range refs {
		if _, err := fs.Stat(webFS, "web/"+string(ref[1])); err != nil {
			t.Errorf("index.html references %s, which is not embedded: %v", ref[1], err)
		}
	}
}
