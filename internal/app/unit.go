package app

import "path"

// layer identifies an application layer. The constants stay untyped strings so
// flags, paths, and tests can use them without conversion.
type layer string

const (
	layerService   = "service"
	layerInterface = "interface"
)

// appPaths owns the output paths and transport facts derived from an
// application's layer and name, so a layout change touches one file instead of
// every caller.
type appPaths struct {
	layer layer
	name  string
}

func newAppPaths(l layer, name string) appPaths {
	return appPaths{layer: l, name: name}
}

func (p appPaths) appDir() string   { return path.Join("app", string(p.layer), p.name) }
func (p appPaths) apiDir() string   { return path.Join("api", p.name) }
func (p appPaths) apiPath() string  { return path.Join(p.apiDir(), "v1") }
func (p appPaths) confPath() string { return path.Join(p.appDir(), "internal", "conf") }
func (p appPaths) composeFile() string {
	return path.Join("deploy", "compose", "services", p.name+".yml")
}
func (p appPaths) composeTemplate() string { return path.Join("compose", string(p.layer)+".yml.tmpl") }
func (p appPaths) dockerFile() string      { return path.Join("deploy", "docker", p.name+".Dockerfile") }
func (p appPaths) dockerTemplate() string {
	return path.Join("docker", string(p.layer)+".Dockerfile.tmpl")
}
func (p appPaths) isService() bool   { return p.layer == layerService }
func (p appPaths) isInterface() bool { return p.layer == layerInterface }

func (p appPaths) port(grpcPort, httpPort int) int {
	if p.isService() {
		return grpcPort
	}
	return httpPort
}
