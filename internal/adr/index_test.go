package adr

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMatchReferenceForms(t *testing.T) {
	cases := []struct {
		ref  string
		name string
		want bool
	}{
		{"0001", "0001-arch.md", true},
		{"0001", "0001_arch.md", true},
		{"0001", "0001.md", true},
		{"0001", "00010-arch.md", false},
		{"0001", "0001arch.md", false},
		{"0001-arch", "0001-arch.md", true},
		{"0001-arch", "0001-arch-extra.md", false},
		{"0001-arch", "0001-arch_v2.md", false},
		{"0001-arch", "0001-other.md", false},
		{"", "0001-arch.md", false},
		{"0001", "0002-arch.md", false},
	}
	for _, tc := range cases {
		if got := MatchReference(tc.name, tc.ref); got != tc.want {
			t.Errorf("MatchReference(%q, %q) = %v, want %v", tc.name, tc.ref, got, tc.want)
		}
	}
}

func TestIndexContainsAndResolveAgree(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"0001-arch.md": "---\nid: \"0001\"\ntitle: \"架构\"\nstatus: accepted\nscope: [\"arch\"]\n---\n",
		"0002-free.md": "# free-form\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	idx := LoadIndex(dir)
	if !idx.Available() {
		t.Fatal("index unavailable")
	}
	for _, ref := range []string{"0001", "0001-arch", "0001-arch-extra", "0002", "0002-free", "0002-free-extra", "0003"} {
		foundName, ok := idx.Find(ref)
		entry, resolveOK := idx.Resolve(ref)
		if ok != resolveOK || ok != idx.Contains(ref) {
			t.Errorf("ref %q: Find=%v Resolve=%v Contains=%v disagree", ref, ok, resolveOK, idx.Contains(ref))
		}
		if ok && entry.File != foundName {
			t.Errorf("ref %q: Resolve file = %q, Find file = %q", ref, entry.File, foundName)
		}
	}
	entry, ok := idx.Resolve("0001")
	if !ok || entry.File != "0001-arch.md" || entry.ID != "0001" || entry.Title != "架构" || entry.Status != "accepted" {
		t.Errorf("Resolve(0001) = %+v, %v", entry, ok)
	}
	free, ok := idx.Resolve("0002")
	if !ok || free.File != "0002-free.md" || free.ID != "" {
		t.Errorf("Resolve(0002) = %+v, %v", free, ok)
	}
	missing := LoadIndex(filepath.Join(dir, "missing"))
	if missing.Available() || missing.Contains("0001") {
		t.Errorf("missing index available=%v contains=%v", missing.Available(), missing.Contains("0001"))
	}
}
