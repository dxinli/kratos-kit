// Package versions holds release pins that must move together across the
// kratos-kit module and the built-in layout.
package versions

const (
	// KratosVersion is the github.com/go-kratos/kratos/v3 module version that
	// app new writes into generated projects.
	KratosVersion = "v3.0.0"

	// ProtocGenGoHTTPPath is the Kratos v3 HTTP proto plugin module and tool
	// package path.
	ProtocGenGoHTTPPath = "github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3"

	// ProtocGenGoHTTPVersion must stay on the same upstream commit as
	// KratosVersion; upgrade both together.
	ProtocGenGoHTTPVersion = "v3.0.0-20260626125723-668db92c2c00"
)
