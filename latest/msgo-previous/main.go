// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// The msgo-previous command runs the go command from Microsoft build of Go 1.26.12-1.
//
// To install, run:
//
//	$ go install github.com/microsoft/go-dl/latest/msgo-previous@latest
//	$ msgo-previous download
//
// And then use the msgo-previous command as if it were your normal go
// command.
//
// See the release notes at https://github.com/microsoft/go/releases/tag/v1.26.12-1.
//
// File bugs at https://github.com/microsoft/go/issues/new.
package main

import (
	"runtime"

	"github.com/microsoft/go-dl/internal/version"
)

func main() {
	version.RunMicrosoft("msgo-previous", "msgo1.26.12-1", microsoftArchive())
}

func microsoftArchive() version.MicrosoftArchive {
	switch {
	case runtime.GOOS == "darwin" && runtime.GOARCH == "amd64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/123b8de5-5c22-413b-bc38-d1bd087fec22/2480179565499ff6b347ca18ec19ce09/go1.26.12-20261208.2.darwin-amd64.tar.gz", SHA256: "ebc5283bfbf0ea008052fdb313db8e7d87997499114cfb2daa12f22f6a0fd242"}
	case runtime.GOOS == "darwin" && runtime.GOARCH == "arm64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/123b8de5-5c22-413b-bc38-d1bd087fec22/5442cbb715416ea67bc6f79958e96f34/go1.26.12-20261208.2.darwin-arm64.tar.gz", SHA256: "7fe5f64bf7dd94a188146f0b540e92abc48427067f16627bbe9bee986882a378"}
	case runtime.GOOS == "linux" && runtime.GOARCH == "amd64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/123b8de5-5c22-413b-bc38-d1bd087fec22/e7d6c7daa9bb0c739fe7216a6ef1c9b2/go1.26.12-20261208.2.linux-amd64.tar.gz", SHA256: "adf6cdb21ae0273a2a43ea1dc292506b671f8c60ec632db56c769089604e2306"}
	case runtime.GOOS == "linux" && runtime.GOARCH == "arm":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/123b8de5-5c22-413b-bc38-d1bd087fec22/7061e365606e2dc4b54f6410a9d3b7d0/go1.26.12-20261208.2.linux-armv6l.tar.gz", SHA256: "eab09df31e6066fcfb3459317a0322377eefad89aca265dffc0067b02cd0b8ce"}
	case runtime.GOOS == "linux" && runtime.GOARCH == "arm64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/123b8de5-5c22-413b-bc38-d1bd087fec22/bda61f7c371b39ca2c6aff7d70697eb0/go1.26.12-20261208.2.linux-arm64.tar.gz", SHA256: "22978dc39c656a9a7ebc7f9b4c16229aab5c935c5432f97cd25b5dac5c30720e"}
	case runtime.GOOS == "windows" && runtime.GOARCH == "amd64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/123b8de5-5c22-413b-bc38-d1bd087fec22/d6cab4d379b1edd8277be9f0cf212705/go1.26.12-20261208.2.windows-amd64.zip", SHA256: "83ebff0fd856ed09c20cea88edc2cc199dcbac4dddcd8a2d2f8608530f1daa51"}
	case runtime.GOOS == "windows" && runtime.GOARCH == "arm64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/123b8de5-5c22-413b-bc38-d1bd087fec22/9f196c8048019b344394acc3809cdc41/go1.26.12-20261208.2.windows-arm64.zip", SHA256: "d8aa0359b8b546caa0497dc861832b5d4c20ae6e0a76da059df0784c1c4082f3"}
	default:
		return version.MicrosoftArchive{}
	}
}
