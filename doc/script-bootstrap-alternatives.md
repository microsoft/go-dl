# Script bootstrap alternatives

The [bootstrap instructions](../README.md#install-without-go) use a separate Go module to vendor the bootstrap scripts.
This document has information about some alternatives you might consider for parts of this recommendation.

## Vendor in an existing module

If you already vendor your application's dependencies, you can run the same `go get -tool` and `go mod vendor` commands from your existing module instead of creating a new one.

If you configure a Dependabot `allow` list, make sure to include `dependency-type: direct` or an equivalent to continue receiving updates for your direct dependencies:

```yaml
allow:
  - dependency-type: direct
  - dependency-name: github.com/microsoft/go-dl
    dependency-type: indirect
```

## Use a direct dependency

Use blank imports if you want Dependabot to pick up `go-dl` without an `allow` rule, or if your dependency updater doesn't recognize `tool` directives.

Create `tools/tools.go` in your Go module and import the scripts you want:

```go
//go:build tools

package tools

import (
	_ "github.com/microsoft/go-dl/latest/msgo/ps1"
	_ "github.com/microsoft/go-dl/latest/msgo/sh"
)
```

Run `go mod tidy` and `go mod vendor` from the module root and commit `tools/tools.go`, the updated module files, and the `vendor` directory.
The `go.mod` file should contain a direct dependency on `github.com/microsoft/go-dl` rather than an indirect one.

> [!NOTE]
> The `tools` build tag keeps the file out of normal builds, but `go mod tidy` and `go mod vendor` still see the imports.
> The Go Wiki describes the `tools.go` pattern in [How can I track tool dependencies for a module?](https://go.dev/wiki/Modules#how-can-i-track-tool-dependencies-for-a-module)

The imports make `go-dl` a direct dependency, so no `allow` rule is needed with Dependabot's default settings.
