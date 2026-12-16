// Package pkg pins the project baseline dependencies that app new
// templates and generated code import. The blank imports keep those modules in
// layout/go.mod, the single source of baseline versions.
package pkg

import (
	_ "buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	_ "buf.build/go/protovalidate"
	_ "github.com/go-kratos/kratos/v3"
	_ "github.com/google/wire"
	_ "google.golang.org/genproto/googleapis/api/annotations"
	_ "google.golang.org/grpc"
	_ "google.golang.org/protobuf/proto"
)
