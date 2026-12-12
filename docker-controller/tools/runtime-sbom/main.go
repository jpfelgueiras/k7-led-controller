// Command runtime-sbom writes a reproducible SPDX inventory for Debian data
// packages used to assemble the controller's data-only runtime payload.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
)

type document struct {
	SPDXVersion       string         `json:"spdxVersion"`
	DataLicense       string         `json:"dataLicense"`
	SPDXID            string         `json:"SPDXID"`
	Name              string         `json:"name"`
	DocumentNamespace string         `json:"documentNamespace"`
	CreationInfo      creationInfo   `json:"creationInfo"`
	Packages          []packageEntry `json:"packages"`
	Relationships     []relationship `json:"relationships"`
}

type creationInfo struct {
	Creators           []string `json:"creators"`
	Created            string   `json:"created"`
	LicenseListVersion string   `json:"licenseListVersion"`
}

type packageEntry struct {
	Name               string        `json:"name"`
	SPDXID             string        `json:"SPDXID"`
	VersionInfo        string        `json:"versionInfo"`
	DownloadLocation   string        `json:"downloadLocation"`
	FilesAnalyzed      bool          `json:"filesAnalyzed"`
	LicenseConcluded   string        `json:"licenseConcluded"`
	LicenseDeclared    string        `json:"licenseDeclared"`
	LicenseComments    string        `json:"licenseComments"`
	CopyrightText      string        `json:"copyrightText"`
	SourceInfo         string        `json:"sourceInfo"`
	Comment            string        `json:"comment"`
	ExternalReferences []externalRef `json:"externalRefs"`
}

type externalRef struct {
	Category string `json:"referenceCategory"`
	Type     string `json:"referenceType"`
	Locator  string `json:"referenceLocator"`
}

type relationship struct {
	SPDXElementID        string `json:"spdxElementId"`
	Relationship         string `json:"relationshipType"`
	RelatedSPDXElementID string `json:"relatedSpdxElement"`
}

var runtimeData = map[string][]string{
	"ca-certificates": {
		"/etc/ssl/certs/ca-certificates.crt",
		"/etc/ssl/cert.pem",
		"/usr/share/doc/ca-certificates/copyright",
	},
	"dpkg": {
		"/usr/bin/dpkg",
		"/usr/bin/dpkg-query",
		"/var/lib/dpkg/status",
	},
	"tzdata": {
		"/etc/localtime",
		"/usr/share/zoneinfo/**",
		"/usr/share/doc/tzdata/copyright",
	},
}

func main() {
	packagesPath := flag.String("packages", "", "file with pinned package=name=version inputs")
	snapshot := flag.String("snapshot", "", "Debian snapshot timestamp")
	architecture := flag.String("architecture", "", "target architecture (amd64 or arm64)")
	created := flag.String("created", "", "reproducible SPDX creation time")
	output := flag.String("output", "", "output SPDX JSON path")
	flag.Parse()
	if err := write(*packagesPath, *snapshot, *architecture, *created, *output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func write(packagesPath, snapshot, architecture, created, output string) error {
	if packagesPath == "" || snapshot == "" || architecture == "" || created == "" || output == "" {
		return errors.New("packages, snapshot, architecture, created and output are required")
	}
	if architecture != "amd64" && architecture != "arm64" {
		return fmt.Errorf("unsupported target architecture %q", architecture)
	}
	content, err := os.ReadFile(packagesPath)
	if err != nil {
		return fmt.Errorf("read runtime package roots: %w", err)
	}
	versions, err := parsePackageRoots(string(content))
	if err != nil {
		return err
	}
	packages := make([]packageEntry, 0, len(versions))
	relationships := make([]relationship, 0, len(versions))
	ids := make([]string, 0, len(versions))
	for name := range versions {
		ids = append(ids, name)
	}
	sort.Strings(ids)
	for _, name := range ids {
		version := versions[name]
		spdxID := "SPDXRef-Package-" + strings.ReplaceAll(name, "-", "")
		packages = append(packages, packageEntry{
			Name:             name,
			SPDXID:           spdxID,
			VersionInfo:      version,
			DownloadLocation: packageURL(snapshot, name, version, architecture),
			FilesAnalyzed:    false,
			LicenseConcluded: "NOASSERTION",
			LicenseDeclared:  "NOASSERTION",
			LicenseComments:  "See the included Debian copyright notice; the package's multiple license expressions are not normalized here.",
			CopyrightText:    "NOASSERTION",
			SourceInfo:       "Direct Debian package root. The complete dependency closure, package payloads and dpkg status database are included in the runtime image.",
			Comment:          "Runtime data files: " + strings.Join(runtimeData[name], ", "),
			ExternalReferences: []externalRef{{
				Category: "PACKAGE-MANAGER",
				Type:     "purl",
				Locator:  packagePURL(name, version, architecture),
			}},
		})
		relationships = append(relationships, relationship{
			SPDXElementID:        "SPDXRef-DOCUMENT",
			Relationship:         "DESCRIBES",
			RelatedSPDXElementID: spdxID,
		})
	}
	namespaceSeed := strings.Join([]string{snapshot, created, string(content)}, "\n")
	sum := sha256.Sum256([]byte(namespaceSeed))
	doc := document{
		SPDXVersion:       "SPDX-2.3",
		DataLicense:       "CC0-1.0",
		SPDXID:            "SPDXRef-DOCUMENT",
		Name:              "k7-controller-debian-runtime-data-inputs",
		DocumentNamespace: "https://spdx.org/spdxdocs/k7-controller-debian-runtime-data-inputs-" + hex.EncodeToString(sum[:]),
		CreationInfo: creationInfo{
			Creators:           []string{"Tool: k7-controller-runtime-sbom/1.0"},
			Created:            created,
			LicenseListVersion: "3.25",
		},
		Packages:      packages,
		Relationships: relationships,
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode SPDX document: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(output, encoded, 0o644); err != nil {
		return fmt.Errorf("write SPDX document: %w", err)
	}
	return nil
}

func parsePackageRoots(contents string) (map[string]string, error) {
	versions := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(contents), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("invalid pinned package root %q", line)
		}
		if _, ok := runtimeData[parts[0]]; !ok {
			return nil, fmt.Errorf("package root %q has no runtime data mapping", parts[0])
		}
		if _, exists := versions[parts[0]]; exists {
			return nil, fmt.Errorf("duplicate package root %q", parts[0])
		}
		versions[parts[0]] = parts[1]
	}
	if len(versions) != len(runtimeData) {
		return nil, fmt.Errorf("expected exactly %d runtime package roots, found %d", len(runtimeData), len(versions))
	}
	return versions, nil
}

func packageURL(snapshot, name, version, architecture string) string {
	section := "main/" + name[:1] + "/" + name
	packageArchitecture := architecture
	if name == "ca-certificates" || name == "tzdata" {
		packageArchitecture = "all"
	}
	return "https://snapshot.debian.org/archive/debian/" + snapshot + "/pool/" + section + "/" + name + "_" + version + "_" + packageArchitecture + ".deb"
}

func packagePURL(name, version, architecture string) string {
	packageArchitecture := architecture
	if name == "ca-certificates" || name == "tzdata" {
		packageArchitecture = "all"
	}
	return "pkg:deb/debian/" + path.Clean(name) + "@" + strings.ReplaceAll(version, "+", "%2B") + "?arch=" + packageArchitecture
}
