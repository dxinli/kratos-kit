// Package apppath owns the generated project's application paths: the
// application output roots, the global name-uniqueness check and the
// per-application path and transport facts. Keeping them here lets one app
// path change touch one file instead of every caller.
package apppath

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
)

// Layer identifies an application layer.
type Layer string

// Application layer values. They are untyped strings so flags, paths and
// tests can use them without conversion.
const (
	// Service is the gRPC service application layer.
	Service = "service"
	// Admin is the gRPC admin application layer. It shares the service
	// template and behaviour, differing only in its output directory and
	// metadata layer.
	Admin = "admin"
	// Interface is the HTTP interface application layer.
	Interface = "interface"
)

// layers is the fixed display order of application layers.
var layers = [...]string{Service, Admin, Interface}

// Layers lists the application layers kit manages in display order.
func Layers() []string { return layers[:] }

// AppPaths derives an application's output paths and transport facts from its
// layer and name.
type AppPaths struct {
	Layer Layer
	Name  string
}

// NewAppPaths returns the path set for one application.
func NewAppPaths(l Layer, name string) AppPaths {
	return AppPaths{Layer: l, Name: name}
}

// AppDir is the application root: app/<layer>/<name>.
func (p AppPaths) AppDir() string { return path.Join("app", string(p.Layer), p.Name) }

// APIDir is the application's API root: api/<name>.
func (p AppPaths) APIDir() string { return path.Join("api", p.Name) }

// APIPath is the application's v1 proto directory: api/<name>/v1.
func (p AppPaths) APIPath() string { return path.Join(p.APIDir(), "v1") }

// ConfPath is the application's conf proto directory.
func (p AppPaths) ConfPath() string { return path.Join(p.AppDir(), "internal", "conf") }

// ComposeFile is the application's Compose fragment.
func (p AppPaths) ComposeFile() string {
	return path.Join("deploy", "compose", "services", p.Name+".yml")
}

// TemplateLayer is the template tree a layer renders from. Admin reuses the
// service tree; only the output directory and rendered Layer value differ.
func (p AppPaths) TemplateLayer() string {
	if p.Layer == Admin {
		return Service
	}
	return string(p.Layer)
}

// ComposeTemplate is the embedded app template path for the layer's Compose fragment.
func (p AppPaths) ComposeTemplate() string {
	return path.Join("compose", p.TemplateLayer()+".yml.tmpl")
}

// DockerFile is the application's Dockerfile.
func (p AppPaths) DockerFile() string { return path.Join("deploy", "docker", p.Name+".Dockerfile") }

// DockerTemplate is the embedded app template path for the layer's Dockerfile.
func (p AppPaths) DockerTemplate() string {
	return path.Join("docker", p.TemplateLayer()+".Dockerfile.tmpl")
}

// IsService reports whether the application is a service layer app.
func (p AppPaths) IsService() bool { return p.Layer == Service }

// IsAdmin reports whether the application is an admin layer app.
func (p AppPaths) IsAdmin() bool { return p.Layer == Admin }

// IsInterface reports whether the application is an interface layer app.
func (p AppPaths) IsInterface() bool { return p.Layer == Interface }

// IsDomain reports whether the application is a gRPC domain service layer
// (service or admin).
func (p AppPaths) IsDomain() bool { return p.IsService() || p.IsAdmin() }

// Port returns the layer's listening port: gRPC for service and admin apps,
// HTTP for interface applications.
func (p AppPaths) Port(grpcPort, httpPort int) int {
	if p.IsDomain() {
		return grpcPort
	}
	return httpPort
}

// CheckAvailable fails when any output root for the application already
// exists. Application names are globally unique: app/<layer>/<name>,
// api/<name>, the Compose fragment and the Dockerfile must all be free,
// regardless of layer.
func CheckAvailable(root, name string) error {
	for _, rel := range OutputRoots(name) {
		target := filepath.Join(root, filepath.FromSlash(rel))
		_, err := os.Lstat(target)
		switch {
		case err == nil:
			return fmt.Errorf("app %q already exists: %s exists; application names must be globally unique", name, rel)
		case !os.IsNotExist(err):
			return fmt.Errorf("check %s: %v", rel, err)
		}
	}
	return nil
}

// OutputRoots lists every path that must be absent before generating name.
func OutputRoots(name string) []string {
	roots := make([]string, 0, len(layers)+3)
	for _, layer := range layers {
		roots = append(roots, NewAppPaths(Layer(layer), name).AppDir())
	}
	base := NewAppPaths(Service, name)
	return append(roots, base.APIDir(), base.ComposeFile(), base.DockerFile())
}
