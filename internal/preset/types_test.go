package preset

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSourceEquivalent(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		a, b Source
		want bool
	}{
		{name: "builtin same", a: Source{Kind: "builtin", Value: "default"}, b: Source{Kind: "builtin", Value: "default"}, want: true},
		{name: "builtin different", a: Source{Kind: "builtin", Value: "default"}, b: Source{Kind: "builtin", Value: "minimal"}, want: false},
		{name: "empty kind", a: Source{Value: "x"}, b: Source{Value: "x"}, want: false},
		{name: "kind mismatch", a: Source{Kind: "builtin", Value: "default"}, b: Source{Kind: "path", Value: realDir}, want: false},
		{name: "path canonical symlink", a: Source{Kind: "path", Value: realDir}, b: Source{Kind: "path", Value: linkDir}, want: true},
		{name: "path different", a: Source{Kind: "path", Value: realDir}, b: Source{Kind: "path", Value: base}, want: false},
		{name: "git same", a: Source{Kind: "git", Value: "https://example.com/p.git", Ref: "main", Commit: "abc"}, b: Source{Kind: "git", Value: "https://example.com/p.git", Ref: "main", Commit: "abc"}, want: true},
		{name: "git ref differs", a: Source{Kind: "git", Value: "https://example.com/p.git", Ref: "main", Commit: "abc"}, b: Source{Kind: "git", Value: "https://example.com/p.git", Ref: "dev", Commit: "abc"}, want: false},
		{name: "git commit differs", a: Source{Kind: "git", Value: "https://example.com/p.git", Ref: "main", Commit: "abc"}, b: Source{Kind: "git", Value: "https://example.com/p.git", Ref: "main", Commit: "def"}, want: false},
		{name: "git url differs", a: Source{Kind: "git", Value: "https://example.com/a.git"}, b: Source{Kind: "git", Value: "https://example.com/b.git"}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a.Equivalent(tc.b); got != tc.want {
				t.Errorf("Equivalent = %v, want %v", got, tc.want)
			}
			if got := tc.b.Equivalent(tc.a); got != tc.want {
				t.Errorf("symmetric Equivalent = %v, want %v", got, tc.want)
			}
		})
	}
}
