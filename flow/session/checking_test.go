// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// lateHost has its answers to a method ready, but they come only after the gate is open. Each
// answer thus can be older than the part.
type lateHost struct {
	client.Caller
	method string
	gate   chan struct{}
}

func (h lateHost) Call(method string, req []byte) ([]byte, error) {
	raw, err := h.Caller.Call(method, req)
	if method == h.method {
		<-h.gate
	}
	return raw, err
}

// countingHost finds the largest number of calls about bodies that go on at the same time.
type countingHost struct {
	client.Caller
	mu        *sync.Mutex
	now, most *int
}

func (h countingHost) Call(method string, req []byte) ([]byte, error) {
	if strings.HasPrefix(method, "body.") {
		h.add(1)
		defer h.add(-1)
		time.Sleep(time.Millisecond)
	}
	return h.Caller.Call(method, req)
}

func (h countingHost) add(calls int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.now += calls
	*h.most = max(*h.most, *h.now)
}

// twoSolved stores two studies with a result for the part as it is in the desk.
func (b bench) twoSolved() {
	b.Helper()
	b.store(encoded(b.T, freshRun(b.T, b.desk, pipeEntry()), freshRun(b.T, b.desk, named(pipeEntry(), "S2", "Second"))))
}

func (b bench) expectBadges(first, second string) {
	b.Helper()
	b.expectBadge(pipeRow, first)
	b.expectBadge(otherRow, second)
}

func TestChangedPartMakesEachStudyStale(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.twoSolved()
		b.command("Flow.Open")
		b.expectBadges("Complete", "Complete")
		before := b.readings()
		b.desk.ReplaceGeometry(1, widerPipe())
		b.flow.Settle()
		b.expectBadges("Checking", "Checking") // nobody knows the new part yet
		if got := b.readings() - before; got != 0 {
			t.Errorf("got %d readings before the end of the pause, want none", got)
		}
		b.pause(time.Second)
		b.expectBadges("Stale", "Stale")
		if got := b.readings() - before; got != 2 {
			t.Errorf("got %d readings after the change, want one for each study", got)
		}
		b.expectQuietLog()
	})
}

// The document was changed on a different computer, or without Flow.
func TestOpenWithAChangedPart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, gate := deskWithAPart(), make(chan struct{})
		b := startThrough(t, desk, lateHost{desk, wire.MethodBodyRangeBox, gate})
		b.twoSolved()
		desk.ReplaceGeometry(1, widerPipe())
		b.openAndWait()
		b.expectBadges("Checking", "Checking")
		if row, _ := b.row(pipeRow); row.Status == types.BrowserStatusValid {
			t.Errorf("got the status %q before the first reading, want one that is not valid", row.Status)
		}
		if outcome := b.control("outcome"); outcome.Title != "Complete, Checking" || outcome.CalloutSeverity != types.CalloutInfo {
			t.Errorf("got the callout %+v, want a neutral one with both words", outcome)
		}
		close(gate)
		b.rest()
		b.expectBadges("Stale", "Stale")
		b.expectQuietLog()
	})
}

// openAndWait does not wait for the end of the work, because the host keeps an answer.
func (b bench) openAndWait() {
	b.Helper()
	if _, err := b.host.Commands().Execute("Flow.Open"); err != nil {
		b.Fatal(err)
	}
	synctest.Wait()
}

func (b bench) rest() {
	synctest.Wait()
	b.flow.Settle()
	synctest.Wait()
}

// A reading that failed says nothing about the part, and the next study gets its own.
func TestFailedReadingLeavesTheResultUnknown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.twoSolved()
		b.command("Flow.Open")
		b.desk.ReplaceGeometry(1, widerPipe())
		b.desk.FailNext(wire.MethodBodyRangeBox, "no answer")
		b.pause(time.Second)
		b.expectStatus("no answer")
		b.expectBadges("Not checked", "Stale")
		if outcome := b.control("outcome"); outcome.Title != "Complete, Not checked" || !strings.Contains(outcome.Text, "not known") {
			t.Errorf("got the callout %+v, want one that says that it is not known", outcome)
		}
		b.desk.Recolor(1)
		b.pause(time.Second)
		b.expectBadges("Stale", "Stale")
	})
}

