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
// would end the desktop. Each function for the host works only in it, and a test of the package
// boundary finds one that does not.
func guarded(task string, work func()) C.int {
	if library.guard.Do(task, work) != nil {
		return C.OBK_ERR
	}
	return C.OBK_OK
}

// ObkAddInId names the add-in.
//
//	const char *id = ObkAddInId(); // "com.oblikovati.flow"
//
//export ObkAddInId
func ObkAddInId() (id *C.char) {
	guarded("id", func() { id = idText })
	return id
}

// ObkAddInManifest gives the text of manifest.json.
//
//	const char *json = ObkAddInManifest();
//
//export ObkAddInManifest
func ObkAddInManifest() (manifest *C.char) {
	guarded("manifest", func() { manifest = infoText })
	return manifest
}

// ObkAddInApiMajor is the first number of the API version of this build.
//
//	if (ObkAddInApiMajor() != host_major) return; // not compatible
//
//export ObkAddInApiMajor
func ObkAddInApiMajor() (major C.int) {
	guarded("API major version", func() { major = C.int(api.Major()) })
	return major
}

// ObkAddInApiMinor is the second number of the API version of this build.
//
//	if (ObkAddInApiMinor() > host_minor) return; // it needs a newer host
//
//export ObkAddInApiMinor
func ObkAddInApiMinor() (minor C.int) {
	guarded("API minor version", func() { minor = C.int(api.Minor()) })
	return minor
}

// ObkAddInActivate starts the session and returns at once.
//
//	int status = ObkAddInActivate(host_call, host_free);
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
//	int status = ObkAddInDeactivate(); // waits, at most some minutes
//
//export ObkAddInDeactivate
func ObkAddInDeactivate() C.int {
	return guarded("deactivate", library.deactivate)
}

// ObkAddInNotify copies the event, because its memory belongs to the host, and returns at once.
//
//	int status = ObkAddInNotify(event, length);
//
//export ObkAddInNotify
func ObkAddInNotify(event *C.uint8_t, length C.int) C.int {
	return guarded("notify", func() { library.notify(bytesOf(event, length)) })
}

// ObkAddInAutomation answers a different add-in. The text of an error is also a reply. Without a
// place for the reply, the method does not run.
//
//	int status = ObkAddInAutomation("automation.describe", NULL, 0, &reply, &length);
//
//export ObkAddInAutomation
func ObkAddInAutomation(method *C.char, req *C.uint8_t, reqLen C.int, resp **C.uint8_t, respLen *C.int) (status C.int) {
	if resp == nil || respLen == nil {
		return C.OBK_ERR
	}
	status = C.OBK_ERR
	guarded("the reply of the automation", func() {
		*resp, *respLen = nil, 0
		reply, err := library.reply("automation", func() ([]byte, error) {
			return library.automation(C.GoString(method), bytesOf(req, reqLen))
		})
		if err != nil {
			reply = []byte(err.Error())
		}
		*resp, *respLen = ownedByHost(reply), C.int(len(reply))
		if err == nil {
			status = C.OBK_OK
		}
	})
	return status
}

// bytesOf copies memory of the host. A length without memory has no bytes: a read at the address
// nil would be a fault.
func bytesOf(memory *C.uint8_t, length C.int) []byte {
	if memory == nil || length <= 0 {
		return nil
	}
	return C.GoBytes(unsafe.Pointer(memory), length)
}

// ownedByHost copies a reply to memory that the host gives back to ObkFree.
func ownedByHost(reply []byte) *C.uint8_t {
	if len(reply) == 0 {
		return nil
	}
	return (*C.uint8_t)(C.CBytes(reply))
}

// ObkFree frees a reply of ObkAddInAutomation.
//
//	ObkFree(reply);
//
//export ObkFree
func ObkFree(reply *C.uint8_t) {
	guarded("free", func() { C.free(unsafe.Pointer(reply)) })
}

func main() {} // only the C functions are used
