# github.com/microsoft/go-dl

[![Go Reference](https://pkg.go.dev/badge/github.com/microsoft/go-dl.svg)](https://pkg.go.dev/github.com/microsoft/go-dl)

Use this project to install and run a specific version of the [Microsoft build of Go](https://github.com/microsoft/go).

- [Install using Go](#install-using-go) to use a Go wrapper.
- [Install using bootstrap scripts](#install-using-bootstrap-scripts) for CI runners and other machines without Go.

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

### Update a Go wrapper

A wrapper installed with `go install` does not update itself when its package points to a newer Microsoft build of Go.
Run the same `go install ...@latest` command again to replace the installed wrapper.

## Install using bootstrap scripts

This module also provides shell and PowerShell scripts that work like the Go wrapper but don't require an existing Go installation.
For a one-off install, download [msgo.sh](./latest/msgo/sh/msgo.sh) or [msgo.ps1](./latest/msgo/ps1/msgo.ps1) and run it from the directory where you saved it:

```sh
sh msgo.sh download
sh msgo.sh version
```

From a Windows PowerShell or PowerShell 7 session:

```powershell
./msgo.ps1 download
./msgo.ps1 version
```

The `download` command verifies and installs the pinned toolset, then prints the absolute path to the `go` binary.
The `version` command passes through to the installed `go` binary.

The shell script is for Linux and macOS.
It's a POSIX-compliant shell script, compatible with `sh`, `bash`, and similar shells.
It depends on these utilities being present:

- `curl`
- `tar` with gzip support
- Either `sha256sum` or `shasum`
- Other system utilities: `uname`, `mkdir`, `mktemp`, `touch`, `mv`, and `rm`

The PowerShell script is for Windows, Linux, and macOS.
It depends on these utilities being present:

- PowerShell 7 or Windows PowerShell
- Linux and macOS only: `tar` with gzip support

After bootstrapping Go with a script, you can use the installed `go` binary to [install Go wrappers](#install-using-go) for other versions.

### Committing to a repository for CI

For CI runners, we recommend checking the scripts into your repository and keeping them up to date with a dependency updater.
Use a separate Go module so you don't have to vendor your application's dependencies.

You need Go to prepare or update the scripts, but not to run them.

From your repository root, run the following command to vendor both `msgo` script packages in `internal/go-bootstrap`.
Include as many `-p` flags as needed for the scripts you want to vendor.

```console
go run github.com/microsoft/go-dl/cmd/ms-go-dl-setup-scripts@latest -p latest/msgo/sh -p latest/msgo/ps1 internal/go-bootstrap
```

Review and commit all files under `internal/go-bootstrap`, including `vendor`.

Use the generated launchers in your CI workflow:

```sh
./internal/go-bootstrap/msgo.sh download
./internal/go-bootstrap/msgo.sh version
```

From a Windows PowerShell or PowerShell 7 session:

```powershell
./internal/go-bootstrap/msgo.ps1 download
./internal/go-bootstrap/msgo.ps1 version
```

> [!NOTE]
> The `ms-go-dl-setup-scripts` utility generates launcher scripts like `msgo.sh` in the root of the module.
> You can also call the vendored scripts directly, for example with `sh internal/go-bootstrap/vendor/github.com/microsoft/go-dl/latest/msgo/sh/msgo.sh download`.
>
> To change which scripts you vendor and regenerate the launchers, delete the existing launchers then rerun the setup command with `-f` and the new `-p` flags.

To configure Dependabot, add a `gomod` entry for the bootstrap module in `.github/dependabot.yml`:

```yaml
version: 2
updates:
  - package-ecosystem: gomod
    directory: /internal/go-bootstrap
    schedule:
      interval: weekly
```

To update manually, run these commands from `internal/go-bootstrap`:

```console
go get github.com/microsoft/go-dl@latest
go mod vendor
```

## What version should I use?

Most people should use `msgo`, which installs the latest version of the latest major version of the Microsoft build of Go.

You may want to use an alternative package path depending on your scenario.
See [What version should I use?](https://github.com/microsoft/go/blob/microsoft/main/eng/doc/MigrationGuide.md#what-version-should-i-use) for help choosing.
Also see [Wrapper versions](./VERSIONS.md) for other release channels and exact-version wrappers.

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
