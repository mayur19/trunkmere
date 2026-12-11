// Package taskids checks that every task ID mentioned anywhere in the
// repository is defined in docs/TASKS.md.
package taskids

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var idRE = regexp.MustCompile(`\bTM-\d{3,4}\b`)

func TestEveryReferencedTaskExists(t *testing.T) {
	root := filepath.Join("..", "..")
	tasks, err := os.ReadFile(filepath.Join(root, "docs", "TASKS.md"))
	if err != nil {
		t.Fatal(err)
	}
	defined := map[string]bool{}
	for _, line := range strings.Split(string(tasks), "\n") {
		if strings.HasPrefix(line, "| TM-") {
			defined[strings.TrimSpace(strings.Split(line, "|")[1])] = true
		}
	}
	if len(defined) < 150 {
		t.Fatalf("only %d tasks defined", len(defined))
	}
	skip := map[string]bool{".git": true, "data": true, "out": true, "bin": true, "node_modules": true, "dist": true}
	refs := 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(p) {
		case ".go", ".md", ".ts", ".json", ".html", ".css":
		default:
			if filepath.Base(p) != "Makefile" {
				return nil
			}
		}
		if strings.HasSuffix(p, filepath.Join("docs", "TASKS.md")) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, id := range idRE.FindAllString(string(b), -1) {
			refs++
			if !defined[id] {
				t.Errorf("%s mentions %s, which is not in docs/TASKS.md", p, id)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if refs == 0 {
		t.Fatal("no task references found; is the walk broken?")
	}
}
