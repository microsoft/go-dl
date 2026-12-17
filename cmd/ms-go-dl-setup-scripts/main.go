// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"text/template"
)

const goDLModule = "github.com/microsoft/go-dl"
const minGoMinor = 24

var minGoVersion = fmt.Sprintf("1.%d.0", minGoMinor)
var errOldGo = fmt.Errorf("setup requires Go %s or later", minGoVersion)

//go:embed launcher.sh.tmpl launcher.ps1.tmpl
var launcherTemplatesFS embed.FS

var launcherTemplates = template.Must(template.ParseFS(launcherTemplatesFS, "launcher.*.tmpl"))

type options struct {
	dir      string
	packages []string
	force    bool
	stage    bool
}

func main() {
	opts, err := parseArgs(flag.CommandLine, os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		flag.CommandLine.Usage()
		os.Exit(2)
	}

	log.SetFlags(0)
	log.SetPrefix("ms-go-dl-setup-scripts: ")
	if err := setup(opts); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Vendored the selected packages in %s.\n", opts.dir)
	if opts.stage {
		fmt.Println("Staged the bootstrap files in Git.")
	}
}

func parseArgs(flags *flag.FlagSet, args []string) (options, error) {
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: ms-go-dl-setup-scripts [-f] [-stage] -p package [-p package]... <target>")
		flags.PrintDefaults()
	}

	var opts options
	flags.BoolVar(&opts.force, "f", false, "overwrite generated files in an existing target directory")
	flags.BoolVar(&opts.stage, "stage", false, "stage the bootstrap files in Git and mark shell launchers executable")
	flags.Func(
		"p",
		"script package to vendor, such as latest/msgo/sh or its full import path (required, repeatable)",
		func(pkg string) error {
			if strings.TrimSpace(pkg) == "" {
				return fmt.Errorf("package must not be empty")
			}
			if strings.HasPrefix(pkg, "latest/") || strings.HasPrefix(pkg, "static/") {
				pkg = goDLModule + "/" + pkg
			}
			if _, _, ok := scriptPackage(pkg); !ok {
				return fmt.Errorf("%q is not a script package from %s: "+
					"expected latest/<name>/sh, latest/<name>/ps1, or a static/ equivalent", pkg, goDLModule)
			}
			opts.packages = append(opts.packages, pkg)
			return nil
		},
	)

	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		return options{}, fmt.Errorf("expected exactly one target path")
	}
	if len(opts.packages) == 0 {
		return options{}, fmt.Errorf("specify at least one package with -p")
	}
	opts.dir = filepath.Clean(flags.Arg(0))
	return opts, nil
}

func setup(opts options) (err error) {
	dir := opts.dir
	generated := false
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if mkdirErr := os.Mkdir(dir, 0o755); mkdirErr != nil {
		if !errors.Is(mkdirErr, os.ErrExist) {
			return mkdirErr
		}
		if !opts.force {
			return fmt.Errorf("%w (use -f to overwrite generated files)", mkdirErr)
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", dir)
		}
	} else {
		defer func() {
			if err != nil && !generated {
				if cleanupErr := os.RemoveAll(dir); cleanupErr != nil {
					err = fmt.Errorf("%w; removing incomplete bootstrap module: %v", err, cleanupErr)
				}
			}
		}()
	}

	hasGoMod, err := regularFileExists(filepath.Join(dir, "go.mod"))
	if err != nil {
		return err
	}
	if _, err := regularFileExists(filepath.Join(dir, "go.sum")); err != nil {
		return err
	}
	if err := checkGoToolchain(dir); err != nil {
		return err
	}
	if !hasGoMod {
		modulePath, err := bootstrapModulePath(dir)
		if err != nil {
			return err
		}
		if err := runGo(dir, os.Stdout, "mod", "init", modulePath); err != nil {
			return err
		}
	}
	if err := replaceToolDirectives(dir, opts.packages); err != nil {
		return err
	}
	if err := runGo(dir, os.Stdout, "mod", "tidy"); err != nil {
		return err
	}
	if err := runGo(dir, os.Stdout, "mod", "vendor"); err != nil {
		return err
	}
	launchers, err := writeLaunchers(dir, opts.packages)
	if err != nil {
		return err
	}
	const gitAttributes = "# Keep shell scripts runnable even when core.autocrlf would use CRLF.\n*.sh text eol=lf\n"
	if err := writeGeneratedFile(filepath.Join(dir, ".gitattributes"), []byte(gitAttributes), 0o644); err != nil {
		return err
	}
	generated = true

	var shellLaunchers []string
	for _, launcher := range launchers {
		if filepath.Ext(launcher) == ".sh" {
			shellLaunchers = append(shellLaunchers, launcher)
		}
	}
	if opts.stage {
		return stageBootstrapFiles(dir, launchers, shellLaunchers)
	}
	if warning := shellLauncherWarning(runtime.GOOS, dir, shellLaunchers); warning != "" {
		fmt.Fprintln(os.Stderr, warning)
	}
	return nil
}

