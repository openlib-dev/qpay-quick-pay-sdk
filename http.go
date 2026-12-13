package qpayquick

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type authMode int

const (
	authNone authMode = iota
	authBasic
	authBearer
)

const maxBodyBytes = 10 << 20

// do performs an authenticated API call. On 401 it drops the cached token and
// retries once with a fresh one.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	err = c.send(ctx, method, path, body, out, authBearer, token)
	var apiErr *Error
	if asError(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized {
		c.invalidate(token)
		if token, err = c.accessToken(ctx); err != nil {
			return err
		}
		return c.send(ctx, method, path, body, out, authBearer, token)
	}
	return err
}

func (c *Client) send(ctx context.Context, method, path string, body, out any, mode authMode, token string) error {
	var rdr io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("qpayquick: encode request: %w", err)
		}
		rdr = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return fmt.Errorf("qpayquick: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch mode {
	case authBasic:
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	case authBearer:
		req.Header.Set("Authorization", "Bearer "+token)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("qpayquick: %s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("qpayquick: read response of %s %s: %w", method, path, err)
	}

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return newError(method, path, res.StatusCode, raw)
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("qpayquick: decode response of %s %s: %w", method, path, err)
	}
	return nil
}

// jwtExpiry reads the exp claim of a JWT without verifying it. It returns the
// zero time when the token is not a JWT or has no exp.
func jwtExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}
	}
	var claims struct {
		Exp json.Number `json:"exp"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return time.Time{}
	}
	exp, err := claims.Exp.Int64()
	if err != nil || exp <= 0 {
		return time.Time{}
	}
	return time.Unix(exp, 0)
}
