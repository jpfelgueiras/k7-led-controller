// Command ui-assemble validates the shared UI extension points and emits the
// Docker runtime UI without maintaining generated HTML in the repository.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const extensionMarker = "<!-- K7-UI-EXTENSION-SLOT -->"

func main() {
	source := flag.String("source", "../../shared-ui", "canonical shared UI directory")
	extension := flag.String("extension", "../web", "Docker-owned UI assets directory")
	output := flag.String("output", "../build/ui", "assembled UI output directory")
	flag.Parse()
	if err := assemble(*source, *extension, *output); err != nil {
		fmt.Fprintln(os.Stderr, "ui-assemble:", err)
		os.Exit(1)
	}
}

func assemble(source, extension, output string) error {
	for _, name := range []string{"index.html", "mobile.html", "ui-extensions.js"} {
		if _, err := os.Stat(filepath.Join(source, name)); err != nil {
			return fmt.Errorf("canonical UI is missing %s: %w", name, err)
		}
	}
	for _, name := range []string{"docker-ui.js", "docker-ui.css"} {
		if _, err := os.Stat(filepath.Join(extension, name)); err != nil {
			return fmt.Errorf("Docker UI extension is missing %s: %w", name, err)
		}
	}
	js, err := os.ReadFile(filepath.Join(extension, "docker-ui.js"))
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(js), "// K7 UI extension API: 1\n") ||
		(!strings.Contains(string(js), "apiVersion:1") && !strings.Contains(string(js), "apiVersion: 1")) {
		return errors.New("Docker UI extension does not declare compatible K7 UI extension API version 1")
	}
	for _, page := range []string{"index.html", "mobile.html"} {
		data, err := os.ReadFile(filepath.Join(source, page))
		if err != nil {
			return err
		}
		if strings.Count(string(data), extensionMarker) != 1 {
			return fmt.Errorf("%s must contain exactly one %s integration point", page, extensionMarker)
		}
		for _, hook := range []string{`<script src="/static/ui-extensions.js"></script>`, `data-k7-ui-slot="header"`, `data-k7-ui-slot="controller-settings"`, `data-k7-ui-slot="preview-controls"`} {
			if !strings.Contains(string(data), hook) {
				return fmt.Errorf("%s is missing required shared UI hook %s", page, hook)
			}
		}
	}

	parent := filepath.Dir(output)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".ui-assemble-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := copyTree(source, tmp); err != nil {
		return err
	}
	for _, page := range []string{"index.html", "mobile.html"} {
		path := filepath.Join(tmp, page)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		replacement := `<link rel="stylesheet" href="/static/docker-ui.css">` +
			`<script src="/static/docker-ui.js"></script>`
		result := strings.Replace(string(data), extensionMarker, replacement, 1)
		if strings.Contains(result, extensionMarker) || !strings.Contains(result, `/static/docker-ui.js`) || !strings.Contains(result, `/static/docker-ui.css`) {
			return fmt.Errorf("%s contains an unprocessed integration point", page)
		}
		if err := os.WriteFile(path, []byte(result), 0o644); err != nil {
			return err
		}
	}
	for _, name := range []string{"docker-ui.js", "docker-ui.css"} {
		data, err := os.ReadFile(filepath.Join(extension, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o644); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(output); err != nil {
		return err
	}
	return os.Rename(tmp, output)
}

func copyTree(source, destination string) error {
	var files []string
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(source, rel))
		if err != nil {
			return err
		}
		target := filepath.Join(destination, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if rel == "index.html" || rel == "mobile.html" {
			// Validate markers before writing; assembly replaces these below.
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
