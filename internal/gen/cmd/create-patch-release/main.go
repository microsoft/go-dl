// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command create-patch-release tags and publishes the next patch release for the
// checked-out commit. The create-patch-release workflow checks out the commit
// that triggered the run, with tags, before invoking the command from internal/gen:
//
//	go run ./cmd/create-patch-release
//
// GITHUB_REPOSITORY must name the checked-out repository as owner/repo.
// GH_TOKEN must grant write access to its contents.
//
// A maintainer must publish the first stable release manually. Subsequent
// releases bump the highest published stable vMAJOR.MINOR.PATCH version and
// generate notes against that version. An existing patch tag is reused only
// if it points directly to the checked-out commit; otherwise the command tries
// the next patch number. A commit is skipped if it already has a stable release
// or does not descend from the highest published stable tag.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/google/go-github/v92/github"
	"github.com/microsoft/go-infra/githubutil"
	"golang.org/x/mod/semver"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	repo := os.Getenv("GITHUB_REPOSITORY")
	owner, name, err := githubutil.ParseRepoFlag(&repo)
	if err != nil {
		return fmt.Errorf("GITHUB_REPOSITORY: %w", err)
	}
	client, err := githubutil.NewClient(ctx, os.Getenv("GH_TOKEN"))
	if err != nil {
		return fmt.Errorf("GH_TOKEN: %w", err)
	}

	// Use the checked-out SHA for both the tag lookup and the release target
	// so a push that moves main during this run cannot change the target.
	commit, err := git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	tags, err := git(ctx, "tag", "--points-at", commit)
	if err != nil {
		return err
	}
	return createPatchRelease(ctx, client, owner, name, commit, strings.Split(tags, "\n"))
}

func git(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func createPatchRelease(ctx context.Context, client *github.Client, owner, repo, commit string, tipTags []string) error {
	var latestTag, tipRelease string
	if err := githubutil.FetchEachPage(func(opts github.ListOptions) (*github.Response, error) {
		opts.PerPage = 100
		releases, resp, err := client.Repositories.ListReleases(ctx, owner, repo, &opts)
		if err != nil {
			return resp, err
		}
		for _, release := range releases {
			tag := release.GetTagName()
			// Canonicalization rejects shorthand versions and build metadata;
			// check prerelease suffixes even if GitHub marks the release stable.
			if release.GetDraft() || release.GetPrerelease() || !semver.IsValid(tag) || semver.Canonical(tag) != tag || semver.Prerelease(tag) != "" {
				continue
			}
			if slices.Contains(tipTags, tag) {
				tipRelease = tag
			}
			if semver.Compare(tag, latestTag) > 0 {
				latestTag = tag
			}
		}
		return resp, nil
	}); err != nil {
		return fmt.Errorf("list releases: %w", err)
	}
	if latestTag == "" {
		return errors.New("no published stable release found; create the initial release manually")
	}
	if tipRelease != "" {
		log.Printf("Commit %s already has stable release %s.", commit, tipRelease)
		return nil
	}
	if _, err := git(ctx, "merge-base", "--is-ancestor", "refs/tags/"+latestTag, commit); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			log.Printf("Skipping %s: it does not descend from stable release %s.", commit, latestTag)
			return nil
		}
		return fmt.Errorf("check ancestry of %s against %s: %w", commit, latestTag, err)
	}

	dot := strings.LastIndexByte(latestTag, '.')
	patch, err := strconv.ParseUint(latestTag[dot+1:], 10, 64)
	if err != nil {
		return fmt.Errorf("parse patch version in %s: %w", latestTag, err)
	}
	var nextTag string
	for {
		if patch == math.MaxUint64 {
			return fmt.Errorf("no higher patch number is available after %s", latestTag)
		}
		patch++
		nextTag = latestTag[:dot+1] + strconv.FormatUint(patch, 10)
		reserved, err := reserveTag(ctx, client, owner, repo, nextTag, commit)
		if err != nil {
			return err
		}
		if reserved {
			break
		}
		log.Printf("Skipping tag %s: it already exists and does not point directly to %s.", nextTag, commit)
	}

	// Generate notes separately to specify the previous version explicitly;
	// the create-release endpoint does not accept a previous tag.
	notes, _, err := client.Repositories.GenerateReleaseNotes(ctx, owner, repo, github.GenerateNotesRequest{
		TagName:         nextTag,
		TargetCommitish: &commit,
		PreviousTagName: &latestTag,
	})
	if err != nil {
		return fmt.Errorf("generate release notes for %s: %w", nextTag, err)
	}
	log.Printf("Creating release %s for %s (previous release: %s).", nextTag, commit, latestTag)
	release, _, err := client.Repositories.CreateRelease(ctx, owner, repo, github.CreateReleaseRequest{
		TagName:         nextTag,
		TargetCommitish: &commit,
		Name:            &nextTag,
		Body:            new(notes.GetBody()),
	})
	if err != nil {
		return fmt.Errorf("create release %s: %w", nextTag, err)
	}
	log.Printf("Created release: %s", release.GetHTMLURL())
	return nil
}

// reserveTag creates the ref without overwriting an existing tag. It returns
// false without error if another commit or an annotated tag occupies the ref.
// GitHub ignores TargetCommitish when publishing a release for an existing tag.
func reserveTag(ctx context.Context, client *github.Client, owner, repo, tag, commit string) (bool, error) {
	refName := "tags/" + tag
	_, resp, err := client.Git.CreateRef(ctx, owner, repo, github.CreateRef{
		Ref: "refs/" + refName,
		SHA: commit,
	})
	if err == nil {
		return true, nil
	}
	createErr := fmt.Errorf("reserve tag %s: %w", tag, err)
	if resp == nil || (resp.StatusCode != http.StatusConflict && resp.StatusCode != http.StatusUnprocessableEntity) {
		return false, createErr
	}

	ref, _, err := client.Git.GetRef(ctx, owner, repo, refName)
	if err != nil {
		return false, errors.Join(createErr, fmt.Errorf("verify existing tag %s: %w", tag, err))
	}
	object := ref.GetObject()
	if object.GetType() != "commit" || object.GetSHA() != commit {
		return false, nil
	}
	// A run may have created the tag but failed to publish the release.
	log.Printf("Reusing existing tag %s at %s.", tag, commit)
	return true, nil
}
