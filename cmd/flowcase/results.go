// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// result is a value that standard output can have.
type result interface{ isResult() }

type errorResult struct {
	Error    string   `json:"error"`
	Runtimes []string `json:"runtimes,omitempty"` // the labels that exist
}

type findingsResult struct {
	Findings []study.Finding `json:"findings"`
}

type exportResult struct {
	Folder string `json:"folder"`
}

type runtimeResult struct {
	Label   string `json:"label"`
	Version int    `json:"version"`
	Tested  bool   `json:"tested"`
}

type runtimesResult struct {
	Runtimes []runtimeResult `json:"runtimes"`
}

// reportResult gives the report in the form of its fields.
type reportResult struct{ pipeline.Report }

func (errorResult) isResult()    {}
func (findingsResult) isResult() {}
func (exportResult) isResult()   {}
func (runtimesResult) isResult() {}
func (reportResult) isResult()   {}

// verdict is the end of a command: its exit code, its JSON, and the message of
// an error.
type verdict struct {
	code int
	body result
	err  error
}

func refused(code int, err error) verdict {
	return verdict{code: code, body: errorResult{Error: err.Error()}, err: err}
}
