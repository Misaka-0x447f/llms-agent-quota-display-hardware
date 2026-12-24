package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"quota-cli-server/internal/config"
	"quota-cli-server/internal/warmup"
)

const testRemote = "192.168.1.50:54321"

type fakeWarmer struct {
	mu    sync.Mutex
	calls []string
	fn    func(context.Context, string) error
}

func (f *fakeWarmer) Warm(ctx context.Context, target string) error {
	f.mu.Lock()
	f.calls = append(f.calls, target)
	fn := f.fn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, target)
	}
	return nil
}

func (f *fakeWarmer) callList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func newTestServer(t *testing.T, fn func(context.Context, string) error) (*Server, *fakeWarmer) {
	t.Helper()
	warmer := &fakeWarmer{fn: fn}
	srv, err := New(Options{Warmer: warmer})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return srv, warmer
}

func doRequest(h http.Handler, method, path, body, remote string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if remote != "" {
		req.RemoteAddr = remote
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeStatus(t *testing.T, rec *httptest.ResponseRecorder) statusResponse {
	t.Helper()
	var resp statusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not JSON (%v): %q", err, rec.Body.String())
	}
	return resp
}

func assertJSONContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(rec.Body.Len()) {
		t.Errorf("Content-Length = %q, want %d (body=%q)", got, rec.Body.Len(), rec.Body.String())
	}
	if got := rec.Header().Get("Connection"); got != "close" {
		t.Errorf("Connection = %q, want close", got)
	}
	if len(rec.Result().TransferEncoding) != 0 {
		t.Errorf("TransferEncoding = %v, want none (no chunked response)", rec.Result().TransferEncoding)
	}
}

func TestWarmupSuccess(t *testing.T) {
	srv, warmer := newTestServer(t, nil)
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	assertJSONContentType(t, rec)
	if got := strings.TrimSpace(rec.Body.String()); got != `{"ok":true}` {
		t.Errorf("body = %q, want exactly {\"ok\":true}", got)
	}
	if calls := warmer.callList(); len(calls) != 1 || calls[0] != "chatgpt" {
		t.Errorf("warmer calls = %v, want [chatgpt]", calls)
	}
}

