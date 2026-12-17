// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSetup verifies that a standalone module vendors only the requested scripts
// and generates usable launchers, so CI can run the checked-in scripts directly.
func TestSetup(t *testing.T) {
	const sh = "latest/msgo/sh/msgo.sh"
	const ps1 = "latest/msgo/ps1/msgo.ps1"
	const pinned = "static/msgo1.24.12-1/sh/msgo1.24.12-1.sh"
	scripts := []string{sh, ps1, pinned}
	setGoEnv(t, scriptProxy(t, scripts))

	for _, tt := range []struct {
		name        string
		packageArgs []string
		wantScripts map[string]bool
		existingDir bool
	}{
		{
			// Cover the simplest invocation so users need not spell out the module path.
			name:        "one package by shorthand",
			packageArgs: []string{"-p", "latest/msgo/sh"},
			wantScripts: map[string]bool{sh: true},
		},
		{
			// Mix path forms and script types so one invocation can serve both kinds of CI runner.
			name: "mixed shorthand and full paths",
			packageArgs: []string{
				"-p", "github.com/microsoft/go-dl/latest/msgo/ps1",
				"-p", "static/msgo1.24.12-1/sh",
			},
			wantScripts: map[string]bool{ps1: true, pinned: true},
		},
		{
			// An existing directory is not necessarily a module; -f must still initialize it.
			name:        "force in an existing directory without a module",
			packageArgs: []string{"-f", "-p", "latest/msgo/sh"},
			wantScripts: map[string]bool{sh: true},
			existingDir: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "custom bootstrap")
			if tt.existingDir {
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			args := append(tt.packageArgs, target+string(filepath.Separator))
			opts, err := parseArgs(flag.NewFlagSet("ms-go-dl-setup-scripts", flag.ContinueOnError), args)
			if err != nil {
				t.Fatal(err)
			}
			if err := setup(opts); err != nil {
				t.Fatal(err)
			}
			goMod := string(readFile(t, filepath.Join(target, "go.mod")))
			if !strings.HasPrefix(goMod, "module example.com/bootstrap\n") {
				t.Errorf("go.mod does not use the standalone bootstrap module path:\n%s", goMod)
			}
			if !strings.Contains(goMod, "\nrequire "+goDLModule+" v0.0.0") {
				t.Errorf("go.mod does not require the resolved go-dl version:\n%s", goMod)
			}
			if !strings.Contains(goMod, "\ntool ") {
				t.Errorf("go.mod has no tool directives:\n%s", goMod)
			}
			if _, err := os.Stat(filepath.Join(target, "tools.go")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("setup should not generate tools.go, got %v", err)
			}
			for _, script := range scripts {
				tool := goDLModule + "/" + filepath.ToSlash(filepath.Dir(script))
				if strings.Contains(goMod, tool+"\n") != tt.wantScripts[script] {
					t.Errorf("unexpected selection for %s in go.mod:\n%s", tool, goMod)
				}
				vendored := filepath.Join("vendor", "github.com", "microsoft", "go-dl", script)
				path := filepath.Join(target, vendored)
				launcher := filepath.Join(target, filepath.Base(script))
				if tt.wantScripts[script] {
					if !bytes.Equal(readFile(t, path), readFile(t, filepath.Join("..", "..", script))) {
						t.Errorf("vendored %s differs from the original", script)
					}
					if !bytes.Contains(readFile(t, launcher), []byte(filepath.ToSlash(vendored))) {
						t.Errorf("launcher %s does not point to %s", launcher, vendored)
					}
					if runtime.GOOS != "windows" && filepath.Ext(launcher) == ".sh" {
						info, err := os.Stat(launcher)
						if err != nil {
							t.Fatal(err)
						}
						if info.Mode().Perm()&0o100 == 0 {
							t.Errorf("shell launcher %s is not executable", launcher)
						}
					}
				} else {
					if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("unselected script %s should not be vendored, got %v", script, err)
					}
					if _, err := os.Stat(launcher); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("unselected script %s should not have a launcher, got %v", script, err)
					}
				}
			}
		})
	}
}

