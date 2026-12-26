// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/release"
)

const token = "very-secret-token"

// fakeCatalogue is a local server that takes bundles as addins.oblikovati.org does.
type fakeCatalogue struct {
	server   *httptest.Server
	received []string // "name platform bytes"
	answer   func(w http.ResponseWriter, r *http.Request)
}

func newCatalogue(t *testing.T) *fakeCatalogue {
	t.Helper()
	c := &fakeCatalogue{answer: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) }}
	c.server = httptest.NewTLSServer(http.HandlerFunc(c.publish))
	t.Cleanup(c.server.Close)
	return c
}

func (c *fakeCatalogue) publish(w http.ResponseWriter, r *http.Request) {
	bundle, _, err := r.FormFile("bundle")
	if err != nil || r.Method != http.MethodPost || r.URL.Path != "/publish" || r.Header.Get("Authorization") != "Bearer "+token {
		http.Error(w, "a wrong request", http.StatusBadRequest)
		return
	}
	raw, _ := io.ReadAll(bundle)
	if len(raw) > 0 {
		c.received = append(c.received, r.FormValue("name")+" "+r.FormValue("platform"))
	}
	c.answer(w, r)
}

func (c *fakeCatalogue) settings() release.Catalogue {
	return release.Catalogue{URL: c.server.URL, Token: token, Client: c.server.Client(), Limit: 5 * time.Second}
}

func publicStage(t *testing.T) (*stage, string) {
	s := newStage(t)
	s.answer("gh api repos/"+own, `{"private":false}`)
	s.answer(headPath, "[]")
	return s, s.packages(t, platform.All()...)
}

func TestEachBundleGoesToTheCatalogue(t *testing.T) {
	s, dist := publicStage(t)
	c := newCatalogue(t)
	text, err := s.pipeline.Catalogue(context.Background(), c.settings(), dist)
	if err != nil || strings.Contains(text, token) {
		t.Fatalf("got %q, %v", text, err)
	}
	want := "com.oblikovati.flow linux-amd64, com.oblikovati.flow linux-arm64, com.oblikovati.flow darwin-arm64, com.oblikovati.flow darwin-amd64, com.oblikovati.flow windows-amd64, com.oblikovati.flow js-wasm"
	if got := strings.Join(c.received, ", "); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestWithoutATokenNothingIsSent(t *testing.T) {
	s, dist := publicStage(t)
	c := newCatalogue(t)
	settings := c.settings()
	settings.Token = ""
	text, err := s.pipeline.Catalogue(context.Background(), settings, dist)
	if err != nil || !strings.Contains(text, "ADDINS_PUBLISH_TOKEN") || len(c.received) > 0 {
		t.Errorf("got %q, %v and the bundles %q, want a notice only", text, err, c.received)
	}
}

func TestAPrivateRepositoryIsNotPublished(t *testing.T) {
	for _, answer := range []string{`{"private":true}`, `{}`} {
		s, dist := publicStage(t)
		s.answer("gh api repos/"+own, answer)
		c := newCatalogue(t)
		_, err := s.pipeline.Catalogue(context.Background(), c.settings(), dist)
		expectError(t, err, own, "GPL")
		if len(c.received) > 0 {
			t.Errorf("%s: got the bundles %q, want none", answer, c.received)
		}
	}
}

// One bundle that the server refuses must not stop the others, and a new attempt sends all.
func TestARefusalNamesThePlatformAndHidesTheToken(t *testing.T) {
	s, dist := publicStage(t)
	c := newCatalogue(t)
	c.answer = func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("platform") == "darwin-arm64" {
			http.Error(w, "no place for "+r.Header.Get("Authorization")+strings.Repeat("x", 5000), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}
	_, err := s.pipeline.Catalogue(context.Background(), c.settings(), dist)
	expectError(t, err, "darwin-arm64", "500", "no place for")
	if strings.Contains(err.Error(), token) || len(err.Error()) > 2000 || len(c.received) != 6 {
		t.Errorf("got %d bundles and an error of %d bytes: %v", len(c.received), len(err.Error()), err)
	}
}

func TestARedirectIsRefused(t *testing.T) {
	stranger := newCatalogue(t)
	for _, code := range []int{http.StatusFound, http.StatusTemporaryRedirect} {
		s, dist := publicStage(t)
		c := newCatalogue(t)
		c.answer = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, stranger.server.URL+"/publish", code)
		}
		_, err := s.pipeline.Catalogue(context.Background(), c.settings(), dist)
		expectError(t, err, "redirect")
	}
	if len(stranger.received) > 0 {
		t.Errorf("the other server got %q", stranger.received)
	}
}

// The hosts do not exist, so that a fault in the check cannot reach the real catalogue.
func TestTheCatalogueMustUseHTTPS(t *testing.T) {
	for _, address := range []string{"http://addins.invalid", "addins.invalid", "https://", "https://user:pw@addins.invalid", "ftp://addins.invalid", "https://%zz"} {
		s, dist := publicStage(t)
		_, err := s.pipeline.Catalogue(context.Background(), release.Catalogue{URL: address, Token: token, Client: http.DefaultClient}, dist)
		expectError(t, err, "ADDINS_PUBLISH_URL", "https://<host>")
		if strings.Contains(err.Error(), "pw") {
			t.Errorf("got the password of the address in %v", err)
		}
	}
}

func TestASilentCatalogueEndsAtTheLimit(t *testing.T) {
	s, dist := publicStage(t)
	c := newCatalogue(t)
	c.answer = func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	settings := c.settings()
	settings.Limit = 50 * time.Millisecond
	start := time.Now()
	_, err := s.pipeline.Catalogue(context.Background(), settings, dist)
	expectError(t, err, "linux-amd64")
	if time.Since(start) > 10*time.Second {
		t.Errorf("the task took %v", time.Since(start))
	}
}