func TestWarmupWindowMayBeOmitted(t *testing.T) {
	srv, warmer := newTestServer(t, nil)
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"antigravity-gemini"}`, testRemote)
	if rec.Code != http.StatusOK || !decodeStatus(t, rec).OK {
		t.Fatalf("status=%d body=%s, want success", rec.Code, rec.Body.String())
	}
	if calls := warmer.callList(); len(calls) != 1 || calls[0] != "antigravity-gemini" {
		t.Errorf("warmer calls = %v", calls)
	}
}

func TestWarmupCommandFailureIs200WithOKFalse(t *testing.T) {
	srv, warmer := newTestServer(t, func(context.Context, string) error {
		return errors.New("internal command failure")
	})
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	assertJSONContentType(t, rec)
	resp := decodeStatus(t, rec)
	if resp.OK {
		t.Fatal("ok = true, want false")
	}
	if resp.Error != "warmup failed" {
		t.Errorf("error = %q, want generic public error", resp.Error)
	}
	if resp.Detail != "internal command failure" {
		t.Errorf("detail = %q, want internal error text", resp.Detail)
	}
	if calls := warmer.callList(); len(calls) != 1 {
		t.Errorf("warmer calls = %v", calls)
	}
}

func TestWarmupFailureKeepsPublicShortAndDetailCarriesContext(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	dir := t.TempDir()
	exitScript := filepath.Join(dir, "codex-exit")
	if err := os.WriteFile(exitScript, []byte("#!/bin/sh\necho secret >&2\nexit 7\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Codex.Path = exitScript
	cfg.Codex.Model = "gpt-test-mini"
	srv, _ := newTestServer(t, warmup.New(cfg, nil).Warm)
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	resp := decodeStatus(t, rec)
	if resp.Error != "codex warmup failed (exit 7)" {
		t.Errorf("error = %q", resp.Error)
	}
	if strings.Contains(resp.Error, "secret") || strings.Contains(resp.Error, dir) {
		t.Errorf("public error exposed private output/path: %q", resp.Error)
	}
	if !strings.Contains(resp.Detail, "stderr: secret") {
		t.Errorf("detail = %q, want sanitized subprocess output", resp.Detail)
	}

	startScript := filepath.Join(dir, "codex-start")
	if err := os.WriteFile(startScript, []byte("#!/nonexistent/interpreter\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Codex.Path = startScript
	srv, _ = newTestServer(t, warmup.New(cfg, nil).Warm)
	rec = doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	resp = decodeStatus(t, rec)
	if resp.Error != "could not start codex" {
		t.Errorf("start error = %q", resp.Error)
	}
	if strings.Contains(resp.Error, startScript) || strings.Contains(resp.Error, dir) {
		t.Errorf("start public error exposed path: %q", resp.Error)
	}
	if !strings.Contains(resp.Detail, startScript) {
		t.Errorf("start detail = %q, want executable path", resp.Detail)
	}

	agyStart := filepath.Join(dir, "agy-start")
	if err := os.WriteFile(agyStart, []byte("#!/nonexistent/interpreter\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Antigravity.Path = agyStart
	srv, _ = newTestServer(t, warmup.New(cfg, nil).Warm)
	rec = doRequest(srv, http.MethodPost, "/warmup", `{"target":"antigravity-gemini"}`, testRemote)
	resp = decodeStatus(t, rec)
	if resp.Error != "could not start agy models" {
		t.Errorf("agy models start error = %q", resp.Error)
	}
	if strings.Contains(resp.Error, agyStart) || strings.Contains(resp.Error, dir) {
		t.Errorf("agy models start public error exposed path: %q", resp.Error)
	}
	if !strings.Contains(resp.Detail, agyStart) {
		t.Errorf("agy models start detail = %q, want executable path", resp.Detail)
	}
}

func TestWarmupErrorIsRedacted(t *testing.T) {
	srv, _ := newTestServer(t, func(context.Context, string) error {
		return errors.New("stderr line Authorization: Bearer sk-1234567890abcdef")
	})
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	resp := decodeStatus(t, rec)
	if resp.Error != "warmup failed" {
		t.Errorf("error = %q, want generic public error", resp.Error)
	}
	if strings.Contains(resp.Detail, "sk-1234567890abcdef") {
		t.Fatalf("detail leaked a token: %q", resp.Detail)
	}
	if !strings.Contains(resp.Detail, "stderr line") ||
		!strings.Contains(resp.Detail, "<redacted>") {
		t.Errorf("detail = %q, want sanitized prefix and redaction marker", resp.Detail)
	}
	if resp.OK {
		t.Fatal("ok = true, want false")
	}
}

func TestWarmupErrorRedactsNamespacedKeyAndEscapeBoundary(t *testing.T) {
	cases := []struct {
		name  string
		value string
	}{
		{"namespaced-key", "OPENAI_API_KEY=\n1234567890abcdef"},
		{"namespaced-authorization", "HTTP_AUTHORIZATION: Basic YWJj\nZGVmZ2hpamtsbW5vcA=="},
		{"quoted-authorization", `"Authorization": "Basic YWJj\nZGVmZ2hpamtsbW5vcA=="`},
		{"escape-boundary", "foo\x1b[31msk-1234567890abcdef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := newTestServer(t, func(context.Context, string) error {
				return errors.New(tc.value)
			})
			rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
			resp := decodeStatus(t, rec)
			if strings.Contains(resp.Detail, "1234567890abcdef") ||
				strings.Contains(resp.Detail, "YWJj") ||
				strings.Contains(resp.Detail, "ZGVmZ2hpamtsbW5vcA==") {
				t.Fatalf("detail leaked %s: %q", tc.name, resp.Detail)
			}
		})
	}
}

func TestWarmupErrorRedactsWhitespaceSplitToken(t *testing.T) {
	srv, _ := newTestServer(t, func(context.Context, string) error {
		return errors.New("prefix sk-\n1234567890abcdef suffix")
	})
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	resp := decodeStatus(t, rec)
	if strings.Contains(resp.Detail, "1234567890abcdef") {
		t.Fatalf("detail leaked a whitespace-split token: %q", resp.Detail)
	}
	if !strings.Contains(resp.Detail, "<redacted>") {
		t.Errorf("detail = %q, want redaction marker", resp.Detail)
	}
}

func TestWarmupErrorRedactsANSISplitToken(t *testing.T) {
	srv, _ := newTestServer(t, func(context.Context, string) error {
		return errors.New("prefix sk-\x1b[31m1234567890abcdef\x1b[0m suffix")
	})
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	resp := decodeStatus(t, rec)
	if strings.Contains(resp.Detail, "1234567890abcdef") {
		t.Fatalf("detail leaked an ANSI-split token: %q", resp.Detail)
	}
	if resp.Error != "warmup failed" {
		t.Errorf("error = %q, want generic public error", resp.Error)
	}
}

func TestWarmupDetailIsBounded(t *testing.T) {
	srv, _ := newTestServer(t, func(context.Context, string) error {
		return errors.New(strings.Repeat("x", 600))
	})
	rec := doRequest(srv, http.MethodPost, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
	resp := decodeStatus(t, rec)
	if resp.Error != "warmup failed" {
		t.Errorf("error = %q, want generic public error", resp.Error)
	}
	if got := []rune(resp.Detail); len(got) > 500 || !strings.HasSuffix(resp.Detail, "...") {
		t.Errorf("detail length = %d, want <=500 with ellipsis: %q", len(got), resp.Detail)
	}
}

func TestWarmupRejectsBadJSON(t *testing.T) {
	bodies := map[string]string{
		"empty":            "",
		"truncated":        `{"target":"chatgpt"`,
		"trailing data":    `{"target":"chatgpt","window":"7d"} {"extra":1}`,
		"wrong type":       `{"target":123,"window":"7d"}`,
		"unknown field":    `{"target":"chatgpt","window":"7d","future":true}`,
		"array":            `[]`,
		"bare string":      `"chatgpt"`,
		"invalid syntax":   `{`,
		"duplicate window": `{"target":"chatgpt","window":null,"window":"7d"}`,
		"duplicate target": `{"target":"claude","target":"chatgpt","window":"7d"}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			srv, warmer := newTestServer(t, nil)
			rec := doRequest(srv, http.MethodPost, "/warmup", body, testRemote)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			assertJSONContentType(t, rec)
			if resp := decodeStatus(t, rec); resp.OK || resp.Error == "" {
				t.Fatalf("response = %+v, want ok:false with an error", resp)
			}
			if calls := warmer.callList(); len(calls) != 0 {
				t.Errorf("warmer was called for invalid body: %v", calls)
			}
		})
	}
}

