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
    - `gpg` for signature verification
    - Other system utilities: `uname`, `mkdir`, `mktemp`, `touch`, `mv`, and `rm`
- For Windows, Linux, and macOS: a PowerShell script. Dependencies:
    - Windows: Windows PowerShell or PowerShell 7; no external archive tool is required.
    - Linux and macOS: PowerShell 7 and `tar` with gzip support.

We recommend using `go mod vendor` to acquire the scripts and keep them up to date in your repository.
Select either script package or both.
For example, to get both `sh` (shell) and `ps1` (PowerShell) scripts for `msgo`:

```console
go get -tool github.com/microsoft/go-dl/latest/msgo/sh@latest
go get -tool github.com/microsoft/go-dl/latest/msgo/ps1@latest
go mod vendor
```

Then, use the scripts as you would use a wrapper.
The `download` command verifies and installs the pinned toolset, then prints the absolute path to the `go` binary.

```sh
sh vendor/github.com/microsoft/go-dl/latest/msgo/sh/msgo.sh download
sh vendor/github.com/microsoft/go-dl/latest/msgo/sh/msgo.sh version
```

From a Windows PowerShell or PowerShell 7 session:

```powershell
./vendor/github.com/microsoft/go-dl/latest/msgo/ps1/msgo.ps1 download
./vendor/github.com/microsoft/go-dl/latest/msgo/ps1/msgo.ps1 version
```

Commit the vendor directory.
This allows you to use the scripts on machines without Go, such as CI/CD runners.

> [!TIP]
> If you run these commands by hand often, copy the [example launchers](./doc/script-launchers) next to your `vendor` directory so you don't have to type the full path each time.
>
> If you only call the scripts from CI/CD, you can put the full path in the workflow and skip the launchers.

> [!NOTE]
> When Dependabot is configured for Go modules, its update pull requests for `github.com/microsoft/go-dl` include regenerated copies of the scripts you've vendored.
> All you have to do is merge the pull request to adopt the new pinned Microsoft build of Go version.

> [!TIP]
> If you don't vendor your main Go module, you can keep the bootstrap scripts in a separate module, such as `eng/bootstrap`.
> Run `go mod vendor` there to vendor the scripts without vendoring your application's dependencies.

After bootstrapping Go with a script, you can use the installed `go` binary to [install Go wrappers](#install-using-go) for other versions.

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
