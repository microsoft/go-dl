// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mkdl

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"text/template"
)

//go:embed template.go.tmpl
var packageTemplateText string

var packageTemplate = template.Must(
	template.New("package").Funcs(
		commonTemplateFuncs,
	).Parse(
		packageTemplateText,
	))

func generateWrapper(pkgDir string, data packageTemplateData) error {
	var content bytes.Buffer
	if err := packageTemplate.Execute(&content, data); err != nil {
		return fmt.Errorf("execute package template for %q: %w", data.Dir, err)
	}
	formatted, err := format.Source(content.Bytes())
	if err != nil {
		return fmt.Errorf("format generated package %q: %w", data.Dir, err)
	}
	mainPath := filepath.Join(pkgDir, "main.go")
	if err := os.WriteFile(mainPath, formatted, 0o644); err != nil {
		return fmt.Errorf("write generated package %q: %w", mainPath, err)
	}
	return nil
}
