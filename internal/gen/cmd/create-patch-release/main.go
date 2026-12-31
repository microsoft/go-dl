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
// A maintainer must push the first stable tag manually. The command uses stable
// Git tags to choose the next patch version and the baseline for release notes.
// If the highest tag already points to the target, the command publishes its
// GitHub Release only if it is missing, without creating another tag.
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
	return createPatchRelease(ctx, client, owner, name, commit)
}

func git(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func createPatchRelease(ctx context.Context, client *github.Client, owner, repo, commit string) error {
	tags, err := git(ctx, "tag", "--list")
	if err != nil {
		return err
	}
	var highestTag, previousTag string
	// Use tags as the source of truth. Go resolves versions from tags,
	// including tags with no published release.
	for tag := range strings.Lines(tags) {
		tag = strings.TrimSuffix(tag, "\n")
		if !stableVersion(tag) {
			continue
		}
		if semver.Compare(tag, highestTag) > 0 {
			previousTag, highestTag = highestTag, tag
		} else if semver.Compare(tag, previousTag) > 0 {
			previousTag = tag
		}
	}
	if highestTag == "" {
		return errors.New("no stable Git tag found; push the initial stable tag manually")
	}
	nextTag := highestTag
	highestCommit, err := git(ctx, "rev-parse", "refs/tags/"+highestTag+"^{commit}")
	if err != nil {
		return err
	}
	// A higher tag placed on main by a maintainer supersedes an off-branch tag.
	if descends, err := isAncestor(ctx, highestCommit, commit); err != nil {
		return err
	} else if !descends {
		// The tagged commit is not an ancestor of the target. If the target is
		// an ancestor of the tagged commit, this run is stale and can be skipped.
		// Otherwise, the histories have diverged and a maintainer must intervene.
		if stale, err := isAncestor(ctx, commit, highestCommit); err != nil {
			return err
		} else if stale {
			log.Printf("Skipping %s: it predates stable tag %s.", commit, highestTag)
			return nil
		}
		return fmt.Errorf("stable tag %s (%s) has diverged from release commit %s; merge the tagged commit into main or publish a higher stable tag on main before dispatching again", highestTag, highestCommit, commit)
	}
	if highestCommit == commit {
		_, resp, err := client.Repositories.GetReleaseByTag(ctx, owner, repo, highestTag)
		if err == nil {
			log.Printf("Tag %s already has a GitHub Release.", highestTag)
			return nil
		}
		if resp == nil || resp.StatusCode != http.StatusNotFound {
			return fmt.Errorf("look up release for %s: %w", highestTag, err)
		}
		localRef, err := git(ctx, "rev-parse", "refs/tags/"+highestTag)
		if err != nil {
			return err
		}
		if err := verifyTag(ctx, client, owner, repo, highestTag, localRef); err != nil {
			return err
		}
	} else {
		previousTag = highestTag
		dot := strings.LastIndexByte(highestTag, '.')
		patch, err := strconv.ParseUint(highestTag[dot+1:], 10, 64)
		if err != nil {
			return fmt.Errorf("parse patch version in %s: %w", highestTag, err)
		}
		if patch == math.MaxUint64 {
			return fmt.Errorf("no higher patch number is available after %s", highestTag)
		}
		nextTag = highestTag[:dot+1] + strconv.FormatUint(patch+1, 10)
		if err := reserveTag(ctx, client, owner, repo, nextTag, commit); err != nil {
			return err
		}
	}

	// Generate notes separately to specify the previous version explicitly;
	// the create-release endpoint does not accept a previous tag.
	request := github.GenerateNotesRequest{
		TagName:         nextTag,
		TargetCommitish: &commit,
	}
	if previousTag != "" {
		request.PreviousTagName = &previousTag
	}
	notes, _, err := client.Repositories.GenerateReleaseNotes(ctx, owner, repo, request)
	if err != nil {
		return fmt.Errorf("generate release notes for %s: %w", nextTag, err)
	}
	log.Printf("Creating release %s for %s.", nextTag, commit)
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

// stableVersion reports whether tag is a canonical stable vMAJOR.MINOR.PATCH
// version for the root Go module. Its module path has no major-version suffix,
// so it uses v0 and v1; v2 and later require a suffix such as /v2.
func stableVersion(tag string) bool {
	major := semver.Major(tag)
	return (major == "v0" || major == "v1") && semver.Canonical(tag) == tag && semver.Prerelease(tag) == ""
}

func isAncestor(ctx context.Context, ancestor, descendant string) (bool, error) {
	_, err := git(ctx, "merge-base", "--is-ancestor", ancestor, descendant)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

// reserveTag creates the ref without overwriting an existing tag.
// GitHub ignores TargetCommitish when publishing a release for an existing tag.
func reserveTag(ctx context.Context, client *github.Client, owner, repo, tag, commit string) error {
	refName := "tags/" + tag
	_, resp, err := client.Git.CreateRef(ctx, owner, repo, github.CreateRef{
		Ref: "refs/" + refName,
		SHA: commit,
	})
	if err == nil {
		return nil
	}
	createErr := fmt.Errorf("reserve tag %s: %w", tag, err)
	if resp == nil || (resp.StatusCode != http.StatusConflict && resp.StatusCode != http.StatusUnprocessableEntity) {
		return createErr
	}

	if err := verifyTag(ctx, client, owner, repo, tag, commit); err != nil {
		return errors.Join(createErr, err)
	}
	log.Printf("Reusing existing tag %s at %s.", tag, commit)
	return nil
}

func verifyTag(ctx context.Context, client *github.Client, owner, repo, tag, sha string) error {
	ref, _, err := client.Git.GetRef(ctx, owner, repo, "tags/"+tag)
	if err != nil {
		return fmt.Errorf("verify existing tag %s: %w", tag, err)
	}
	if ref.GetObject().GetSHA() != sha {
		return fmt.Errorf("tag %s does not match expected object %s; start a fresh run to recheck remote tags", tag, sha)
	}
	return nil
}
