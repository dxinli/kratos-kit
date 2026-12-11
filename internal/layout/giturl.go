package layout

import (
	"path/filepath"
	"strings"
)

// looksLikeGitURL reports whether a --layout value denotes a remote repository
// rather than a local path. It recognises URL schemes, the conventional git@
// scp form, and scp-style [user@]host:path references.
func looksLikeGitURL(layout string) bool {
	if strings.Contains(layout, "://") || strings.HasPrefix(layout, "git@") {
		return true
	}
	return looksLikeSCPLayout(layout)
}

// looksLikeSCPLayout recognises scp-style git references such as
// user@host:org/repo or host:org/repo. Absolute and ./-relative paths are
// rejected outright, Windows drive paths are rejected as single-letter hosts,
// and a bare colon-containing path is only treated as remote when it is
// unambiguous: a dotted or localhost host, an explicit user, or a path with a
// separator.
func looksLikeSCPLayout(layout string) bool {
	if filepath.IsAbs(layout) || strings.HasPrefix(layout, "./") || strings.HasPrefix(layout, "../") {
		return false
	}
	userHost := layout
	hasUser := false
	if user, host, ok := strings.CutLast(layout, "@"); ok {
		if user == "" || strings.ContainsAny(user, `/\`) {
			return false
		}
		userHost = host
		hasUser = true
	}
	colon := strings.Index(userHost, ":")
	if colon <= 0 || colon == len(userHost)-1 {
		return false
	}
	host, path := userHost[:colon], userHost[colon+1:]
	if !validSCPHost(host) || path == "" || strings.ContainsAny(host, `/\`) {
		return false
	}
	// A single-letter host is a Windows drive specifier, not a remote host.
	if len(host) == 1 && isASCIIAlpha(host[0]) {
		return false
	}
	return strings.Contains(host, ".") || host == "localhost" || hasUser || strings.Contains(path, "/")
}

func validSCPHost(host string) bool {
	if host == "" {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
