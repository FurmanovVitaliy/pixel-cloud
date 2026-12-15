//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"time"
)

// site is the gateway as the page talks to it: JSON bodies, the login's cookies, the page's Origin.
type site struct {
	url  string
	tls  *tls.Config
	http *http.Client
}

// newSite trusts only the smoke run's own CA.
func newSite(url, caFile string) (*site, error) {
	pem, err := os.ReadFile(caFile) //nolint:gosec // the smoke run's own CA, named by smoke.sh
	if err != nil {
		return nil, err
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no certificate in %s", caFile)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	config := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}

	return &site{
		url:  url,
		tls:  config,
		http: &http.Client{Jar: jar, Timeout: 150 * time.Second, Transport: &http.Transport{TLSClientConfig: config}},
	}, nil
}

// call sends body (nil: a GET) and decodes the answer into out; an answer other than 2xx is an
// error with its body.
func (s *site) call(method, path string, body, out any) error {
	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}

		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(context.Background(), method, s.url+path, reader)
	if err != nil {
		return err
	}

	req.Header.Set("Origin", s.url)

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}

	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, bytes.TrimSpace(data))
	}

	if out == nil || len(data) == 0 {
		return nil
	}

	return json.Unmarshal(data, out)
}

func (s *site) post(path string, body, out any) error {
	return s.call(http.MethodPost, path, body, out)
}

func (s *site) get(path string, out any) error { return s.call(http.MethodGet, path, nil, out) }

// raw sends a request as some other page would: its own Origin and Content-Type, the player's
// cookies all the same. It gives the status.
func (s *site) raw(method, path, origin, contentType, body string) (int, error) {
	req, err := http.NewRequestWithContext(context.Background(), method, s.url+path, bytes.NewReader([]byte(body)))
	if err != nil {
		return 0, err
	}

	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", contentType)

	res, err := s.http.Do(req)
	if err != nil {
		return 0, err
	}

	_ = res.Body.Close()

	return res.StatusCode, nil
}
