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
	// Interface is the HTTP interface application layer.
	Interface = "interface"
)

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

// ComposeTemplate is the embedded app template path for the layer's Compose fragment.
func (p AppPaths) ComposeTemplate() string {
	return path.Join("compose", string(p.Layer)+".yml.tmpl")
}

// DockerFile is the application's Dockerfile.
func (p AppPaths) DockerFile() string { return path.Join("deploy", "docker", p.Name+".Dockerfile") }

// DockerTemplate is the embedded app template path for the layer's Dockerfile.
func (p AppPaths) DockerTemplate() string {
	return path.Join("docker", string(p.Layer)+".Dockerfile.tmpl")
}

// IsService reports whether the application is a service layer app.
func (p AppPaths) IsService() bool { return p.Layer == Service }

// IsInterface reports whether the application is an interface layer app.
func (p AppPaths) IsInterface() bool { return p.Layer == Interface }

// Port returns the layer's listening port: gRPC for services, HTTP for
// interface applications.
func (p AppPaths) Port(grpcPort, httpPort int) int {
	if p.IsService() {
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
	service := NewAppPaths(Service, name)
	interfaceApp := NewAppPaths(Interface, name)
	return []string{
		service.AppDir(),
		interfaceApp.AppDir(),
		service.APIDir(),
		service.ComposeFile(),
		service.DockerFile(),
	}
}
