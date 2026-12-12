package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeInputsSPDXIsDeterministicAndNamesOnlyMappedDataRoots(t *testing.T) {
	dir := t.TempDir()
	packagesPath := filepath.Join(dir, "package-roots.txt")
	if err := os.WriteFile(packagesPath, []byte("ca-certificates=20250419+deb13u1\ntzdata=2026f-0+deb13u1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(dir, "first.spdx.json")
	second := filepath.Join(dir, "second.spdx.json")
	for _, output := range []string{first, second} {
		if err := write(packagesPath, "20261212T000000Z", "2026-12-12T00:00:00Z", output); err != nil {
			t.Fatal(err)
		}
	}
	firstBytes, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Fatal("SPDX output changed for identical inputs")
	}
	var got document
	if err := json.Unmarshal(firstBytes, &got); err != nil {
		t.Fatalf("generated SPDX JSON is invalid: %v", err)
	}
	if got.SPDXVersion != "SPDX-2.3" || len(got.Packages) != 2 || len(got.Relationships) != 2 {
		t.Fatalf("unexpected runtime SPDX document: %+v", got)
	}
	if got.Packages[0].Name != "ca-certificates" || got.Packages[1].Name != "tzdata" {
		t.Fatalf("unexpected package ordering: %+v", got.Packages)
	}
	if got.Packages[0].FilesAnalyzed || got.Packages[0].ExternalReferences[0].Locator != "pkg:deb/debian/ca-certificates@20250419%2Bdeb13u1?arch=all" {
		t.Fatalf("unexpected source package metadata: %+v", got.Packages[0])
	}
	if got.Packages[0].DownloadLocation != "https://snapshot.debian.org/archive/debian/20261212T000000Z/pool/main/c/ca-certificates/ca-certificates_20250419+deb13u1_all.deb" {
		t.Fatalf("unexpected pinned package URL: %q", got.Packages[0].DownloadLocation)
	}
}

func TestParsePackageRootsRejectsUnknownMissingAndDuplicateRoots(t *testing.T) {
	for _, contents := range []string{
		"ca-certificates=1\nunknown=2",
		"ca-certificates=1",
		"ca-certificates=1\nca-certificates=2\ntzdata=3",
		"ca-certificates=",
	} {
		if _, err := parsePackageRoots(contents); err == nil {
			t.Errorf("parsePackageRoots(%q) unexpectedly succeeded", contents)
		}
	}
}
