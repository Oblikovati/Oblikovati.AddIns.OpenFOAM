// SPDX-License-Identifier: GPL-3.0-or-later

//go:build js && wasm

package main

import (
	"os"

	"oblikovati.org/api/wasmaddin"
)

func main() { wasmaddin.Serve(browserAddIn{newAddIn(os.Stderr)}) }
