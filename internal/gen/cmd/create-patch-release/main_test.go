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
	const stable = `{"tag_name":"v0.1.9"}`
	const latest = `{"tag_name":"v0.1.10"}`
	const ignored = `{"tag_name":"v1.0.0","draft":true},{"tag_name":"v2.0.0","prerelease":true},
		{"tag_name":"v3.0.0-rc.1"},{"tag_name":"v4.0.0+build"},{"tag_name":"v5.0"},{"tag_name":"nested/v6.0.0"}`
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
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Initial release")
	runGit("tag", "--no-sign", "v0.1.9")
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Latest release")
	runGit("tag", "--no-sign", "-m", "Latest release", "v0.1.10")
	runGit("commit", "--allow-empty", "--no-gpg-sign", "-m", "Next release")
	newCommit := runGit("rev-parse", "HEAD")

	for _, tt := range []struct {
		name        string
		firstPage   string
		secondPage  string
		commit      string
		tipTags     []string
		refStatus   int
		existingSHA string
		wantTag     string
		wantErr     string
		wantCreates int32
	}{
		{name: "patch from highest stable release", firstPage: stable + "," + ignored, secondPage: latest, refStatus: http.StatusCreated, wantCreates: 1},
		{name: "initial release required", firstPage: ignored, wantErr: "create the initial release manually"},
		{name: "tip already released", firstPage: stable, tipTags: []string{"v0.1.9"}},
		{name: "stale run skipped", firstPage: stable + "," + latest, commit: olderCommit},
		{name: "skip tag reserved for an earlier commit", firstPage: latest, refStatus: http.StatusUnprocessableEntity, existingSHA: olderCommit, wantTag: "v0.1.12", wantCreates: 1},
		{name: "retry after reserving tag", firstPage: latest, refStatus: http.StatusConflict, existingSHA: newCommit, wantCreates: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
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
				case "GET " + releasesPath:
					if r.URL.Query().Get("page") == "2" {
						fmt.Fprintf(w, "[%s]", tt.secondPage)
					} else {
						if tt.secondPage != "" {
							w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?page=2>; rel="next"`, r.Host, releasesPath))
						}
						fmt.Fprintf(w, "[%s]", tt.firstPage)
					}
				case "POST " + releasesPath + "/generate-notes":
					checkBody(t, r.Body, map[string]string{
						"tag_name": wantTag, "previous_tag_name": "v0.1.10", "target_commitish": commit,
					})
					fmt.Fprint(w, `{"body":"Generated notes"}`)
				case "POST /repos/example/repo/git/refs":
					switch attempt := reserves.Add(1); {
					case attempt == 1 && tt.refStatus != 0:
						checkBody(t, r.Body, map[string]string{"ref": "refs/tags/v0.1.11", "sha": commit})
						w.WriteHeader(tt.refStatus)
					case attempt == 2 && wantTag == "v0.1.12":
						checkBody(t, r.Body, map[string]string{"ref": "refs/tags/v0.1.12", "sha": commit})
						w.WriteHeader(http.StatusCreated)
					default:
						t.Errorf("unexpected tag reservation attempt %d", attempt)
						w.WriteHeader(http.StatusBadRequest)
					}
					fmt.Fprint(w, `{}`)
				case "GET /repos/example/repo/git/ref/tags/v0.1.11":
					if tt.existingSHA == "" {
						t.Error("looked up a tag without a reservation conflict")
					}
					fmt.Fprintf(w, `{"object":{"type":"commit","sha":%q}}`, tt.existingSHA)
				case "POST " + releasesPath:
					wantReserves := int32(1)
					if wantTag == "v0.1.12" {
						wantReserves = 2
					}
					if got := reserves.Load(); got != wantReserves {
						t.Errorf("reservation attempts before publishing = %d, want %d", got, wantReserves)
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
			err = createPatchRelease(t.Context(), client, "example", "repo", commit, tt.tipTags)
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
