package greet

import "github.com/example/layout/pkg/hello"

// Message returns a greeting from the hello package.
func Message() string {
	return hello.Greeting()
}
