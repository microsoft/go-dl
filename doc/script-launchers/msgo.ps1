# Copyright (c) Microsoft Corporation.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.

$ErrorActionPreference = 'Stop'

& "$PSScriptRoot/vendor/github.com/microsoft/go-dl/latest/msgo/ps1/msgo.ps1" @args
exit $LASTEXITCODE
