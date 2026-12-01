package awx

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func newResponse(status int, statusText, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     statusText,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestCheckResponseStatusBoundaries(t *testing.T) {
	tests := []struct {
		status  int
		wantErr bool
	}{
		{200, false},
		{201, false},
		{204, false},
		{299, false},
		{300, true},
		{400, true},
		{404, true},
		{500, true},
	}

	for _, tt := range tests {
		resp := newResponse(tt.status, "", "")
		err := CheckResponse(resp)
		// CheckResponse only closes the body of error responses; the test double
		// is a NopCloser, but closing it keeps the ownership explicit.
		_ = resp.Body.Close()

		if gotErr := err != nil; gotErr != tt.wantErr {
			t.Errorf("status %d: err = %v, wantErr %v", tt.status, err, tt.wantErr)
		}
	}
}

func TestCheckResponseNil(t *testing.T) {
	if err := CheckResponse(nil); err == nil {
		t.Fatal("expected error for nil response")
	}
}

func TestCheckResponseErrorFields(t *testing.T) {
	const rawBody = `{"detail":"Not found."}`

	resp := newResponse(404, "404 Not Found", "  "+rawBody+"\n")

	err := CheckResponse(resp)
	_ = resp.Body.Close()

	var awxErr *AWXError
	if !errors.As(err, &awxErr) {
		t.Fatalf("expected *AWXError, got %T", err)
	}

	if awxErr.StatusCode != 404 {
		t.Errorf("StatusCode = %d", awxErr.StatusCode)
	}
	if awxErr.Body != rawBody {
		t.Errorf("Body = %q, want %q", awxErr.Body, rawBody)
	}

	wantMessage := "AWX API responded with HTTP 404 (404 Not Found): " + rawBody
	if awxErr.Message != wantMessage {
		t.Errorf("Message = %q, want %q", awxErr.Message, wantMessage)
	}
}

func TestCheckResponseEmptyBodyHasNoColon(t *testing.T) {
	resp := newResponse(404, "404 Not Found", "   ")
	err := CheckResponse(resp)
	_ = resp.Body.Close()

	if err == nil {
		t.Fatal("expected error")
	}

	want := "AWX API responded with HTTP 404 (404 Not Found)"
	if err.Error() != want {
		t.Errorf("Message = %q, want %q", err.Error(), want)
	}
}

func TestCheckResponseRestoresBody(t *testing.T) {
	resp := newResponse(500, "500 Internal Server Error", "boom")

	if err := CheckResponse(resp); err == nil {
		t.Fatal("expected error")
	}

	again, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("body not readable after CheckResponse: %v", err)
	}
	if string(again) != "boom" {
		t.Errorf("body = %q, want %q", again, "boom")
	}
}

type closeTrackingBody struct {
	io.Reader
	closed bool
}

func (b *closeTrackingBody) Close() error {
	b.closed = true
	return nil
}

func TestCheckResponseClosesBody(t *testing.T) {
	body := &closeTrackingBody{Reader: strings.NewReader("boom")}
	resp := &http.Response{StatusCode: 500, Status: "500 Internal Server Error", Body: body}

	if err := CheckResponse(resp); err == nil {
		t.Fatal("expected error")
	}
	if !body.closed {
		t.Error("CheckResponse must close the original body to release the connection")
	}
}