// TestSetupForceReplacesGeneratedFiles checks that -f updates the selected
// scripts without changing unselected launchers or churning an unchanged dependency pin.
func TestSetupForceReplacesGeneratedFiles(t *testing.T) {
	const oldScript = "latest/msgo/ps1/msgo.ps1"
	const newScript = "latest/msgo/sh/msgo.sh"
	const otherTool = "example.test/tool"
	setGoEnv(t, scriptProxy(t, []string{oldScript, newScript}))
	root := t.TempDir()
	dir := filepath.Join(root, "bootstrap")
	if err := setup(options{dir: dir, packages: []string{goDLModule + "/latest/msgo/ps1"}}); err != nil {
		t.Fatal(err)
	}
	toolDir := filepath.Join(root, "tool")
	if err := os.Mkdir(toolDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(toolDir, "go.mod"), []byte("module "+otherTool+"\n\ngo 1.18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	toolSource := []byte("package main\n\nfunc main() {}\n")
	if err := os.WriteFile(filepath.Join(toolDir, "main.go"), toolSource, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runGo(dir, os.Stdout, "mod", "edit", "-go=1.23.0", "-toolchain=none",
		"-tool="+otherTool, "-require="+otherTool+"@v0.0.0", "-replace="+otherTool+"=../tool"); err != nil {
		t.Fatal(err)
	}
	goSum := readFile(t, filepath.Join(dir, "go.sum"))
	attributes := filepath.Join(dir, ".gitattributes")
	expectedAttributes := readFile(t, attributes)
	launcher := filepath.Join(dir, "msgo.sh")
	for _, file := range []string{attributes, launcher} {
		if err := os.WriteFile(file, []byte("stale contents\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldLauncher := filepath.Join(dir, "msgo.ps1")
	oldLauncherContents := readFile(t, oldLauncher)

	opts, err := parseArgs(flag.NewFlagSet("ms-go-dl-setup-scripts", flag.ContinueOnError), []string{"-f", "-p", "latest/msgo/sh", dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := setup(opts); err != nil {
		t.Fatal(err)
	}

	goMod := string(readFile(t, filepath.Join(dir, "go.mod")))
	if !strings.Contains(goMod, goDLModule+"/latest/msgo/sh\n") || strings.Contains(goMod, goDLModule+"/latest/msgo/ps1") {
		t.Errorf("go.mod did not replace the package selection:\n%s", goMod)
	}
	if !strings.Contains(goMod, "\ngo 1.24.0\n") {
		t.Errorf("go.mod did not raise the Go requirement to 1.24.0:\n%s", goMod)
	}
	if !strings.Contains(goMod, otherTool+"\n") {
		t.Errorf("go.mod did not preserve the unrelated tool directive:\n%s", goMod)
	}
	if !bytes.Equal(readFile(t, filepath.Join(dir, "vendor", filepath.FromSlash(otherTool), "main.go")), toolSource) {
		t.Error("setup changed the unrelated vendored tool")
	}
	if !bytes.Equal(expectedAttributes, readFile(t, attributes)) {
		t.Error("setup did not replace .gitattributes")
	}
	vendor := filepath.Join(dir, "vendor", filepath.FromSlash(goDLModule))
	if _, err := os.Stat(filepath.Join(vendor, oldScript)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unselected script %s was not removed from vendor: %v", oldScript, err)
	}
	if !bytes.Equal(readFile(t, filepath.Join(vendor, newScript)), readFile(t, filepath.Join("..", "..", newScript))) {
		t.Error("updated vendored script differs from the original")
	}
	if !bytes.Contains(readFile(t, launcher), []byte("vendor/"+goDLModule+"/"+newScript)) {
		t.Error("replacement launcher does not point to the selected script")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(launcher)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o100 == 0 {
			t.Error("replacement shell launcher is not executable")
		}
	}
	if !strings.Contains(goMod, goDLModule+" v0.0.0\n") && !strings.Contains(goMod, goDLModule+" v0.0.0 // indirect\n") {
		t.Errorf("regeneration changed the dependency pin:\n%s", goMod)
	}
	if got := readFile(t, filepath.Join(dir, "go.sum")); !bytes.Equal(goSum, got) {
		t.Errorf("regeneration changed go.sum:\n got %s\nwant %s", got, goSum)
	}
	if !bytes.Equal(oldLauncherContents, readFile(t, oldLauncher)) {
		t.Error("update changed the unselected launcher")
	}
}

func TestReplaceToolDirectivesKeepsNewerGoVersion(t *testing.T) {
	setGoEnv(t, "off")
	dir := t.TempDir()
	file := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(file, []byte("module example.test/bootstrap\n\ngo 1.25.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := replaceToolDirectives(dir, []string{goDLModule + "/latest/msgo/sh"}); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, file)); !strings.Contains(got, "\ngo 1.25.1\n") {
		t.Errorf("go.mod did not preserve the newer Go requirement:\n%s", got)
	}
}

func TestMeetsGoMinimum(t *testing.T) {
	for _, tt := range []struct {
		version string
		want    bool
	}{
		{"1.23.12", false},
		{"1.24", false},
		{"1.24rc1", false},
		{"1.24.0", true},
		{"1.25rc1", true},
	} {
		if got, err := meetsGoMinimum(tt.version); err != nil || got != tt.want {
			t.Errorf("meetsGoMinimum(%q) = %t, %v; want %t, nil", tt.version, got, err, tt.want)
		}
	}
}

// TestSetupUsesEnclosingModulePath checks that setup derives the nested module's
// path from the enclosing module without modifying the application's go.mod.
func TestSetupUsesEnclosingModulePath(t *testing.T) {
	setGoEnv(t, scriptProxy(t, []string{"latest/msgo/sh/msgo.sh"}))
	parent := t.TempDir()
	parentGoMod := filepath.Join(parent, "go.mod")
	before := []byte("module example.test/app\n\ngo 1.18\n")
	if err := os.WriteFile(parentGoMod, before, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "eng", "bootstrap")
	if err := setup(options{dir: dir, packages: []string{"github.com/microsoft/go-dl/latest/msgo/sh"}}); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, filepath.Join(dir, "go.mod"))); !strings.HasPrefix(got, "module example.test/app/eng/bootstrap\n") {
		t.Errorf("go.mod does not use the target's path in the enclosing module:\n%s", got)
	}
	if !bytes.Equal(before, readFile(t, parentGoMod)) {
		t.Error("setup changed the enclosing go.mod")
	}
}

// TestSetupPreservesShellLineEndings checks a Git checkout with core.autocrlf
// enabled, so automatic CRLF conversion cannot break scripts on Unix CI runners.
func TestSetupPreservesShellLineEndings(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required to test checkout line endings")
	}
	const script = "latest/msgo/sh/msgo.sh"
	setGoEnv(t, scriptProxy(t, []string{script}))
	t.Setenv("GIT_ATTR_NOSYSTEM", "1")
	root := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "core.autocrlf=true", "-c", "core.attributesFile=" + os.DevNull}, args...)...)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	runGit("init", "--template=", "-q")
	bootstrap := filepath.Join("eng", "bootstrap")
	if err := setup(options{dir: filepath.Join(root, bootstrap), packages: []string{"github.com/microsoft/go-dl/latest/msgo/sh"}}); err != nil {
		t.Fatal(err)
	}
	vendored := filepath.Join(bootstrap, "vendor", "github.com", "microsoft", "go-dl", script)
	runGit("add", "--", filepath.ToSlash(filepath.Join(bootstrap, ".gitattributes")), filepath.ToSlash(vendored))
	if err := os.Remove(filepath.Join(root, vendored)); err != nil {
		t.Fatal(err)
	}
	runGit("checkout-index", "--", filepath.ToSlash(vendored))
	if !bytes.Equal(readFile(t, filepath.Join(root, vendored)), readFile(t, filepath.Join("..", "..", script))) {
		t.Error("Git checkout with core.autocrlf=true changed the shell script")
	}
}

// TestSetupStage checks the real Git index with file mode detection disabled.
// This guards against staging by default, picking up unrelated files, or
// checking out a non-executable launcher on Unix after staging on Windows.
func TestSetupStage(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required to test staging")
	}
	const sh = "latest/msgo/sh/msgo.sh"
	const ps1 = "latest/msgo/ps1/msgo.ps1"
	setGoEnv(t, scriptProxy(t, []string{sh, ps1}))
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return string(output)
	}
	git("init", "--template=", "-q")
	git("config", "core.filemode", "false")
	bootstrap := "eng/team's [bootstrap]"
	dir := filepath.Join(root, filepath.FromSlash(bootstrap))
	args := []string{"-p", "latest/msgo/sh", "-p", "latest/msgo/ps1", dir}
	runSetup := func(args []string) {
		t.Helper()
		opts, err := parseArgs(flag.NewFlagSet("ms-go-dl-setup-scripts", flag.ContinueOnError), args)
		if err != nil {
			t.Fatal(err)
		}
		if err := setup(opts); err != nil {
			t.Fatal(err)
		}
	}
	runSetup(args)
	if got := git("ls-files"); got != "" {
		t.Fatalf("setup without -stage unexpectedly staged:\n%s", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("unrelated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runSetup(append([]string{"-f", "-stage"}, args...))

	for _, file := range []struct{ name, mode string }{
		{".gitattributes", "100644"},
		{"go.mod", "100644"},
		{"go.sum", "100644"},
		{"msgo.sh", "100755"},
		{"msgo.ps1", "100644"},
		{"vendor/modules.txt", "100644"},
		{"vendor/" + goDLModule + "/" + sh, "100644"},
		{"vendor/" + goDLModule + "/" + ps1, "100644"},
	} {
		if got := git("--literal-pathspecs", "ls-files", "--stage", "--", bootstrap+"/"+file.name); !strings.HasPrefix(got, file.mode+" ") {
			t.Errorf("staged %s = %q, want mode %s", file.name, got, file.mode)
		}
	}
	if got := git("--literal-pathspecs", "ls-files", "--", bootstrap+"/notes.txt"); got != "" {
		t.Errorf("setup staged an unrelated file: %s", got)
	}

	runSetup([]string{"-f", "-stage", "-p", "latest/msgo/sh", dir})
	if got := git("--literal-pathspecs", "ls-files", "--", bootstrap+"/vendor/"+goDLModule+"/"+ps1); got != "" {
		t.Errorf("setup did not stage removal of the deselected vendored script:\n%s", got)
	}
	if got := git("--literal-pathspecs", "ls-files", "--", bootstrap+"/vendor/"+goDLModule+"/"+sh); got == "" {
		t.Error("setup removed the selected vendored script from the index")
	}
}

// TestSetupStageFailureKeepsGeneratedFiles checks that setup reports a Git
// failure without discarding generated files that users can stage manually.
func TestSetupStageFailureKeepsGeneratedFiles(t *testing.T) {
	setGoEnv(t, scriptProxy(t, []string{"latest/msgo/sh/msgo.sh"}))
	root := t.TempDir()
	t.Setenv("GIT_DIR", filepath.Join(root, "nonexistent.git"))
	dir := filepath.Join(root, "bootstrap")
	if err := setup(options{dir: dir, packages: []string{goDLModule + "/latest/msgo/sh"}, stage: true}); err == nil {
		t.Fatal("setup with an invalid Git directory succeeded")
	}
	readFile(t, filepath.Join(dir, "go.mod"))
	readFile(t, filepath.Join(dir, ".gitattributes"))
}

// TestShellLauncherWarning checks when the Windows hint appears and how it
// quotes paths, so users can paste the fallback even with apostrophes or
// Git glob characters in the target directory name.
func TestShellLauncherWarning(t *testing.T) {
	dir := filepath.Join("eng", "team's [bootstrap]", "\u2018dev\u2019")
	launchers := []string{"msgo.sh", "msgo-previous.sh"}
	warning := shellLauncherWarning("windows", dir, launchers)
	if !strings.Contains(warning, "-stage") {
		t.Errorf("Windows warning does not mention -stage: %q", warning)
	}
	const want = "  git --literal-pathspecs add --chmod=+x -- 'eng/team''s [bootstrap]/\u2018\u2018dev\u2019\u2019/msgo.sh' 'eng/team''s [bootstrap]/\u2018\u2018dev\u2019\u2019/msgo-previous.sh'"
	if !strings.HasSuffix(warning, "\n"+want) {
		t.Errorf("Windows warning = %q, want command %q", warning, want)
	}
	if warning := shellLauncherWarning("windows", dir, nil); warning != "" {
		t.Errorf("unexpected warning without shell launchers: %q", warning)
	}
	if warning := shellLauncherWarning("linux", dir, launchers); warning != "" {
		t.Errorf("unexpected warning on Linux: %q", warning)
	}
}

// TestParseArgsRequiresOneTarget checks that setup rejects ambiguous or missing
// destinations instead of risking writes to an unintended directory.
func TestParseArgsRequiresOneTarget(t *testing.T) {
	for _, args := range [][]string{
		// An omitted target must not default to the working directory.
		{"-p", "github.com/microsoft/go-dl/latest/msgo/sh"},
		// A second target must not be silently ignored.
		{"-p", "github.com/microsoft/go-dl/latest/msgo/sh", "first", "second"},
		// An explicitly empty target must not be cleaned to ".".
		{"-p", "github.com/microsoft/go-dl/latest/msgo/sh", ""},
	} {
		if _, err := parseArgs(flag.NewFlagSet("ms-go-dl-setup-scripts", flag.ContinueOnError), args); err == nil {
			t.Errorf("parseArgs(%q) accepted invalid target arguments", args)
		}
	}
}

// TestParseArgsRequiresPackages checks for a clear missing-package error so
// users who forget -p get guidance instead of an empty bootstrap module.
func TestParseArgsRequiresPackages(t *testing.T) {
	_, err := parseArgs(flag.NewFlagSet("ms-go-dl-setup-scripts", flag.ContinueOnError), []string{"bootstrap"})
	if err == nil || !strings.Contains(err.Error(), "at least one package with -p") {
		t.Errorf("parseArgs without -p = %v, want a missing-package error", err)
	}
}

func TestParseArgsRejectsNonScriptPackages(t *testing.T) {
	for _, pkg := range []string{
		"example.test/tool/latest/msgo/sh",
		goDLModule + "/latest/msgo",
		"latest/msgo/bash",
		"latest//sh",
	} {
		args := []string{"-f", "-p", "latest/msgo/sh", "-p", pkg, "bootstrap"}
		_, err := parseArgs(flag.NewFlagSet("ms-go-dl-setup-scripts", flag.ContinueOnError), args)
		if err == nil || !strings.Contains(err.Error(), "not a script package from "+goDLModule) {
			t.Errorf("parseArgs(%q) = %v, want an unsupported package error", args, err)
		}
	}
}

// TestSetupPreservesExistingModule checks that setup refuses an existing target
// without -f, protecting the module's metadata from accidental changes.
func TestSetupPreservesExistingModule(t *testing.T) {
	dir := t.TempDir()
	goMod := filepath.Join(dir, "go.mod")
	before := []byte("module example.test/existing\n")
	if err := os.WriteFile(goMod, before, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setup(options{dir: dir, packages: []string{"github.com/microsoft/go-dl/latest/msgo/sh"}}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("setup on an existing module = %v, want os.ErrExist", err)
	}
	if !bytes.Equal(before, readFile(t, goMod)) {
		t.Error("setup changed the existing go.mod")
	}
}

// TestSetupRemovesIncompleteModule checks that a dependency resolution failure
// leaves no partial target that would block a retry without -f.
func TestSetupRemovesIncompleteModule(t *testing.T) {
	setGoEnv(t, "off")
	dir := filepath.Join(t.TempDir(), "eng", "bootstrap")
	if err := setup(options{dir: dir, packages: []string{"github.com/microsoft/go-dl/latest/msgo/sh"}}); err == nil || !strings.Contains(err.Error(), "go mod tidy:") {
		t.Fatalf("setup = %v, want go mod tidy to fail", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("incomplete bootstrap module was not removed: %v", err)
	}
}

func setGoEnv(t *testing.T, proxy string) {
	t.Helper()
	t.Setenv("GOENV", "off")
	t.Setenv("GOFLAGS", "-modcacherw")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOPRIVATE", "")
	t.Setenv("GONOPROXY", "")
	t.Setenv("GOPROXY", proxy)
	t.Setenv("GOSUMDB", "off")
	if err := checkGoToolchain(""); errors.Is(err, errOldGo) {
		t.Skip(err)
	} else if err != nil {
		t.Fatal(err)
	}
}

func scriptProxy(t *testing.T, scripts []string) string {
	t.Helper()
	const module = "github.com/microsoft/go-dl"
	const version = "v0.0.0"
	repo := filepath.Join("..", "..")
	names := []string{"go.mod", "LICENSE"}
	for _, script := range scripts {
		names = append(names, script, filepath.Join(filepath.Dir(script), "embed.go"))
	}
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	for _, name := range names {
		w, err := zw.Create(module + "@" + version + "/" + filepath.ToSlash(name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(readFile(t, filepath.Join(repo, name))); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"/" + module + "/@v/list":                 []byte(version + "\n"),
		"/" + module + "/@v/" + version + ".info": []byte(`{"Version":"` + version + `","Time":"2025-01-01T00:00:00Z"}`),
		"/" + module + "/@v/" + version + ".mod":  readFile(t, filepath.Join(repo, "go.mod")),
		"/" + module + "/@v/" + version + ".zip":  archive.Bytes(),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body, ok := files[r.URL.Path]; ok {
			_, _ = w.Write(body)
		} else {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