func TestWarmupRequiresJSONContentType(t *testing.T) {
	srv, warmer := newTestServer(t, nil)
	request := func(contentType, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/warmup", strings.NewReader(`{"target":"chatgpt","window":"7d"}`))
		req.RemoteAddr = testRemote
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := request("text/plain", ""); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain status = %d, want 415", rec.Code)
	}
	if rec := request("application/json; charset=utf-8", ""); rec.Code != http.StatusOK {
		t.Fatalf("application/json; charset=utf-8 status = %d, want 200", rec.Code)
	}
	if rec := request("application/json", "http://evil.example"); rec.Code != http.StatusForbidden {
		t.Fatalf("origin status = %d, want 403", rec.Code)
	}
	emptyOrigin := httptest.NewRequest(http.MethodPost, "/warmup", strings.NewReader(`{"target":"chatgpt","window":"7d"}`))
	emptyOrigin.RemoteAddr = testRemote
	emptyOrigin.Header.Set("Content-Type", "application/json")
	emptyOrigin.Header["Origin"] = []string{""}
	emptyRec := httptest.NewRecorder()
	srv.ServeHTTP(emptyRec, emptyOrigin)
	if emptyRec.Code != http.StatusForbidden {
		t.Fatalf("empty Origin header status = %d, want 403", emptyRec.Code)
	}
	if calls := warmer.callList(); len(calls) != 1 {
		t.Errorf("warmer calls = %v, want exactly one (only the valid request)", calls)
	}
}

func TestWarmupRejectsOversizedBody(t *testing.T) {
	srv, warmer := newTestServer(t, nil)
	body := `{"target":"` + strings.Repeat("a", 5000) + `","window":"7d"}`
	rec := doRequest(srv, http.MethodPost, "/warmup", body, testRemote)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", rec.Code, rec.Body.String())
	}
	if resp := decodeStatus(t, rec); resp.OK || resp.Error == "" {
		t.Fatalf("response = %+v, want ok:false", resp)
	}
	if calls := warmer.callList(); len(calls) != 0 {
		t.Errorf("warmer was called for oversized body: %v", calls)
	}
}

