// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package main

/*
#include <stdlib.h>
#include "oblikovati_addin.h"

// Go cannot call a C function pointer, so C does it.
static int flow_host_call(ObkHostCall call, const char *method, const uint8_t *req, int req_len, uint8_t **resp, int *resp_len) {
	return call(method, req, req_len, resp, resp_len);
}

static void flow_host_free(ObkHostFree release, uint8_t *reply) { release(reply); }
*/
import "C"

import (
	"fmt"
	"math"
	"strings"
	"unsafe"
)

// hostFunctions are the two functions that the host gives at the activation. They stay valid
// until the end of the process, and each thread can call them.
type hostFunctions struct {
	call C.ObkHostCall
	free C.ObkHostFree
}

// Call implements client.Caller. It returns after the answer of the host.
func (h hostFunctions) Call(method string, req []byte) ([]byte, error) {
	if len(req) > math.MaxInt32 {
		return nil, fmt.Errorf("%s: request of %d bytes, expected at most %d", method, len(req), math.MaxInt32)
	}
	name := C.CString(method)
	defer C.free(unsafe.Pointer(name))
	var reply *C.uint8_t
	var length C.int
	//nolint:gocritic // the linter reads the code that cgo makes from the two addresses
	status := C.flow_host_call(h.call, name, (*C.uint8_t)(unsafe.SliceData(req)), C.int(len(req)), &reply, &length)
	return h.result(method, status, h.take(reply, length))
}

// take copies a reply and gives its memory back to the host.
func (h hostFunctions) take(reply *C.uint8_t, length C.int) []byte {
	if reply == nil {
		return nil
	}
	defer C.flow_host_free(h.free, reply)
	return C.GoBytes(unsafe.Pointer(reply), length)
}

func (h hostFunctions) result(method string, status C.int, reply []byte) ([]byte, error) {
	if status == C.OBK_OK {
		return reply, nil
	}
	if len(reply) == 0 {
		return nil, fmt.Errorf("%s: the host gave the status %d without a text, expected %d", method, status, C.OBK_OK)
	}
	// Some texts of the host name the method already.
	return nil, fmt.Errorf("%s: %s", method, strings.TrimPrefix(string(reply), method+": "))
}
