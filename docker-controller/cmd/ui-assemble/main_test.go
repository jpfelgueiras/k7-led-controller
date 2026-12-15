package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAssembleIsDeterministicAndRequiresHooks(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "shared")
	extension := filepath.Join(root, "extension")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(extension, 0o755); err != nil {
		t.Fatal(err)
	}
	page := `<!doctype html><script src="/static/ui-extensions.js"></script><!-- K7-UI-EXTENSION-SLOT --><div data-k7-ui-slot="header"></div><div data-k7-ui-slot="controller-settings"></div><div data-k7-ui-slot="preview-controls"></div>`
	for _, name := range []string{"index.html", "mobile.html"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "ui-extensions.js"), []byte("/* registry apiVersion: 1 */"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extension, "docker-ui.js"), []byte("// K7 UI extension API: 1\nregister apiVersion:1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extension, "docker-ui.css"), []byte("/* css */"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, second := filepath.Join(root, "out-a"), filepath.Join(root, "out-b")
	if err := assemble(source, extension, first); err != nil {
		t.Fatal(err)
	}
	if err := assemble(source, extension, second); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "mobile.html", "ui-extensions.js", "docker-ui.js", "docker-ui.css"} {
		a, err := os.ReadFile(filepath.Join(first, name))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(second, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(a) != string(b) {
			t.Fatalf("%s differs between identical builds", name)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "mobile.html"), []byte("missing hooks"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := assemble(source, extension, filepath.Join(root, "bad")); err == nil {
		t.Fatal("expected missing-hook failure")
	}
}
