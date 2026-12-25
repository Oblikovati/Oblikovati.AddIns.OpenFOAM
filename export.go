// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package main

/*
#cgo CFLAGS: -I${SRCDIR}/include -DOBK_BUILDING_ADDIN
#include <stdlib.h>
#include "oblikovati_addin.h"
*/
import "C"

import (
	"os"
	"unsafe"

	"oblikovati.org/api"

	"oblikovati.org/flow/flow/session"
)

// This file has only the translation from C. The logic is in lifecycle.go, which the unit
// tests run without cgo. The header of the ABI comes from the API module (make header).

var (
	library = newAddIn(os.Stderr)

	// The host reads these two texts at any time, so nobody frees them.
	idText   = C.CString(session.AddInID)
	infoText = C.CString(manifestText)
)

// guarded runs the work of a function of the ABI. A panic must not reach the host, because it
// would end the desktop. The functions without a guard only give a constant or free memory.
func guarded(task string, work func()) C.int {
	if library.guard.Do(task, work) != nil {
		return C.OBK_ERR
	}
	return C.OBK_OK
}

// ObkAddInId names the add-in.
//
//export ObkAddInId
func ObkAddInId() *C.char { return idText }

// ObkAddInManifest gives the text of manifest.json.
//
//export ObkAddInManifest
func ObkAddInManifest() *C.char { return infoText }

// ObkAddInApiMajor is the first number of the API version of this build.
//
//export ObkAddInApiMajor
func ObkAddInApiMajor() C.int { return C.int(api.Major()) }

// ObkAddInApiMinor is the second number of the API version of this build.
//
//export ObkAddInApiMinor
func ObkAddInApiMinor() C.int { return C.int(api.Minor()) }

// ObkAddInActivate starts the session and returns at once.
//
//export ObkAddInActivate
func ObkAddInActivate(call C.ObkHostCall, free C.ObkHostFree) C.int {
	if call == nil || free == nil {
		return C.OBK_ERR
	}
	return guarded("activate", func() { library.activate(hostFunctions{call: call, free: free}) })
}

// ObkAddInDeactivate returns after the end of the session.
//
//export ObkAddInDeactivate
func ObkAddInDeactivate() C.int {
	return guarded("deactivate", library.deactivate)
}

// ObkAddInNotify copies the event, because its memory belongs to the host, and returns at once.
//
//export ObkAddInNotify
func ObkAddInNotify(event *C.uint8_t, length C.int) C.int {
	return guarded("notify", func() { library.notify(C.GoBytes(unsafe.Pointer(event), length)) })
}

// ObkAddInAutomation answers a different add-in. The text of an error is also a reply.
//
//export ObkAddInAutomation
func ObkAddInAutomation(method *C.char, req *C.uint8_t, reqLen C.int, resp **C.uint8_t, respLen *C.int) C.int {
	reply, err := library.reply("automation", func() ([]byte, error) {
		return library.automation(C.GoString(method), C.GoBytes(unsafe.Pointer(req), reqLen))
	})
	status := C.int(C.OBK_OK)
	if err != nil {
		reply, status = []byte(err.Error()), C.OBK_ERR
	}
	*resp, *respLen = nil, C.int(len(reply))
	if len(reply) > 0 {
		*resp = (*C.uint8_t)(C.CBytes(reply))
	}
	return status
}

// ObkFree frees a reply of ObkAddInAutomation.
//
//export ObkFree
func ObkFree(reply *C.uint8_t) { C.free(unsafe.Pointer(reply)) }

func main() {} // only the C functions are used
