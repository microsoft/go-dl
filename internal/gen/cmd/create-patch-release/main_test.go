// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-github/v92/github"
)

func TestCreatePatchRelease(t *testing.T) {
	const releasesPath = "/repos/example/repo/releases"

	t.Chdir(t.TempDir())
	runGit := func(args ...string) string {
		t.Helper()
		out, err := git(t.Context(), args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	runGit("init")
	runGit("config", "user.name", "Release Test")
	runGit("config", "user.email", "release-test@example.invalid")
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Unreleased older commit")
	olderCommit := runGit("rev-parse", "HEAD")
	runGit("tag", "--no-sign", "v2.0.0")
	runGit("tag", "--no-sign", "v1.9.0-rc.1")
	t.Run("initial stable tag required", func(t *testing.T) {
		err := createPatchRelease(t.Context(), nil, "example", "repo", olderCommit)
		if err == nil || !strings.Contains(err.Error(), "push the initial stable tag manually") {
			t.Fatalf("got error %v, want an initial stable tag error", err)
		}
	})
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Initial release")
	runGit("tag", "--no-sign", "v0.1.9")
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Latest release")
	runGit("tag", "--no-sign", "-m", "Latest release", "v0.1.10")
	latestCommit := runGit("rev-parse", "HEAD")
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Queued release")
	queuedCommit := runGit("rev-parse", "HEAD")
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Next release")
	newCommit := runGit("rev-parse", "HEAD")
	divergentCommit := runGit("commit-tree", latestCommit+"^{tree}", "-p", latestCommit, "-m", "Release on a divergent branch")

	for _, tt := range []struct {
		name        string
		commit      string
		refStatus   int
		lookup      int
		existingSHA string
		wantTag     string
		previousTag string
		localTag    []string
		wantErr     string
		wantCreates int32
	}{
		{name: "patch from highest compatible stable tag", refStatus: http.StatusCreated, previousTag: "v0.1.10", wantCreates: 1},
		{name: "tag already has a release", commit: latestCommit, wantTag: "v0.1.10", lookup: http.StatusOK},
		{name: "release lookup failure", commit: latestCommit, wantTag: "v0.1.10", lookup: http.StatusForbidden, wantErr: "look up release for v0.1.10"},
		{name: "stale run skipped", commit: olderCommit},
		{name: "bump past a higher annotated tag", localTag: []string{"-m", "Unpublished", "v0.1.12", queuedCommit}, refStatus: http.StatusCreated, wantTag: "v0.1.13", previousTag: "v0.1.12", wantCreates: 1},
		{name: "skip target older than an unpublished tag", localTag: []string{"-m", "Unpublished", "v0.1.12", newCommit}, commit: queuedCommit},
		{name: "divergent stable tag fails", localTag: []string{"-m", "Divergent", "v0.1.12", divergentCommit}, wantErr: "merge the tagged commit into main or publish a higher stable tag on main"},
		{name: "higher tag supersedes divergent tag", localTag: []string{"v0.1.13", queuedCommit}, refStatus: http.StatusCreated, wantTag: "v0.1.14", previousTag: "v0.1.13", wantCreates: 1},
		{name: "publish missing release for existing tag", localTag: []string{"v0.1.12", newCommit}, lookup: http.StatusNotFound, existingSHA: newCommit, wantTag: "v0.1.12", previousTag: "v0.1.10", wantCreates: 1},
		{name: "tag created after checkout", refStatus: http.StatusUnprocessableEntity, existingSHA: olderCommit, wantErr: "start a fresh run"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "higher tag supersedes divergent tag" {
				runGit("tag", "--no-sign", "v0.1.12", divergentCommit)
				t.Cleanup(func() { runGit("tag", "-d", "v0.1.12") })
			}
			if len(tt.localTag) != 0 {
				runGit(append([]string{"tag", "--no-sign"}, tt.localTag...)...)
				t.Cleanup(func() {
					runGit("tag", "-d", tt.localTag[len(tt.localTag)-2])
				})
			}
			commit := newCommit
			if tt.commit != "" {
				commit = tt.commit
			}
			wantTag := tt.wantTag
			if wantTag == "" {
				wantTag = "v0.1.11"
			}
			var creates, reserves atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET " + releasesPath + "/tags/" + wantTag:
					if tt.lookup == 0 {
						t.Error("looked up a release for a new tag")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					w.WriteHeader(tt.lookup)
					fmt.Fprint(w, `{}`)
				case "POST " + releasesPath + "/generate-notes":
					checkBody(t, r.Body, map[string]string{
						"tag_name": wantTag, "previous_tag_name": tt.previousTag, "target_commitish": commit,
					})
					fmt.Fprint(w, `{"body":"Generated notes"}`)
				case "POST /repos/example/repo/git/refs":
					if attempt := reserves.Add(1); attempt != 1 || tt.refStatus == 0 {
						t.Errorf("unexpected tag reservation attempt %d", attempt)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					checkBody(t, r.Body, map[string]string{"ref": "refs/tags/" + wantTag, "sha": commit})
					w.WriteHeader(tt.refStatus)
					fmt.Fprint(w, `{}`)
				case "GET /repos/example/repo/git/ref/tags/" + wantTag:
					if tt.existingSHA == "" {
						t.Error("looked up an unexpected tag")
					}
					fmt.Fprintf(w, `{"object":{"type":"commit","sha":%q}}`, tt.existingSHA)
				case "POST " + releasesPath:
					if tt.refStatus != 0 && reserves.Load() != 1 {
						t.Error("published without reserving the new tag")
					}
					checkBody(t, r.Body, map[string]string{
						"tag_name": wantTag, "target_commitish": commit, "name": wantTag, "body": "Generated notes",
					})
					creates.Add(1)
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, `{}`)
				default:
					t.Errorf("unexpected GitHub request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()

			client, err := github.NewClient(github.WithURLs(new(server.URL+"/"), nil))
			if err != nil {
				t.Fatal(err)
			}
			err = createPatchRelease(t.Context(), client, "example", "repo", commit)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got error %v, want %q", err, tt.wantErr)
			}
			if got := creates.Load(); got != tt.wantCreates {
				t.Errorf("created %d releases, want %d", got, tt.wantCreates)
			}
		})
	}
}

func checkBody(t *testing.T, body io.Reader, want map[string]string) {
	t.Helper()
	var got map[string]string
	if err := json.NewDecoder(body).Decode(&got); err != nil {
		t.Errorf("decode GitHub request: %v", err)
	} else if !maps.Equal(got, want) {
		t.Errorf("request body = %v, want %v", got, want)
	}
}
