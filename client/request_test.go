package awx

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckResponseSeesBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"detail": "Not found."}`))
	}))
	defer srv.Close()

	requester := &Requester{Base: srv.URL, Authenticator: &BasicAuth{}, Client: srv.Client()}

	resp, err := requester.GetJSON("/api/v2/jobs/42/", new(Job), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var awxErr *AWXError
	if !errors.As(CheckResponse(resp), &awxErr) {
		t.Fatal("expected *AWXError")
	}
	if awxErr.Body == "" {
		t.Errorf("body lost, message is %q", awxErr.Message)
	}
}

func TestDoWithoutAuthenticator(t *testing.T) {
	r := &Requester{Base: "http://127.0.0.1:1", Client: http.DefaultClient}

	resp, err := r.Do(NewAPIRequest(http.MethodGet, "/api/v2/ping/", nil), new(Ping))
	if err == nil {
		// Do must not reach the wire without an authenticator; if it ever does,
		// release the body before failing the test.
		_ = resp.Body.Close()
		t.Fatal("expected error for missing authenticator")
	}
}

func TestDoWithoutClientUsesDefault(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{}`, &rec)

	r := &Requester{Base: srv.URL, Authenticator: &BasicAuth{}}
	resp, err := r.GetJSON("/api/v2/ping/", new(Ping), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = resp.Body.Close()
}

// recordedRequest hält fest, was tatsächlich auf dem Draht angekommen ist.
type recordedRequest struct {
	method string
	path   string
	query  string
	header http.Header
	body   string
}

// newRecordingServer startet einen Testserver, der den Request aufzeichnet und
// mit status/body antwortet.
func newRecordingServer(t *testing.T, status int, body string, rec *recordedRequest) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*rec = recordedRequest{
			method: r.Method,
			path:   r.URL.Path,
			query:  r.URL.RawQuery,
			header: r.Header.Clone(),
			body:   string(raw),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func newTestRequester(srv *httptest.Server, auth Authenticator) *Requester {
	if auth == nil {
		auth = &BasicAuth{}
	}

	return &Requester{Base: srv.URL, Authenticator: auth, Client: srv.Client()}
}

const (
	jobsEndpoint        = "/api/v2/jobs"
	jobsEndpointSlashed = "/api/v2/jobs/"
)

func TestDoTrailingSlash(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		endpoint string
		wantPath string
	}{
		{"GET ohne Slash", http.MethodGet, jobsEndpoint, jobsEndpointSlashed},
		{"GET mit Slash", http.MethodGet, jobsEndpointSlashed, jobsEndpointSlashed},
		{"POST ohne Slash", http.MethodPost, jobsEndpoint, jobsEndpoint},
		{"POST mit Slash", http.MethodPost, jobsEndpointSlashed, jobsEndpointSlashed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rec recordedRequest
			srv := newRecordingServer(t, http.StatusOK, `{}`, &rec)
			r := newTestRequester(srv, nil)

			resp, err := r.Do(NewAPIRequest(tt.method, tt.endpoint, nil), new(Job))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			_ = resp.Body.Close()

			if rec.path != tt.wantPath {
				t.Errorf("path = %q, want %q", rec.path, tt.wantPath)
			}
		})
	}
}

func TestDoSendsQueryParameters(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{}`, &rec)
	r := newTestRequester(srv, nil)

	resp, err := r.GetJSON("/api/v2/jobs/", new(Job), map[string]string{
		"page":      "2",
		"page_size": "50",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = resp.Body.Close()

	if want := "page=2&page_size=50"; rec.query != want {
		t.Errorf("query = %q, want %q", rec.query, want)
	}
}

func TestDoSuffix(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{}`, &rec)
	r := newTestRequester(srv, nil)

	ar := NewAPIRequest(http.MethodGet, "/api/v2/jobs/", nil)
	ar.Suffix = "42/"

	resp, err := r.Do(ar, new(Job))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = resp.Body.Close()

	if want := "/api/v2/jobs/42/"; rec.path != want {
		t.Errorf("path = %q, want %q", rec.path, want)
	}
}