// The list of the bodies comes before the readings. Without it, the studies must not wait for ever.
func TestFailedListOfBodiesDoesNotStopTheReadings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.twoSolved()
		b.command("Flow.Open")
		b.desk.ReplaceGeometry(1, widerPipe())
		b.flow.Settle()
		b.desk.FailNext(wire.MethodBodyList, "no answer")
		b.pause(time.Second)
		b.expectStatus("no answer")
		b.expectBadges("Stale", "Stale")
	})
}

// The answer of the host is for the part before the change, to which the result belongs.
func TestReadingFromBeforeAChangeIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, gate := deskWithAPart(), make(chan struct{})
		b := startThrough(t, desk, lateHost{desk, wire.MethodBodyCalculateFacets, gate})
		b.twoSolved()
		b.openAndWait()
		desk.ReplaceGeometry(1, widerPipe())
		synctest.Wait()
		close(gate)
		b.rest()
		b.expectBadges("Checking", "Checking")
		b.pause(time.Second)
		b.expectBadges("Stale", "Stale")
		b.expectQuietLog()
	})
}

func TestStudyThatGoesDuringTheReadings(t *testing.T) {
	for name, end := range map[string]func(b bench){
		"delete": func(b bench) {
			b.desk.SelectNode("flow.tree", otherRow)
			b.flow.Notify([]byte(`{"type":"command.started","command":"Flow.DeleteStudy"}`))
			synctest.Wait()
			b.desk.AnswerPrompt("flow.delete/1/S2", "Delete")
		},
		"close": func(b bench) { b.desk.CloseDocument(1) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk, gate := deskWithAPart(), make(chan struct{})
				b := startThrough(t, desk, lateHost{desk, wire.MethodBodyRangeBox, gate})
				b.twoSolved()
				b.openAndWait()
				end(b)
				synctest.Wait()
				close(gate)
				b.rest()
				b.pause(time.Second)
				if _, open := desk.Pane("flow.tree"); open {
					b.expectBadge(pipeRow, "Complete")
				}
				b.expectQuietLog()
			})
		})
	}
}

// Each reading makes work for the window of the host.
func TestStudyWithoutARunIsNotRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.store(encoded(t, freshRun(t, b.desk, pipeEntry()), named(pipeEntry(), "S2", "Second"), named(pipeEntry(), "S3", "Third")))
		before := b.readings()
		b.command("Flow.Open")
		b.pause(time.Minute)
		if got := b.readings() - before; got != 1 {
			t.Errorf("got %d readings, want only that of the study with a run", got)
		}
		b.expectBadge(otherRow, "Ready")
		b.expectQuietLog()
	})
}

func TestReadingsComeOneAfterTheOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, now, most := deskWithAPart(), 0, 0
		b := startThrough(t, desk, countingHost{desk, &sync.Mutex{}, &now, &most})
		b.twoSolved()
		b.command("Flow.Open")
		b.desk.SelectNode("flow.tree", otherRow) // during the readings
		b.pause(time.Second)
		b.expectBadges("Complete", "Complete")
		if most != 1 {
			t.Errorf("got %d calls about bodies at the same time, want 1", most)
		}
	})
}

// treeHost keeps the badges of the two studies from each tree that Flow shows.
type treeHost struct {
	client.Caller
	mu     *sync.Mutex
	badges *[]string
}

func (h treeHost) Call(method string, req []byte) ([]byte, error) {
	var shown wire.SetBrowserPaneArgs
	if method == wire.MethodBrowserSetPane && json.Unmarshal(req, &shown) == nil {
		h.note(shown.Pane)
	}
	return h.Caller.Call(method, req)
}

func (h treeHost) note(pane wire.BrowserPaneSpec) {
	var badges []string
	for _, row := range pane.Nodes[0].Children {
		if row.ID == pipeRow || row.ID == otherRow {
			badges = append(badges, row.BadgeText)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.badges = append(*h.badges, strings.Join(badges, " and "))
}

// The user looks at the selected study, so its answer comes first.
func TestSelectedStudyIsReadFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, badges := deskWithAPart(), []string{}
		b := startThrough(t, desk, treeHost{desk, &sync.Mutex{}, &badges})
		b.twoSolved()
		b.command("Flow.Open")
		b.desk.SelectNode("flow.tree", otherRow)
		b.desk.ReplaceGeometry(1, widerPipe())
		b.pause(time.Second)
		b.expectBadges("Stale", "Stale")
		if !slices.Contains(badges, "Checking and Stale") || slices.Contains(badges, "Stale and Checking") {
			t.Errorf("got the badges %q, want the selected second study before the first one", badges)
		}
	})
}
