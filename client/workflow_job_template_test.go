package awx

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newWorkflowLaunchServer(t *testing.T, templateBody string, requests *[]recordedRequest) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*requests = append(*requests, recordedRequest{method: r.Method, path: r.URL.Path, body: string(raw)})

		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/workflow_job_templates/9/":
			_, _ = io.WriteString(w, templateBody)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/workflow_job_templates/9/launch/":
			_, _ = io.WriteString(w, `{"id": 77, "type": "workflow_job", "status": "pending"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestWorkflowLaunchWithLabelsNumericSummaryField(t *testing.T) {
	var requests []recordedRequest
	// A numeric summary_fields.execution_environment must not affect the launch
	// pre-check anymore, because the check decodes into a minimal struct.
	srv := newWorkflowLaunchServer(t,
		`{"id": 9, "ask_labels_on_launch": true, "summary_fields": {"execution_environment": 1}}`,
		&requests)

	service := &WorkflowJobTemplateService{client: &Client{Requester: newTestRequester(srv, nil)}}

	launch, err := service.LaunchWithLabels(9, map[string]interface{}{}, []int{5}, nil)
	if err != nil {
		t.Fatalf("LaunchWithLabels: %v", err)
	}
	if launch.ID != 77 {
		t.Errorf("ID = %d, want 77 (workflow launches report the job id in ID, not Job)", launch.ID)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want GET template + POST launch", len(requests))
	}
}
