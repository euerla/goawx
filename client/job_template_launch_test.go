package awx

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newTemplateLaunchServer answers the GET of the job template and the launch POST.
func newTemplateLaunchServer(t *testing.T, templateBody string, requests *[]recordedRequest) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*requests = append(*requests, recordedRequest{
			method: r.Method,
			path:   r.URL.Path,
			body:   string(raw),
		})

		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/job_templates/7/":
			_, _ = io.WriteString(w, templateBody)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/job_templates/7/launch/":
			_, _ = io.WriteString(w, `{"job": 42, "id": 42}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

// TestLaunchWithLabelsNumericExecutionEnvironment is the regression test for the
// production bug: the template detail decodes into a minimal struct, so a
// numeric execution_environment must not break the launch anymore.
func TestLaunchWithLabelsNumericExecutionEnvironment(t *testing.T) {
	var requests []recordedRequest
	srv := newTemplateLaunchServer(t,
		`{"id": 7, "ask_labels_on_launch": true, "execution_environment": 1}`, &requests)

	service := &JobTemplateService{client: &Client{Requester: newTestRequester(srv, nil)}}

	launch, err := service.LaunchWithLabels(7, map[string]interface{}{"limit": "web"}, []int{5}, nil)
	if err != nil {
		t.Fatalf("LaunchWithLabels: %v", err)
	}
	if launch.Job != 42 {
		t.Errorf("Job = %d, want 42", launch.Job)
	}

	if len(requests) != 2 {
		t.Fatalf("requests = %d, want GET template + POST launch", len(requests))
	}
	if !strings.Contains(requests[1].body, `"labels":[5]`) {
		t.Errorf("launch body = %q, want labels", requests[1].body)
	}
}

func TestLaunchWithLabelsDeniedSendsNoLaunch(t *testing.T) {
	var requests []recordedRequest
	srv := newTemplateLaunchServer(t, `{"id": 7, "ask_labels_on_launch": false}`, &requests)

	service := &JobTemplateService{client: &Client{Requester: newTestRequester(srv, nil)}}

	_, err := service.LaunchWithLabels(7, map[string]interface{}{}, []int{5}, nil)
	if !errors.Is(err, ErrLabelsNotPromptedOnLaunch) {
		t.Fatalf("err = %v, want ErrLabelsNotPromptedOnLaunch", err)
	}
	if len(requests) != 1 {
		t.Errorf("requests = %d, a rejected label check must not launch", len(requests))
	}
}

// TestLaunchWithLabelsKeepsDecodeErrorType ensures MCMP can still detect the
// decode failure via errors.As despite the added context.
func TestLaunchWithLabelsKeepsDecodeErrorType(t *testing.T) {
	var requests []recordedRequest
	srv := newTemplateLaunchServer(t, `{"name": ,}`, &requests)

	service := &JobTemplateService{client: &Client{Requester: newTestRequester(srv, nil)}}

	_, err := service.LaunchWithLabels(7, map[string]interface{}{}, []int{5}, nil)
	if err == nil {
		t.Fatal("expected error")
	}

	var decodeErr *DecodeError
	if !errors.As(err, &decodeErr) {
		t.Fatalf("expected *DecodeError in chain, got %T: %v", err, err)
	}
	if !strings.Contains(err.Error(), "job template 7") {
		t.Errorf("error = %v, want template id in message", err)
	}
}

func TestLaunchWithLabelsMissingCapabilityField(t *testing.T) {
	var requests []recordedRequest
	srv := newTemplateLaunchServer(t, `{"id": 7, "execution_environment": null}`, &requests)

	service := &JobTemplateService{client: &Client{Requester: newTestRequester(srv, nil)}}

	_, err := service.LaunchWithLabels(7, map[string]interface{}{}, []int{5}, nil)
	if err == nil {
		t.Fatal("expected error for missing ask_labels_on_launch")
	}
	if len(requests) != 1 {
		t.Errorf("requests = %d, want no launch", len(requests))
	}
}