// replaceToolDirectives updates the bootstrap module to vendor the selected
// scripts while keeping unrelated tools and requiring a Go version that
// supports tool directives.
func replaceToolDirectives(dir string, packages []string) error {
	var mod struct {
		Go   string
		Tool []struct{ Path string }
	}
	if err := runGoDecodeJSON(dir, &mod, "mod", "edit", "-json"); err != nil {
		return err
	}

	supported := false
	if mod.Go != "" {
		var err error
		supported, err = meetsGoMinimum(mod.Go)
		if err != nil {
			return fmt.Errorf("go directive: %w", err)
		}
	}
	args := []string{"mod", "edit"}
	if !supported {
		args = append(args, "-go="+minGoVersion)
	}
	for _, tool := range mod.Tool {
		if _, _, ok := scriptPackage(tool.Path); ok {
			args = append(args, "-droptool="+tool.Path)
		}
	}
	for _, pkg := range packages {
		args = append(args, "-tool="+pkg)
	}
	return runGo(dir, os.Stdout, args...)
}

func checkGoToolchain(dir string) error {
	var out strings.Builder
	if err := runGo(dir, &out, "env", "GOVERSION"); err != nil {
		return err
	}
	v := strings.TrimSpace(out.String())
	release := strings.TrimPrefix(strings.TrimPrefix(v, "devel "), "go")
	supported, err := meetsGoMinimum(release)
	if err != nil {
		return fmt.Errorf("go env GOVERSION reported %q: %w", v, err)
	}
	if !supported {
		return fmt.Errorf("%w (found %s)", errOldGo, v)
	}
	return nil
}

// meetsGoMinimum reports whether v meets the minimum Go version for tool
// directives. It parses the version directly because the root module supports
// Go 1.18 and go/version was only added in Go 1.22.
func meetsGoMinimum(v string) (bool, error) {
	var major, minor, patch int
	n, err := fmt.Sscanf(v, "%d.%d.%d", &major, &minor, &patch)
	if n < 2 {
		return false, fmt.Errorf("invalid Go version %q: %w", v, err)
	}
	// At the minimum minor version, require a release like 1.24.0, not 1.24 or 1.24rc1.
	return major > 1 || major == 1 && (minor > minGoMinor || minor == minGoMinor && n == 3), nil
}

func regularFileExists(file string) (bool, error) {
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", file)
	}
	return true, nil
}

func writeGeneratedFile(file string, contents []byte, mode os.FileMode) error {
	exists, err := regularFileExists(file)
	if err != nil {
		return err
	}
	if exists {
		if err := os.Remove(file); err != nil {
			return err
		}
	}
	return os.WriteFile(file, contents, mode)
}

