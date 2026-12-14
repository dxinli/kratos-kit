package proto

import (
	"fmt"
	"os"
	"strings"
)

// ServiceNames returns the service names declared across dir's *.proto
// files. A missing directory yields an empty set: an app may have no API
// contract yet. Commented declarations are ignored.
func ServiceNames(dir string) (map[string]bool, error) {
	files, err := ProtoFiles(dir)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		for _, raw := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(raw)
			if !strings.HasPrefix(line, "service ") {
				continue
			}
			name := strings.TrimSuffix(strings.TrimPrefix(line, "service "), "{")
			names[strings.TrimSpace(name)] = true
		}
	}
	return names, nil
}
