// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mkdl

import (
	"bytes"
	_ "embed"
	"fmt"
	"text/template"

	"github.com/microsoft/go-dl/internal/gen/db"
)

//go:embed versions.md.tmpl
var versionsTemplateText string

var versionsTemplate = template.Must(
	template.New("versions").Funcs(
		commonTemplateFuncs,
	).Parse(
		versionsTemplateText,
	))

type versionsTemplateData struct {
	CurrentSeries   string
	PreviousSeries  string
	CurrentVersion  string
	PreviousVersion string
}

func generateVersions(current, previous db.Entry) ([]byte, error) {
	var content bytes.Buffer
	data := versionsTemplateData{
		CurrentSeries:   current.Version.MajorMinor(),
		PreviousSeries:  previous.Version.MajorMinor(),
		CurrentVersion:  current.Version.Full(),
		PreviousVersion: previous.Version.Full(),
	}
	if err := versionsTemplate.Execute(&content, data); err != nil {
		return nil, fmt.Errorf("execute VERSIONS.md template: %w", err)
	}
	return content.Bytes(), nil
}