func TestWarmupTargetAndWindowValidation(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantOK     bool
		wantSubstr string
		wantCalls  int
	}{
		{name: "unknown target", body: `{"target":"nope","window":"7d"}`, wantStatus: 400, wantSubstr: "unknown target"},
		{name: "missing target", body: `{"window":"7d"}`, wantStatus: 400, wantSubstr: "unknown target"},
		{name: "target case sensitive", body: `{"target":"ChatGPT","window":"7d"}`, wantStatus: 400, wantSubstr: "unknown target"},
		{name: "claude unsupported", body: `{"target":"claude","window":"7d"}`, wantStatus: 200, wantSubstr: "not supported"},
		{name: "5h window rejected", body: `{"target":"chatgpt","window":"5h"}`, wantStatus: 400, wantSubstr: "only window"},
		{name: "bad window type", body: `{"target":"chatgpt","window":5}`, wantStatus: 400, wantSubstr: "only window"},
		{name: "empty window", body: `{"target":"chatgpt","window":""}`, wantStatus: 400, wantSubstr: "only window"},
		{name: "null window", body: `{"target":"chatgpt","window":null}`, wantStatus: 400, wantSubstr: "only window"},
		{name: "all targets", body: `{"target":"antigravity-3p","window":"7d"}`, wantStatus: 200, wantOK: true, wantCalls: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, warmer := newTestServer(t, nil)
			rec := doRequest(srv, http.MethodPost, "/warmup", tc.body, testRemote)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			resp := decodeStatus(t, rec)
			if resp.OK != tc.wantOK {
				t.Errorf("ok = %v, want %v (error=%q)", resp.OK, tc.wantOK, resp.Error)
			}
			if tc.wantSubstr != "" && !strings.Contains(resp.Error, tc.wantSubstr) {
				t.Errorf("error = %q, want substring %q", resp.Error, tc.wantSubstr)
			}
			if calls := warmer.callList(); len(calls) != tc.wantCalls {
				t.Errorf("warmer calls = %v, want %d calls", calls, tc.wantCalls)
			}
		})
	}
}

func TestWarmupRejectsOtherMethods(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions} {
		t.Run(method, func(t *testing.T) {
			srv, warmer := newTestServer(t, nil)
			rec := doRequest(srv, method, "/warmup", `{"target":"chatgpt","window":"7d"}`, testRemote)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want 405", rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != http.MethodPost {
				t.Errorf("Allow = %q, want POST", got)
			}
			if resp := decodeStatus(t, rec); resp.OK {
				t.Error("ok = true")
			}
			if calls := warmer.callList(); len(calls) != 0 {
				t.Errorf("warmer called: %v", calls)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	srv, warmer := newTestServer(t, nil)
	rec := doRequest(srv, http.MethodGet, "/health", "", testRemote)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	assertJSONContentType(t, rec)
	var health healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("health is not JSON: %v", err)
	}
	if !health.OK || health.Service != "quota-cli-server" {
		t.Errorf("health = %+v", health)
	}
	wantTargets := []string{"chatgpt", "antigravity-gemini", "antigravity-3p"}
	if fmt.Sprint(health.Targets) != fmt.Sprint(wantTargets) {
		t.Errorf("targets = %v, want %v", health.Targets, wantTargets)
	}
	if calls := warmer.callList(); len(calls) != 0 {
		t.Errorf("health called the warmer: %v", calls)
	}

	for _, method := range []string{http.MethodPost, http.MethodPut} {
		rec := doRequest(srv, method, "/health", "", testRemote)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /health status = %d, want 405", method, rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != http.MethodGet {
			t.Errorf("%s /health Allow = %q, want GET", method, got)
		}
	}
}

func TestUnknownPath(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := doRequest(srv, method, "/unknown", "", testRemote)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s /unknown status = %d, want 404", method, rec.Code)
		}
		if resp := decodeStatus(t, rec); resp.OK {
			t.Error("ok = true for unknown path")
		}
	}
}

