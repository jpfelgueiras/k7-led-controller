package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type controller struct {
	origin, password string
	client           *http.Client
	// Keep the cookie and login CSRF token paired across concurrent calls.
	mu   sync.Mutex
	csrf string
}

func configure() (*controller, error) {
	u, err := url.Parse(os.Getenv("K7_ORIGIN"))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("K7_ORIGIN must be an HTTPS origin")
	}
	password, err := os.ReadFile(os.Getenv("K7_PASSWORD_FILE"))
	secret := strings.TrimSuffix(strings.TrimSuffix(string(password), "\n"), "\r")
	if err != nil || secret == "" {
		return nil, errors.New("missing or empty K7_PASSWORD_FILE")
	}
	var roots *x509.CertPool
	if path := os.Getenv("K7_CA_FILE"); path != "" {
		pem, err := os.ReadFile(path)
		roots = x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid K7_CA_FILE")
		}
	}
	jar, _ := cookiejar.New(nil)
	return &controller{origin: "https://" + u.Host, password: secret, client: &http.Client{
		Timeout: 10 * time.Second, Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true},
	}}, nil
}

var (
	errInvalid = errors.New("invalid controller response")
	errUnknown = errors.New("master change outcome uncertain; read master_brightness and controller_status before considering another change. Do not retry automatically")
)

// Never return raw HTTP errors, headers or error bodies to the MCP client.
func (c *controller) request(ctx context.Context, path string, body, out any) (int, error) {
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		data, _ = json.Marshal(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.origin+path, bytes.NewReader(data))
	if err != nil {
		return 0, errInvalid
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", c.origin)
		if c.csrf != "" {
			req.Header.Set("X-CSRF-Token", c.csrf)
		}
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return 0, errors.New("controller unreachable, TLS verification failed or request timed out; lamp connection unknown")
	}
	defer resp.Body.Close()
	code := resp.StatusCode
	if code != http.StatusOK {
		return code, fmt.Errorf("controller rejected request or unavailable (HTTP %d)", code)
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit || json.Unmarshal(raw, out) != nil {
		return code, errInvalid
	}
	return code, nil
}

func (c *controller) call(ctx context.Context, path string, body, out any) error {
	mutation := body != nil && path != "/api/reef/preview"
	c.mu.Lock()
	defer c.mu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		if c.csrf == "" {
			var login struct {
				Token string `json:"csrf_token"`
			}
			_, err := c.request(ctx, "/auth/login", map[string]string{"password": c.password}, &login)
			if err != nil {
				return fmt.Errorf("login failed before API request: %w", err)
			}
			if login.Token == "" {
				return errInvalid
			}
			c.csrf = login.Token
		}
		code, err := c.request(ctx, path, body, out)
		if code == 401 || code == 403 {
			c.csrf = ""
			if code == 401 && !mutation && attempt == 0 {
				continue
			}
			return fmt.Errorf("authentication or CSRF rejected (HTTP %d)", code)
		}
		if mutation && err != nil {
			if code >= 400 && code < 500 && code != 408 {
				return fmt.Errorf("master change rejected (HTTP %d)", code)
			}
			return errUnknown
		}
		return err
	}
	return errInvalid
}
