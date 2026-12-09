// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// The msgo1.27.5-1 command runs the go command from Microsoft build of Go 1.27.5-1.
//
// To install, run:
//
//	$ go install github.com/microsoft/go-dl/static/msgo1.27.5-1@latest
//	$ msgo1.27.5-1 download
//
// And then use the msgo1.27.5-1 command as if it were your normal go
// command.
//
// See the release notes at https://github.com/microsoft/go/releases/tag/v1.27.5-1.
//
// File bugs at https://github.com/microsoft/go/issues/new.
package main

import (
	"runtime"

	"github.com/microsoft/go-dl/internal/version"
)

func main() {
	version.RunMicrosoft("msgo1.27.5-1", "msgo1.27.5-1", microsoftArchive())
}

func microsoftArchive() version.MicrosoftArchive {
	switch {
	case runtime.GOOS == "darwin" && runtime.GOARCH == "amd64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/971fdf43-2559-46d0-a95a-0934e911eaf2/1da74d17a50d300911cb3387f27be157/go1.27.5-20261208.1.darwin-amd64.tar.gz", SHA256: "22ad4acf60cbf400997e038072f821dbf0e7dbb2009554c4c5c623030f9233cf"}
	case runtime.GOOS == "darwin" && runtime.GOARCH == "arm64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/971fdf43-2559-46d0-a95a-0934e911eaf2/0e25ba928fd6de13edc93b8ae815ec0d/go1.27.5-20261208.1.darwin-arm64.tar.gz", SHA256: "2cc524a1b34ed30697c2b7aba0738034965c2f0793546e523e8167f0508dda29"}
	case runtime.GOOS == "linux" && runtime.GOARCH == "amd64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/971fdf43-2559-46d0-a95a-0934e911eaf2/1091eb85a2b65c3e12351da75ff1b9cf/go1.27.5-20261208.1.linux-amd64.tar.gz", SHA256: "189cf0e2b974c60675c9a6922d67fd960886c17170991289f953abbb9fd20c14"}
	case runtime.GOOS == "linux" && runtime.GOARCH == "arm":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/971fdf43-2559-46d0-a95a-0934e911eaf2/a9d0409017ac8a27cfe97bebf2f95d17/go1.27.5-20261208.1.linux-armv6l.tar.gz", SHA256: "075c5ac5aafb56fd84767bf8c3a0a2fc669f93070f3e673037abced04c1e1147"}
	case runtime.GOOS == "linux" && runtime.GOARCH == "arm64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/971fdf43-2559-46d0-a95a-0934e911eaf2/8fcfb060ba914b0d1d64d855a98b3fef/go1.27.5-20261208.1.linux-arm64.tar.gz", SHA256: "42a6032381c0c0cbe083016fb1a8f05f0813bf2b4cbb546d73817301d7887701"}
	case runtime.GOOS == "windows" && runtime.GOARCH == "amd64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/971fdf43-2559-46d0-a95a-0934e911eaf2/4d387c98571f022133c03a7987ab988f/go1.27.5-20261208.1.windows-amd64.zip", SHA256: "2cca236d1a76520af9558f9876f1cefe8a38c122b175c1f96221eb1cec43e4c5"}
	case runtime.GOOS == "windows" && runtime.GOARCH == "arm64":
		return version.MicrosoftArchive{URL: "https://download.visualstudio.microsoft.com/download/pr/971fdf43-2559-46d0-a95a-0934e911eaf2/8bdb44702b4d6133f8cffec47c660d30/go1.27.5-20261208.1.windows-arm64.zip", SHA256: "106c9cb7a9b1b2ca184fa1b7692ac8dfad20a4b5d5fe93c159aa55b18ab0ef37"}
	default:
		return version.MicrosoftArchive{}
	}
}
