// SPDX-License-Identifier: GPL-3.0-or-later

package hostlink_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/hosttest"
)

func expectBook(t *testing.T, l hostlink.Link, document uint64, want string, wantFound bool) {
	t.Helper()
	raw, found, err := l.LoadBook(document)
	if err != nil || raw != want || found != wantFound {
		t.Errorf("got the book %q, %v, and the error %v, want %q and %v", raw, found, err, want, wantFound)
	}
}

func TestBookSurvivesInTheRecord(t *testing.T) {
	desk := hosttest.NewDesk()
	part, other := desk.AddPart("Pipe", pipeWithAxes()), desk.AddPart("Elbow", pipeWithAxes())
	l := hostlink.New(desk)
	stranger := types.DocumentInterestRecord{ClientID: "com.x.other", Name: hostlink.InterestName, InterestType: types.Interested, ClientData: "theirs"}
	sibling := types.DocumentInterestRecord{ClientID: hostlink.InterestClient, Name: "view", InterestType: types.Interested, ClientData: "ours"}
	for _, record := range []types.DocumentInterestRecord{stranger, sibling} {
		if _, err := l.Client().Documents().AddInterest(part, record); err != nil {
			t.Fatal(err)
		}
	}
	expectBook(t, l, part, "", false)
	for _, book := range []string{`{"format":1}`, `{"format":1,"entries":[]}`} {
		if err := l.SaveBook(part, book); err != nil {
			t.Fatal(err)
		}
		expectBook(t, l, part, book, true)
	}
	expectBook(t, l, other, "", false)
	kept, err := l.Client().Documents().Interests(part)
	want := types.DocumentInterestRecord{ClientID: "com.oblikovati.flow", Name: "studies", InterestType: 68866, DataVersion: 1, ClientData: `{"format":1,"entries":[]}`}
	if err != nil || !slices.Equal(kept.Interests, []types.DocumentInterestRecord{stranger, sibling, want}) {
		t.Errorf("got the records %+v and the error %v, want the two others and %+v", kept.Interests, err, want)
	}
}

func TestLoadBookRefusesTwoRecords(t *testing.T) {
	const record = `{"clientId":"com.oblikovati.flow","name":"studies","interestType":68866,"clientData":"x"}`
	host := cannedHost{hosttest.NewDesk(), map[string]string{
		wire.MethodDocumentsListInterests: `{"interests":[` + record + "," + record + "]}",
	}}
	_, found, err := hostlink.New(host).LoadBook(7)
	if found || err == nil || !strings.Contains(err.Error(), "document 7 has 2 records") {
		t.Errorf("got %v and the error %v, want an error with the number 2", found, err)
	}
}

func TestBookErrorsNameTheDocument(t *testing.T) {
	l := hostlink.New(hosttest.NewDesk())
	if _, _, err := l.LoadBook(9); err == nil || !strings.Contains(err.Error(), "document 9") {
		t.Errorf("load: got the error %v, want the document 9", err)
	}
	if err := l.SaveBook(9, "{}"); err == nil || !strings.Contains(err.Error(), "document 9") {
		t.Errorf("save: got the error %v, want the document 9", err)
	}
}