func TestIsLocalSource(t *testing.T) {
	allowed := []string{
		"127.0.0.1:1234",
		"10.0.0.5:1234",
		"172.16.0.1:1234",
		"172.31.255.254:1234",
		"192.168.1.2:1234",
		"169.254.1.1:1234",
		"[::1]:1234",
		"[fd00::1]:1234",
		"[fe80::1%eth0]:1234",
		"100.64.0.1:1234",
		"[::ffff:192.168.1.10]:1234",
	}
	for _, remote := range allowed {
		if !isLocalSource(remote) {
			t.Errorf("isLocalSource(%q) = false, want true", remote)
		}
	}
	rejected := []string{
		"",
		"not-an-ip",
		"8.8.8.8:1234",
		"172.32.0.1:1234",
		"100.128.0.1:1234",
		"192.0.2.1:1234",
		"[2001:4860:4860::8888]:1234",
	}
	for _, remote := range rejected {
		if isLocalSource(remote) {
			t.Errorf("isLocalSource(%q) = true, want false", remote)
		}
	}
}

func TestNonLocalRequestsAreRejected(t *testing.T) {
	srv, warmer := newTestServer(t, nil)
	for _, path := range []string{"/warmup", "/health"} {
		body := ""
		method := http.MethodGet
		if path == "/warmup" {
			body = `{"target":"chatgpt","window":"7d"}`
			method = http.MethodPost
		}
		rec := doRequest(srv, method, path, body, "8.8.8.8:5555")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s from public source: status = %d, want 403", path, rec.Code)
		}
		assertJSONContentType(t, rec)
		if resp := decodeStatus(t, rec); resp.OK || !strings.Contains(resp.Error, "private or loopback") {
			t.Errorf("%s response = %+v", path, resp)
		}
	}
	if calls := warmer.callList(); len(calls) != 0 {
		t.Errorf("warmer called from public source: %v", calls)
	}
}

func TestWarmupAlreadyRunning(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	srv, warmer := newTestServer(t, func(_ context.Context, _ string) error {
		mu.Lock()
		calls++
		first := calls == 1
		mu.Unlock()
		if first {
			close(started)
			<-release
		}
		return nil
	})
	body := `{"target":"antigravity-3p","window":"7d"}`
	firstDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { firstDone <- doRequest(srv, http.MethodPost, "/warmup", body, testRemote) }()
	<-started

	second := doRequest(srv, http.MethodPost, "/warmup", body, testRemote)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want 200", second.Code)
	}
	resp := decodeStatus(t, second)
	if resp.OK {
		t.Fatal("second request ok = true, want false")
	}
	if !strings.Contains(resp.Error, "already running") || !strings.Contains(resp.Error, "antigravity-3p") {
		t.Errorf("second error = %q, want already running with target", resp.Error)
	}
	if got := warmer.callList(); len(got) != 1 {
		t.Fatalf("warmer calls while first is running = %v, want 1", got)
	}

	close(release)
	first := <-firstDone
	if first.Code != http.StatusOK || !decodeStatus(t, first).OK {
		t.Fatalf("first response: status=%d body=%s", first.Code, first.Body.String())
	}

	third := doRequest(srv, http.MethodPost, "/warmup", body, testRemote)
	if third.Code != http.StatusOK || !decodeStatus(t, third).OK {
		t.Fatalf("third request after completion: status=%d body=%s", third.Code, third.Body.String())
	}
	if got := warmer.callList(); len(got) != 2 {
		t.Errorf("warmer calls after third request = %v, want 2", got)
	}
}

func TestDifferentTargetsRunConcurrently(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	srv, _ := newTestServer(t, func(_ context.Context, target string) error {
		started <- target
		<-release
		return nil
	})
	type result struct {
		target string
		rec    *httptest.ResponseRecorder
	}
	results := make(chan result, 2)
	for _, target := range []string{"chatgpt", "antigravity-gemini"} {
		body := `{"target":"` + target + `","window":"7d"}`
		go func(body string) {
			results <- result{rec: doRequest(srv, http.MethodPost, "/warmup", body, testRemote)}
		}(body)
	}
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case target := <-started:
			seen[target] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d of 2 different targets started concurrently; server appears to serialize all targets", i)
		}
	}
	if !seen["chatgpt"] || !seen["antigravity-gemini"] {
		t.Errorf("started targets = %v", seen)
	}
	close(release)
	for i := 0; i < 2; i++ {
		select {
		case r := <-results:
			if r.rec.Code != http.StatusOK || !decodeStatus(t, r.rec).OK {
				t.Errorf("response = %s", r.rec.Body.String())
			}
		case <-time.After(2 * time.Second):
			t.Fatal("warmup did not return after release")
		}
	}
}