func TestDoSetsAuthHeaders(t *testing.T) {
	t.Run("BasicAuth", func(t *testing.T) {
		var rec recordedRequest
		srv := newRecordingServer(t, http.StatusOK, `{}`, &rec)
		r := newTestRequester(srv, &BasicAuth{Username: "admin", Password: "secret"})

		resp, err := r.GetJSON("/api/v2/ping/", new(Ping), nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = resp.Body.Close()

		user, pass, ok := (&http.Request{Header: rec.header}).BasicAuth()
		if !ok || user != "admin" || pass != "secret" {
			t.Errorf("basic auth = %q/%q (ok=%v)", user, pass, ok)
		}
	})

	t.Run("TokenAuth", func(t *testing.T) {
		var rec recordedRequest
		srv := newRecordingServer(t, http.StatusOK, `{}`, &rec)
		r := newTestRequester(srv, &TokenAuth{Token: "my-token"})

		resp, err := r.GetJSON("/api/v2/ping/", new(Ping), nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = resp.Body.Close()

		if got, want := rec.header.Get("Authorization"), "Bearer my-token"; got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
	})
}

// TestDoReturnsNon2xxUndecoded sichert die Entscheidung ab, dass
// Fehlerantworten den Body unangetastet lassen.
func TestDoReturnsNon2xxUndecoded(t *testing.T) {
	payload := `{"detail": "boom"}`

	for _, status := range []int{http.StatusMultipleChoices, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var rec recordedRequest
			srv := newRecordingServer(t, status, payload, &rec)
			r := newTestRequester(srv, nil)

			job := new(Job)
			resp, err := r.GetJSON("/api/v2/jobs/42/", job, nil)
			if err != nil {
				t.Fatalf("Do must not report %d as error: %v", status, err)
			}
			defer func() { _ = resp.Body.Close() }()

			body, readErr := io.ReadAll(resp.Body)
			if readErr != nil {
				t.Fatalf("body not readable: %v", readErr)
			}
			if string(body) != payload {
				t.Errorf("body = %q, want %q", body, payload)
			}
			if job.Name != "" {
				t.Errorf("Job must stay empty, got name %q", job.Name)
			}
		})
	}
}

func TestDoDecodes2xxJSON(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{"id": 42, "name": "demo"}`, &rec)
	r := newTestRequester(srv, nil)

	job := new(Job)
	resp, err := r.GetJSON("/api/v2/jobs/42/", job, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = resp.Body.Close()

	if job.ID != 42 || job.Name != "demo" {
		t.Errorf("job = %+v", job)
	}
}

func TestDoRejectsInvalidJSON(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{"name": ,}`, &rec)
	r := newTestRequester(srv, nil)

	resp, err := r.GetJSON("/api/v2/jobs/42/", new(Job), nil)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected decode error")
	}
	if !strings.Contains(err.Error(), "could not decode response body") {
		t.Errorf("error = %v", err)
	}

	var decodeErr *DecodeError
	if !errors.As(err, &decodeErr) {
		t.Fatalf("expected *DecodeError, got %T", err)
	}
	if decodeErr.StatusCode != http.StatusOK {
		t.Errorf("StatusCode = %d, want 200", decodeErr.StatusCode)
	}
	if !strings.Contains(decodeErr.Body, `"name"`) {
		t.Errorf("Body = %q, want raw payload excerpt", decodeErr.Body)
	}
}

func TestDoToleratesEmptyBody(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, "", &rec)
	r := newTestRequester(srv, nil)

	resp, err := r.GetJSON("/api/v2/jobs/42/", new(Job), nil)
	if err != nil {
		t.Fatalf("empty body must not be an error: %v", err)
	}
	_ = resp.Body.Close()
}

func TestDoNoContent(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusNoContent, "", &rec)
	r := newTestRequester(srv, nil)

	resp, err := r.Delete("/api/v2/jobs/42/", new(Job), nil)
	if err != nil {
		t.Fatalf("204 must not be an error: %v", err)
	}
	_ = resp.Body.Close()
}

func TestDeleteWithoutResponseTarget(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{}`, &rec)
	r := newTestRequester(srv, nil)

	resp, err := r.Delete("/api/v2/jobs/42/", nil, nil)
	if err != nil {
		t.Fatalf("delete with nil target must not fail: %v", err)
	}
	_ = resp.Body.Close()

	if rec.method != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", rec.method)
	}
}

func TestGetRawResponseKeepsContent(t *testing.T) {
	const payload = "  line one\nline two\n  "

	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, payload, &rec)
	r := newTestRequester(srv, nil)

	var out string
	resp, err := r.Get("/api/v2/jobs/42/stdout/", &out, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = resp.Body.Close()

	if out != payload {
		t.Errorf("raw content changed: %q", out)
	}
}
