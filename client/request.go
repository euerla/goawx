package awx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// APIRequest represents the http api communication way.
type APIRequest struct {
	Method   string
	Endpoint string
	Payload  io.Reader
	Headers  http.Header
	Suffix   string
}

// SetHeader sets http header by passing k,v.
func (ar *APIRequest) SetHeader(key string, value string) *APIRequest {
	ar.Headers.Set(key, value)
	return ar
}

// NewAPIRequest news an APIRequest object.
func NewAPIRequest(method string, endpoint string, payload io.Reader) *APIRequest {
	headers := http.Header{}
	var suffix string
	ar := &APIRequest{method, endpoint, payload, headers, suffix}
	return ar
}

type Authenticator interface {
	addAuthenticationHeaders(*http.Request)
}

// BasicAuth represents http basic auth.
type BasicAuth struct {
	Username string
	Password string
}

func (ba *BasicAuth) addAuthenticationHeaders(r *http.Request) {
	r.SetBasicAuth(ba.Username, ba.Password)
}

// TokenAuth represents token authentication
type TokenAuth struct {
	Token string
}

func (ta *TokenAuth) addAuthenticationHeaders(r *http.Request) {
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", ta.Token))
}

// DebugLogger is the minimal logger interface used by Requester debug logging.
type DebugLogger interface {
	Debug(msg string, args ...any)
	DebugPrintf(format string, v ...interface{})
}

// Requester implemented a base http client.
// It supports do POST/GET via an human-readable way,
// in other word, all data is in `application/json` format.
// It also originally supports basic auth.
// For production usage, It would be better to wrapper
// an another rest client on this requester.
type Requester struct {
	Base          string
	Authenticator Authenticator
	Client        *http.Client
	Debug         bool
	Logger        DebugLogger
}

// Do do the actual http request.
func (r *Requester) Do(ar *APIRequest, responseStruct interface{}, options ...interface{}) (*http.Response, error) {
	if ar == nil {
		return nil, fmt.Errorf("request is nil")
	}
	if r.Authenticator == nil {
		return nil, fmt.Errorf("no authenticator configured")
	}

	// Use a local copy instead of assigning to r.Client: writing to the shared
	// Requester would race with concurrent requests on the same instance.
	client := r.Client
	if client == nil {
		client = http.DefaultClient
	}

	if !strings.HasSuffix(ar.Endpoint, "/") && ar.Method != "POST" {
		ar.Endpoint += "/"
	}

	URL, err := url.Parse(r.Base + ar.Endpoint + ar.Suffix)
	if err != nil {
		return nil, err
	}

	for _, o := range options {
		switch v := o.(type) {
		case map[string]string:
			querystring := make(url.Values)
			for key, val := range v {
				querystring.Set(key, val)
			}

			URL.RawQuery = querystring.Encode()
		}
	}

	requestBody := readAndRestoreRequestPayload(ar)

	var req *http.Request
	req, err = http.NewRequest(ar.Method, URL.String(), ar.Payload)
	if err != nil {
		return nil, err
	}

	r.Authenticator.addAuthenticationHeaders(req)

	for k := range ar.Headers {
		req.Header.Add(k, ar.Headers.Get(k))
	}

	r.debugLog("AWX request",
		"method", req.Method,
		"url", req.URL.String(),
		"headers", sanitizeHeaders(req.Header),
		"body", bodyExcerpt(bytes.TrimSpace(requestBody)),
	)

	response, err := client.Do(req)
	if err != nil {
		r.debugLog("AWX request failed",
			"method", req.Method,
			"url", req.URL.String(),
			"error", err,
		)
		return nil, err
	}

	// Non-2xx responses are returned undecoded: CheckResponse needs an unread
	// body to report what the server actually sent.
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		r.debugLogResponse(response)
		return response, nil
	}

	switch responseStruct.(type) {
	case *string:
		return r.ReadRawResponse(response, responseStruct)
	default:
		return r.ReadJSONResponse(response, responseStruct)
	}
}

// ReadRawResponse reads the http raw response and store it into `responseStruct`.
func (r *Requester) ReadRawResponse(response *http.Response, responseStruct interface{}) (*http.Response, error) {
	defer response.Body.Close()

	content, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}

	r.debugLog("AWX response",
		"status", response.Status,
		"statusCode", response.StatusCode,
		"headers", sanitizeHeaders(response.Header),
		"body", bodyExcerpt(bytes.TrimSpace(content)),
	)

	if str, ok := responseStruct.(*string); ok {
		*str = string(content)
	} else {
		return nil, fmt.Errorf("could not cast responseStruct to *string")
	}

	return response, nil
}

// DecodeError is returned when the body of a successful (2xx) response cannot be
// decoded into the expected target type. It carries the status code and an
// excerpt of the raw body, so callers can escalate the mismatch as a permanent
// error instead of matching on strings.
type DecodeError struct {
	StatusCode int
	Body       string
	Err        error
}

// Error keeps the historical message prefix so existing string based checks
// keep working.
func (e *DecodeError) Error() string {
	return fmt.Sprintf("could not decode response body: %v", e.Err)
}

// Unwrap exposes the underlying encoding/json error for errors.Is/errors.As.
func (e *DecodeError) Unwrap() error {
	return e.Err
}