func TestWarmupSurvivesClientDisconnect(t *testing.T) {
	started := make(chan struct{})
	proceed := make(chan struct{})
	srv, _ := newTestServer(t, func(ctx context.Context, _ string) error {
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-proceed:
			return ctx.Err()
		}
	})
	reqCtx, cancelRequest := context.WithCancel(context.Background())
	defer cancelRequest()
	req := httptest.NewRequest(http.MethodPost, "/warmup", strings.NewReader(`{"target":"chatgpt","window":"7d"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = testRemote
	req = req.WithContext(reqCtx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		srv.ServeHTTP(rec, req)
		close(done)
	}()

	<-started
	cancelRequest()
	select {
	case <-done:
		t.Fatal("warmup returned immediately after the client request was canceled")
	case <-time.After(100 * time.Millisecond):
	}
	close(proceed)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("warmup did not finish")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if resp := decodeStatus(t, rec); !resp.OK {
		t.Fatalf("warmup result after client disconnect = %+v, want ok:true", resp)
	}
}

func TestShutdownCancelsInFlightWarmup(t *testing.T) {
	started := make(chan struct{})
	srv, _ := newTestServer(t, func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	req := httptest.NewRequest(http.MethodPost, "/warmup", strings.NewReader(`{"target":"chatgpt","window":"7d"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = testRemote
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		srv.ServeHTTP(rec, req)
		close(done)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("warmup did not start")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight warmup did not end after Shutdown")
	}
	if rec.Code != http.StatusOK || decodeStatus(t, rec).OK {
		t.Fatalf("in-flight warmup response = %d %s, want ok:false", rec.Code, rec.Body.String())
	}
}

func TestServerTimeoutsDoNotPreemptWarmup(t *testing.T) {
	srv, err := New(Options{Warmer: &fakeWarmer{}, WarmupTimeout: 180 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if srv.httpServer.ReadTimeout < 180*time.Second {
		t.Errorf("ReadTimeout = %v, shorter than the 180s command timeout", srv.httpServer.ReadTimeout)
	}
	if srv.httpServer.WriteTimeout < 180*time.Second {
		t.Errorf("WriteTimeout = %v, shorter than the 180s command timeout", srv.httpServer.WriteTimeout)
	}
	if srv.httpServer.IdleTimeout < 180*time.Second {
		t.Errorf("IdleTimeout = %v, shorter than the 180s command timeout", srv.httpServer.IdleTimeout)
	}
	if srv.httpServer.WriteTimeout < 210*time.Second {
		t.Errorf("WriteTimeout = %v, want at least the device's 210s wait", srv.httpServer.WriteTimeout)
	}
	if srv.httpServer.ReadHeaderTimeout <= 0 {
		t.Errorf("ReadHeaderTimeout = %v, want a positive value", srv.httpServer.ReadHeaderTimeout)
	}
}

func TestRealListenerRoundTrip(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post("http://"+ln.Addr().String()+"/warmup", "application/json", strings.NewReader(`{"target":"chatgpt","window":"7d"}`))
	if err != nil {
		t.Fatalf("POST /warmup: %v", err)
	}
	defer resp.Body.Close()
	var body statusResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.StatusCode != http.StatusOK || !body.OK {
		t.Fatalf("POST /warmup = %d %+v, want 200 ok:true", resp.StatusCode, body)
	}
	if len(resp.TransferEncoding) != 0 {
		t.Errorf("TransferEncoding = %v, want none (no chunked response)", resp.TransferEncoding)
	}
	// Go's client removes the hop-by-hop Connection header, but reports the
	// connection-close semantics through resp.Close.
	if !resp.Close {
		t.Errorf("resp.Close = false, want true (server sends Connection: close)")
	}
	if resp.ContentLength <= 0 {
		t.Errorf("ContentLength = %d, want explicit positive length", resp.ContentLength)
	}

	healthResp, err := client.Get("http://" + ln.Addr().String() + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Errorf("GET /health status = %d, want 200", healthResp.StatusCode)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			t.Fatalf("Serve returned %v, want http.ErrServerClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after Shutdown")
	}
}