func scriptPackage(pkg string) (name, ext string, ok bool) {
	if !strings.HasPrefix(pkg, goDLModule+"/") || path.Clean(pkg) != pkg {
		return "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(pkg, goDLModule+"/"), "/")
	if len(parts) != 3 ||
		(parts[0] != "latest" && parts[0] != "static") ||
		(parts[2] != "sh" && parts[2] != "ps1") {

		return "", "", false
	}
	return parts[1] + "." + parts[2], parts[2], true
}

func writeLaunchers(dir string, packages []string) ([]string, error) {
	var launchers []string
	for _, pkg := range packages {
		name, ext, ok := scriptPackage(pkg)
		if !ok {
			continue
		}
		mode := os.FileMode(0o644)
		if ext == "sh" {
			mode = 0o755
		}

		vendoredPath := path.Join("vendor", pkg, name)
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(vendoredPath))); err != nil {
			return nil, fmt.Errorf("cannot create launcher %s: %w", name, err)
		}
		var launcher bytes.Buffer
		data := struct{ VendoredPath string }{VendoredPath: vendoredPath}
		if err := launcherTemplates.ExecuteTemplate(&launcher, "launcher."+ext+".tmpl", data); err != nil {
			return nil, fmt.Errorf("render launcher %s: %w", name, err)
		}
		launcherPath := filepath.Join(dir, name)
		if err := writeGeneratedFile(launcherPath, launcher.Bytes(), mode); err != nil {
			return nil, err
		}
		launchers = append(launchers, name)
	}
	return launchers, nil
}

// stageBootstrapFiles stages the generated bootstrap files in Git.
// launchers includes every generated launcher; shellLaunchers is the subset
// to mark executable in the Git index.
func stageBootstrapFiles(dir string, launchers, shellLaunchers []string) error {
	files := append([]string{".gitattributes", "go.mod"}, launchers...)
	for _, name := range []string{"go.sum", "vendor"} {
		_, err := os.Stat(filepath.Join(dir, name))
		if err == nil {
			files = append(files, name)
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// These paths can disappear during regeneration. Stage deletions if Git tracks them.
		tracked, err := runGit(dir, "ls-files", "--", name)
		if err != nil {
			return fmt.Errorf("check whether Git tracks %s: %w", name, err)
		}
		if len(tracked) != 0 {
			files = append(files, name)
		}
	}
	if _, err := runGit(dir, append([]string{"add", "-A", "--"}, files...)...); err != nil {
		return fmt.Errorf("stage bootstrap files: %w", err)
	}
	if len(shellLaunchers) != 0 {
		if _, err := runGit(dir, append([]string{"add", "--chmod=+x", "--"}, shellLaunchers...)...); err != nil {
			return fmt.Errorf("mark staged shell launchers executable: %w", err)
		}
	}
	return nil
}

func runGit(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"--literal-pathspecs"}, args...)...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func shellLauncherWarning(goos, dir string, launchers []string) string {
	if goos != "windows" || len(launchers) == 0 {
		return ""
	}
	var warning strings.Builder
	warning.WriteString(`warning: Windows cannot set Unix executable bits.
Use -stage when running setup (or rerun with -f -stage) to stage the bootstrap
files and mark shell launchers executable in Git.

To set the executable bit manually, run this PowerShell command from the same
directory where you ran setup:

`)
	warning.WriteString("  git --literal-pathspecs add --chmod=+x --")
	// Double straight and curly apostrophes so paths stay literal when pasted into PowerShell.
	escapeQuotes := strings.NewReplacer("'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019")
	for _, launcher := range launchers {
		fmt.Fprintf(&warning, " '%s'", escapeQuotes.Replace(filepath.ToSlash(filepath.Join(dir, launcher))))
	}
	return warning.String()
}

func bootstrapModulePath(dir string) (string, error) {
	var mod struct {
		Path  string
		Dir   string
		GoMod string
	}
	if err := runGoDecodeJSON(dir, &mod, "list", "-mod=readonly", "-m", "-json"); err != nil {
		return "", err
	}
	if mod.GoMod == "" {
		return "example.com/bootstrap", nil
	}
	target, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(mod.Dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", err
	}
	return path.Join(mod.Path, filepath.ToSlash(rel)), nil
}

func runGoDecodeJSON(dir string, value interface{}, args ...string) error {
	var out bytes.Buffer
	if err := runGo(dir, &out, args...); err != nil {
		return err
	}
	if err := json.Unmarshal(out.Bytes(), value); err != nil {
		return fmt.Errorf("decode go %s output: %w", strings.Join(args, " "), err)
	}
	return nil
}

func runGo(dir string, stdout io.Writer, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stdout = stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}
	return nil
}
