// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mkdl

import (
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"
	"go/format"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/microsoft/go-dl/internal/version"
)

//go:embed script.sh.tmpl script.ps1.tmpl script.go.tmpl
var scriptTemplatesFS embed.FS

var scriptTemplates = template.Must(
	template.New("scripts").Funcs(
		commonTemplateFuncs,
	).Funcs(
		template.FuncMap{
			"shQuote": func(s string) string {
				return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
			},
			"psQuote": func(s string) string {
				return "'" + strings.ReplaceAll(s, "'", "''") + "'"
			},
		},
	).ParseFS(
		scriptTemplatesFS,
		"script.sh.tmpl",
		"script.ps1.tmpl",
		"script.go.tmpl",
	))

func generateScripts(pkgDir string, data packageTemplateData) error {
	armor, key, err := version.MicrosoftSigningKey()
	if err != nil {
		return err
	}
	scriptData := struct {
		packageTemplateData
		KeyArmor    string
		KeyModulus  string
		KeyExponent string
	}{
		packageTemplateData: data,
		KeyArmor:            strings.TrimSpace(armor),
		KeyModulus:          base64.StdEncoding.EncodeToString(key.N.Bytes()),
		KeyExponent:         base64.StdEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}
	for _, extension := range []string{"sh", "ps1"} {
		name := data.Command + "." + extension
		scriptDir := filepath.Join(pkgDir, extension)
		if err := os.MkdirAll(scriptDir, 0o755); err != nil {
			return fmt.Errorf("create script package %q: %w", scriptDir, err)
		}

		var script bytes.Buffer
		if err := scriptTemplates.ExecuteTemplate(&script, "script."+extension+".tmpl", scriptData); err != nil {
			return fmt.Errorf("render script %q: %w", filepath.Join(scriptDir, name), err)
		}
		if err := os.WriteFile(filepath.Join(scriptDir, name), script.Bytes(), 0o644); err != nil {
			return fmt.Errorf("write script %q: %w", filepath.Join(scriptDir, name), err)
		}

		var marker bytes.Buffer
		if err := scriptTemplates.ExecuteTemplate(&marker, "script.go.tmpl", name); err != nil {
			return fmt.Errorf("render script package %q: %w", scriptDir, err)
		}
		formatted, err := format.Source(marker.Bytes())
		if err != nil {
			return fmt.Errorf("format script package %q: %w", scriptDir, err)
		}
		if err := os.WriteFile(filepath.Join(scriptDir, "main.go"), formatted, 0o644); err != nil {
			return fmt.Errorf("write script package %q: %w", scriptDir, err)
		}
	}
	return nil
}
