// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/platform"
)

// DefaultCatalogue is the public list of add-ins of Oblikovati.
const DefaultCatalogue = "https://addins.oblikovati.org"

// reasonLimit is the part of an answer of the catalogue that an error repeats.
const reasonLimit = 300

// Catalogue is where the bundles go. The token is secret: no text of this package has it.
type Catalogue struct {
	URL    string
	Token  string
	Client *http.Client
	Limit  time.Duration // for one bundle
}

// Catalogue sends the bundle of each platform. Without a token it sends nothing, and this is no
// error, because the release is complete without the catalogue.
//
//	text, err := p.Catalogue(ctx, settings, "dist")
func (p Pipeline) Catalogue(ctx context.Context, to Catalogue, dist string) (string, error) {
	if to.Token == "" {
		return "ADDINS_PUBLISH_TOKEN is empty: nothing was sent to the catalogue", nil
	}
	address, err := to.address()
	if err != nil {
		return "", err
	}
	if err := p.checkPublic(ctx); err != nil {
		return "", err
	}
	if err := p.checkPackages(ctx, dist, platform.All()); err != nil {
		return "", err
	}
	m, err := p.manifest()
	if err != nil {
		return "", err
	}
	return to.sendAll(ctx, address, m.ID, dist)
}

// upload is one bundle on its way to the catalogue.
type upload struct {
	address string
	name    string // the ID of the add-in
	target  platform.Platform
	dist    string // the folder with the bundles
}

// sendAll tries each platform: one refused bundle must not keep the others from their users.
func (c Catalogue) sendAll(ctx context.Context, address, name, dist string) (string, error) {
	var faults []error
	for _, target := range platform.All() {
		if err := c.send(ctx, upload{address, name, target, dist}); err != nil {
			faults = append(faults, fmt.Errorf("bundle of %s: %w", target.Name, err))
		}
	}
	return fmt.Sprintf("%d of %d bundles are in the catalogue %s", len(platform.All())-len(faults), len(platform.All()), address), errors.Join(faults...)
}

// address is where a bundle goes. The error has no user name and no password of the setting.
func (c Catalogue) address() (string, error) {
	parsed, err := url.Parse(c.URL)
	if err != nil {
		return "", errors.New("ADDINS_PUBLISH_URL is no address, expected https://<host>")
	}
	if parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("ADDINS_PUBLISH_URL has the scheme %q and the host %q, expected https://<host> without a user name", parsed.Scheme, parsed.Host)
	}
	return parsed.JoinPath("publish").String(), nil
}

// checkPublic refuses to offer a program with the GPL to persons who cannot read its source.
func (p Pipeline) checkPublic(ctx context.Context) error {
	repository, err := p.repository()
	if err != nil {
		return err
	}
	var answer struct {
		Private *bool `json:"private"`
	}
	address := "repos/" + repository
	raw, err := p.ask(ctx, address)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return notTheAnswer(address, err)
	}
	if answer.Private == nil || *answer.Private {
		return fmt.Errorf("the repository %s is not public, expected a public one: the GPL gives each user a right to the source", repository)
	}
	return nil
}

func (c Catalogue) send(ctx context.Context, u upload) error {
	ctx, cancel := context.WithTimeout(ctx, c.Limit)
	defer cancel()
	request, err := u.request(ctx)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.Token)
	client := *c.Client
	client.CheckRedirect = refuseRedirect
	answer, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode == http.StatusCreated {
		return nil
	}
	return fmt.Errorf("the catalogue answered %s: %q, expected 201 Created", answer.Status, c.reason(answer.Body))
}

func refuseRedirect(next *http.Request, _ []*http.Request) error {
	return fmt.Errorf("a redirect to the host %q, expected none: a different server must not get the token", next.URL.Host)
}

// reason is the start of an answer. The server could repeat the token in it.
func (c Catalogue) reason(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, 16*reasonLimit))
	text := strings.ReplaceAll(string(raw), c.Token, "[token]")
	return strings.ToValidUTF8(text[:min(len(text), reasonLimit)], "")
}

func (u upload) request(ctx context.Context) (*http.Request, error) {
	bundle, err := os.ReadFile(filepath.Join(u.dist, addin.BundleFile(u.target)))
	if err != nil {
		return nil, err
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := u.writeForm(form, bundle); err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, u.address, &body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	return request, nil
}

func (u upload) writeForm(form *multipart.Writer, bundle []byte) error {
	file, err := form.CreateFormFile("bundle", addin.BundleFile(u.target))
	if err == nil {
		_, err = file.Write(bundle)
	}
	return errors.Join(err, form.WriteField("name", u.name), form.WriteField("platform", u.target.Name), form.Close())
}
