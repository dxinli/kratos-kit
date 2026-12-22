package skill

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"strings"
)

// Manifest records the kit-owned files under one agent root. Keys are
// install-relative slash paths; values are "sha256:<hex>" content hashes.
type Manifest struct {
	Schema int               `json:"schema"`
	Files  map[string]string `json:"files"`
}

// loadManifest reads and validates a manifest. The bool reports whether the
// file existed; missing manifests are empty and not an error.
func loadManifest(file string) (Manifest, bool, []byte, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Manifest{Schema: ManifestSchema, Files: map[string]string{}}, false, nil, nil
		}
		return Manifest{}, false, nil, Fail("manifest_invalid", "read skill manifest %s: %v", file, err)
	}
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, false, data, Fail("manifest_invalid", "parse skill manifest %s: %v", file, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Manifest{}, false, data, Fail("manifest_invalid", "parse skill manifest %s: trailing content after JSON object", file)
	}
	if m.Schema != ManifestSchema {
		return Manifest{}, false, data, Fail("manifest_invalid", "skill manifest %s has unsupported schema %d (want %d)", file, m.Schema, ManifestSchema)
	}
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	for rel, hash := range m.Files {
		if !validOwnedPath(rel) {
			return Manifest{}, false, data, Fail("manifest_invalid", "skill manifest %s contains unsafe or unowned path %q", file, rel)
		}
		if !validHash(hash) {
			return Manifest{}, false, data, Fail("manifest_invalid", "skill manifest %s contains invalid hash for %q", file, rel)
		}
	}
	return m, true, data, nil
}

func encodeManifest(m Manifest) ([]byte, error) {
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func hashContent(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func validHash(value string) bool {
	const prefix = "sha256:"
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	hexPart := strings.TrimPrefix(value, prefix)
	if len(hexPart) != sha256.Size*2 {
		return false
	}
	decoded, err := hex.DecodeString(hexPart)
	return err == nil && len(decoded) == sha256.Size && strings.ToLower(hexPart) == hexPart
}

// validOwnedPath accepts only clean, relative, slash-separated paths under the
// kit-owned skills/ or commands/ trees, so a tampered manifest cannot cause
// install to remove or overwrite arbitrary files.
func validOwnedPath(rel string) bool {
	if rel == "" || rel != path.Clean(rel) || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") {
		return false
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || rel == ManifestName {
		return false
	}
	return strings.HasPrefix(rel, "skills/") || strings.HasPrefix(rel, "commands/")
}
