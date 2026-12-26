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

// planeResult has the values of a section. The pressure is that of the study, with
// its reference pressure.
type planeResult struct {
	Name           string  `json:"name"`
	File           string  `json:"file"`
	AreaM2         float64 `json:"areaM2"`
	MeanPressurePa float64 `json:"meanPressurePa"` // area mean
	MeanSpeedMS    float64 `json:"meanSpeedMS"`    // area mean
	MaxSpeedMS     float64 `json:"maxSpeedMS"`
}

type streamlineResult struct {
	Name     string  `json:"name"`
	File     string  `json:"file"`
	Lines    int     `json:"lines"` // with a length
	LongestM float64 `json:"longestM"`
}

type forcePartsResult struct {
	ForceN   [3]float64 `json:"forceN"`
	MomentNM [3]float64 `json:"momentNM"`
}

type forceResult struct {
	Name     string           `json:"name"`
	Total    forcePartsResult `json:"total"`
	Pressure forcePartsResult `json:"pressure"`
	Viscous  forcePartsResult `json:"viscous"`
}

// sampleResult has the outcome of the solve. The files are relative to the case folder.
type sampleResult struct {
	CaseFolder  string             `json:"caseFolder"`
	Outcome     pipeline.Outcome   `json:"outcome"`
	Planes      []planeResult      `json:"planes"`
	Streamlines []streamlineResult `json:"streamlines"`
	Forces      []forceResult      `json:"forces"`
	Warnings    []string           `json:"warnings"` // lines that can be cut
}

func (errorResult) isResult()    {}
func (findingsResult) isResult() {}
func (exportResult) isResult()   {}
func (runtimesResult) isResult() {}
func (reportResult) isResult()   {}
func (sampleResult) isResult()   {}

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
