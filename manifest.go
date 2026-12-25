// SPDX-License-Identifier: GPL-3.0-or-later

package main

import _ "embed" // for the text of manifest.json

// manifestText is what the host reads about the add-in. The file is the only source.
//
//go:embed manifest.json
var manifestText string