// ReadJSONResponse reads the http raw response and decodes into json.
func (r *Requester) ReadJSONResponse(response *http.Response, responseStruct interface{}) (*http.Response, error) {
	defer response.Body.Close()

	// A nil target means the caller is not interested in the payload, e.g. a
	// DELETE request. Decoding into nil would fail with "json: Unmarshal(nil)".
	if responseStruct == nil {
		r.debugLogResponse(response)
		return response, nil
	}

	// Empty bodies are valid, e.g. for 204 No Content responses.
	if response.StatusCode == http.StatusNoContent {
		r.debugLogResponse(response)
		return response, nil
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return response, err
	}

	// Restore a fresh reader so callers can still inspect the payload, e.g. in
	// tests or when the decode below fails.
	response.Body = io.NopCloser(bytes.NewReader(body))

	trimmed := bytes.TrimSpace(body)

	r.debugLog("AWX response",
		"status", response.Status,
		"statusCode", response.StatusCode,
		"headers", sanitizeHeaders(response.Header),
		"body", bodyExcerpt(trimmed),
	)

	if len(trimmed) == 0 {
		return response, nil
	}

	if err := json.Unmarshal(trimmed, responseStruct); err != nil {
		return response, &DecodeError{
			StatusCode: response.StatusCode,
			Body:       bodyExcerpt(trimmed),
			Err:        err,
		}
	}

	return response, nil
}

// bodyExcerpt limits the raw payload kept in an error so log lines stay
// readable even for large AWX responses.
func bodyExcerpt(body []byte) string {
	const maxExcerpt = 20000
	if len(body) <= maxExcerpt {
		return string(body)
	}

	return string(body[:maxExcerpt]) + "..."
}

// Get performs http get request.
func (r *Requester) Get(endpoint string, responseStruct interface{}, querystring map[string]string) (*http.Response, error) {
	ar := NewAPIRequest("GET", endpoint, nil)
	ar.Suffix = ""
	return r.Do(ar, responseStruct, querystring)
}

// GetJSON performs http get request with json response.
func (r *Requester) GetJSON(endpoint string, responseStruct interface{}, query map[string]string) (*http.Response, error) {
	ar := NewAPIRequest("GET", endpoint, nil)
	ar.SetHeader("Content-Type", "application/json")
	ar.Suffix = ""
	return r.Do(ar, &responseStruct, query)
}

// Post performs http post request.
func (r *Requester) Post(endpoint string, payload io.Reader, responseStruct interface{}, querystring map[string]string) (*http.Response, error) {
	ar := NewAPIRequest("POST", endpoint, payload)
	ar.SetHeader("Content-Type", "application/json")
	ar.Suffix = ""
	return r.Do(ar, &responseStruct, querystring)
}

// PutJSON perform http PUT request with json response
func (r *Requester) PutJSON(endpoint string, payload io.Reader, responseStruct interface{}, querystring map[string]string) (*http.Response, error) {
	ar := NewAPIRequest("PUT", endpoint, payload)
	ar.SetHeader("Content-Type", "application/json")
	ar.Suffix = ""
	return r.Do(ar, &responseStruct, querystring)
}

// PostJSON performs http post request with json response.
func (r *Requester) PostJSON(endpoint string, payload io.Reader, responseStruct interface{}, querystring map[string]string) (*http.Response, error) {
	ar := NewAPIRequest("POST", endpoint, payload)
	ar.SetHeader("Content-Type", "application/json")
	ar.Suffix = ""
	return r.Do(ar, &responseStruct, querystring)
}

// PatchJSON perform http patch request with json response
func (r *Requester) PatchJSON(endpoint string, payload io.Reader, responseStruct interface{}, querystring map[string]string) (*http.Response, error) {
	ar := NewAPIRequest("PATCH", endpoint, payload)
	ar.SetHeader("Content-Type", "application/json")
	ar.Suffix = ""
	return r.Do(ar, &responseStruct, querystring)
}

// Delete performs http Delete request.
func (r *Requester) Delete(endpoint string, responseStruct interface{}, querystring map[string]string) (*http.Response, error) {
	ar := NewAPIRequest("DELETE", endpoint, nil)
	ar.Suffix = ""
	return r.Do(ar, responseStruct, querystring)
}

func (r *Requester) debugLog(msg string, args ...any) {
	if !r.Debug || r.Logger == nil {
		return
	}

	r.Logger.Debug(msg, args...)
}

func (r *Requester) debugLogResponse(response *http.Response) {
	if !r.Debug || r.Logger == nil || response == nil {
		return
	}

	body := []byte(nil)
	if response.Body != nil {
		var err error
		body, err = io.ReadAll(response.Body)
		if err == nil {
			response.Body = io.NopCloser(bytes.NewReader(body))
		}
	}

	r.debugLog("AWX response",
		"status", response.Status,
		"statusCode", response.StatusCode,
		"headers", sanitizeHeaders(response.Header),
		"body", bodyExcerpt(bytes.TrimSpace(body)),
	)
}

func readAndRestoreRequestPayload(ar *APIRequest) []byte {
	if ar == nil || ar.Payload == nil {
		return nil
	}

	body, err := io.ReadAll(ar.Payload)
	if err != nil {
		return nil
	}

	ar.Payload = bytes.NewReader(body)

	return body
}

func sanitizeHeaders(headers http.Header) map[string][]string {
	sanitized := make(map[string][]string, len(headers))
	for key, values := range headers {
		if isSensitiveHeader(key) {
			sanitized[key] = []string{"<redacted>"}
			continue
		}

		copied := make([]string, len(values))
		copy(copied, values)
		sanitized[key] = copied
	}

	return sanitized
}

func isSensitiveHeader(key string) bool {
	switch strings.ToLower(key) {
	case "authorization", "proxy-authorization", "cookie", "set-cookie":
		return true
	default:
		return false
	}
}
