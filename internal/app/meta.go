package app

import (
	"github.com/dxinli/kratos-kit/internal/meta"
)

// registerApp appends app to the registry record, or updates the existing
// entry when the name is already registered. Kit stays the sole writer: the
// caller loads the record with meta.Load, mutates it through this helper and
// writes it back with meta.WriteFile, so metadata changes only land on the
// success path.
func registerApp(rec meta.Record, app meta.App) (meta.Record, error) {
	if rec.Schema == 0 {
		rec.Schema = meta.Schema
	}
	for i := range rec.Apps {
		if rec.Apps[i].Name == app.Name {
			rec.Apps[i] = app
			return rec, nil
		}
	}
	rec.Apps = append(rec.Apps, app)
	return rec, nil
}
