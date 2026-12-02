#!/bin/sh
# Copyright (c) Microsoft Corporation.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
exec sh "$root/vendor/github.com/microsoft/go-dl/latest/msgo/sh/msgo.sh" "$@"
