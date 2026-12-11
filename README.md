# github.com/microsoft/go-dl

[![Go Reference](https://pkg.go.dev/badge/github.com/microsoft/go-dl.svg)](https://pkg.go.dev/github.com/microsoft/go-dl)

Use this project to install and run a specific version of the [Microsoft build of Go](https://github.com/microsoft/go).

- [Install using Go](#install-using-go) to use a Go wrapper.
- [Install without Go](#install-without-go) to run a shell or PowerShell script on a machine without Go.

## Install using Go

The wrapper works best when you have an existing Go installation, and want a newer one or multiple versions.
A wrapper is a Go program that downloads and runs the selected Microsoft build of Go.
It follows the wrapper and installation model established by [golang.org/dl](https://pkg.go.dev/golang.org/dl), using release metadata and downloads for the Microsoft build of Go.

The directory where `go install` places executables must be on your `PATH`.
Check your Go environment's `GOBIN` and `GOPATH` settings if the wrapper command is not found.

Most users should install `msgo`, which follows the current Go release series:

```console
go install github.com/microsoft/go-dl/latest/msgo@latest
msgo download
```

Use the installed wrapper as you would use the regular `go` command:

```console
msgo version
msgo test ./...
```

## Install without Go

Each wrapper has two optional script packages: `/sh` for shell and `/ps1` for PowerShell.
You need Go to vendor or update the scripts, but not to run them once they're checked in.

- For Linux and macOS: a POSIX-compliant shell script, compatible with `sh`, `bash`, and similar shells. Dependencies:
    - `curl`
    - `tar` with gzip support
    - Either `sha256sum` or `shasum`
    - Other system utilities: `uname`, `mkdir`, `mktemp`, `touch`, `mv`, and `rm`
- For Windows, Linux, and macOS: a PowerShell script. Dependencies:
    - Windows: Windows PowerShell or PowerShell 7; no external archive tool is required.
    - Linux and macOS: PowerShell 7 and `tar` with gzip support.

We recommend keeping the bootstrap scripts in a separate Go module so you don't have to vendor your application's dependencies.
Create an `eng/bootstrap` directory and run these commands from it.
Use your own module path in `go mod init` and omit the `go get -tool` command for any script you don't need.

```console
go mod init example.com/myproject/eng/bootstrap
go get -tool github.com/microsoft/go-dl/latest/msgo/sh@latest
go get -tool github.com/microsoft/go-dl/latest/msgo/ps1@latest
go mod vendor
```

From `eng/bootstrap`, use the scripts as you would use a wrapper.
The `download` command verifies and installs the pinned toolset, then prints the absolute path to the `go` binary.
The `version` command passes through to the installed `go` binary.

```sh
sh vendor/github.com/microsoft/go-dl/latest/msgo/sh/msgo.sh download
sh vendor/github.com/microsoft/go-dl/latest/msgo/sh/msgo.sh version
```

From a Windows PowerShell or PowerShell 7 session:

```powershell
./vendor/github.com/microsoft/go-dl/latest/msgo/ps1/msgo.ps1 download
./vendor/github.com/microsoft/go-dl/latest/msgo/ps1/msgo.ps1 version
```

Commit `go.mod`, `go.sum`, and the `vendor` directory under `eng/bootstrap`.
This allows you to use the scripts on machines without Go, such as CI/CD runners.

> [!WARNING]
> A `.sh` script can't have CRLF line endings, so make sure Git checks it out with LF line endings.
> See [`.gitattributes`](./.gitattributes) for an example.

> [!TIP]
> If you run these commands by hand often, copy the [example launchers](./doc/script-launchers) next to your `vendor` directory so you don't have to type the full path each time.
>
> If you only call the scripts from CI/CD, you can put the full path in the workflow and skip the launchers.

After bootstrapping Go with a script, you can use the installed `go` binary to [install Go wrappers](#install-using-go) for other versions.

### Update the bootstrap scripts

To update manually, rerun the `go get -tool` and `go mod vendor` commands from `eng/bootstrap`.

To configure Dependabot, add a `gomod` entry for the bootstrap module in `.github/dependabot.yml`:

```yaml
version: 2
updates:
  - package-ecosystem: gomod
    directory: /eng/bootstrap
    schedule:
      interval: weekly
    allow:
      - dependency-name: github.com/microsoft/go-dl
        dependency-type: indirect
```

> [!NOTE]
> Go records the tool-only requirement as `// indirect`, and Dependabot skips it by default.
> The `allow` rule opts in to update `go-dl` without opting in other indirect dependencies.
>
> See [dependabot/dependabot-core#12050](https://github.com/dependabot/dependabot-core/issues/12050), tracking default support for Go tool dependencies.

> [!NOTE]
> The above instructions are our recommendation for managing the scripts and keeping them up to date.
> If you already vendor your application module or prefer to use Dependabot without an `allow` rule, see [Script bootstrap alternatives](./doc/script-bootstrap-alternatives.md).

## What version should I use?

Most people should use `msgo`, which installs the latest version of the latest major version of the Microsoft build of Go.

You may want to use an alternative package path depending on your scenario.
See [What version should I use?](https://github.com/microsoft/go/blob/microsoft/main/eng/doc/MigrationGuide.md#what-version-should-i-use) for help choosing.
Also see [Wrapper versions](./VERSIONS.md) for other release channels and exact-version wrappers.

## Update a wrapper

A wrapper installed with `go install` does not update itself when its package points to a newer Microsoft build of Go.
Run the same `go install ...@latest` command again to replace the installed wrapper.

For a project-managed tool, you can record the wrapper package as a tool dependency in `go.mod` and run it without an `@version` suffix:

```console
go run github.com/microsoft/go-dl/latest/msgo download
```

Without an `@version` suffix, Go uses the go-dl module version selected by `go.mod`.
Dependency update tools such as Dependabot can then propose go-dl updates through the usual `go.mod` and `go.sum` changes.
If your project's CI uses the wrapper to build and test, the dependency-update pull request exercises the new Microsoft build of Go before merge.
This can catch toolset update breaks and prevent them from affecting the target branch.

## Support

See [SUPPORT.md](SUPPORT.md) for more information about reporting bugs, requesting features, and asking questions.

## Contributing

This project welcomes contributions and suggestions.  Most contributions require you to agree to a Contributor License Agreement (CLA) declaring that you have the right to, and actually do, grant us the rights to use your contribution.
For details, visit https://cla.opensource.microsoft.com.

When you submit a pull request, a CLA bot will automatically determine whether you need to provide a CLA and decorate the PR appropriately (e.g., status check, comment).
Simply follow the instructions provided by the bot.
You will only need to do this once across all repos using our CLA.

This project has adopted the [Microsoft Open Source Code of Conduct](https://opensource.microsoft.com/codeofconduct/).
For more information see the [Code of Conduct FAQ](https://opensource.microsoft.com/codeofconduct/faq/) or contact [opencode@microsoft.com](mailto:opencode@microsoft.com) with any additional questions or comments.

Please read the [internal generation module's README](./internal/gen/README.md) for more information about contributing to this project.

## Trademarks

This project may contain trademarks or logos for projects, products, or services. Authorized use of Microsoft 
trademarks or logos is subject to and must follow 
[Microsoft's Trademark & Brand Guidelines](https://www.microsoft.com/en-us/legal/intellectualproperty/trademarks/usage/general).
Use of Microsoft trademarks or logos in modified versions of this project must not cause confusion or imply Microsoft sponsorship.
Any use of third-party trademarks or logos are subject to those third-party's policies.
