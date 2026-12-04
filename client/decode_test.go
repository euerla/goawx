package awx

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func int64Ptr(v int64) *int64 { return &v }

func TestJobTemplateExecutionEnvironment(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    *int64
	}{
		{"numeric id", `{"id": 7, "execution_environment": 1}`, int64Ptr(1)},
		{"null", `{"id": 7, "execution_environment": null}`, nil},
		{"absent", `{"id": 7}`, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var jt JobTemplate
			if err := json.Unmarshal([]byte(tt.payload), &jt); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}

			switch {
			case tt.want == nil && jt.ExecutionEnvironment != nil:
				t.Errorf("ExecutionEnvironment = %d, want nil", *jt.ExecutionEnvironment)
			case tt.want != nil && (jt.ExecutionEnvironment == nil || *jt.ExecutionEnvironment != *tt.want):
				t.Errorf("ExecutionEnvironment = %v, want %d", jt.ExecutionEnvironment, *tt.want)
			}
		})
	}
}

func TestGetJobTemplateByIDNumericExecutionEnvironment(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{"id": 7, "name": "deploy", "execution_environment": 3}`, &rec)

	service := &JobTemplateService{client: &Client{Requester: newTestRequester(srv, nil)}}

	jt, err := service.GetJobTemplateByID(7, nil)
	if err != nil {
		t.Fatalf("GetJobTemplateByID: %v", err)
	}
	if jt.ExecutionEnvironment == nil || *jt.ExecutionEnvironment != 3 {
		t.Errorf("ExecutionEnvironment = %v, want 3", jt.ExecutionEnvironment)
	}
}

func TestInventorySourceExecutionEnvironmentNull(t *testing.T) {
	var src InventorySource
	if err := json.Unmarshal([]byte(`{"id": 1, "execution_environment": null}`), &src); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if src.ExecutionEnvironment != nil {
		t.Errorf("ExecutionEnvironment = %d, want nil", *src.ExecutionEnvironment)
	}
}

func TestDoDecodeErrorIsTyped(t *testing.T) {
	var rec recordedRequest
	srv := newRecordingServer(t, http.StatusOK, `{"name": ,}`, &rec)
	r := newTestRequester(srv, nil)

	resp, err := r.GetJSON("/api/v2/job_templates/7/", new(JobTemplate), nil)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected decode error")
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

// intPtr is the int counterpart of int64Ptr.
func intPtr(v int) *int { return &v }

// TestNotificationTemplateOrganizationNumeric is the regression test for the
// field-type bug: AWX sends `organization` as a numeric PK, so a string field
// made ListNotificationTemplates fail with a *DecodeError for any template
// that belongs to an organization.
func TestNotificationTemplateOrganizationNumeric(t *testing.T) {
	var nt NotificationTemplate
	if err := json.Unmarshal([]byte(`{"id": 12, "name": "slack", "organization": 12}`), &nt); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if nt.Organization != 12 {
		t.Errorf("Organization = %d, want 12", nt.Organization)
	}
}

// TestProjectCredentialNumericAndNull covers both wire forms: a numeric PK
// and null. The string field failed on the numeric form.
func TestProjectCredentialNumericAndNull(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    *int
	}{
		{"numeric", `{"id": 6, "credential": 45}`, intPtr(45)},
		{"null", `{"id": 6, "credential": null}`, nil},
		{"absent", `{"id": 6}`, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Project
			if err := json.Unmarshal([]byte(tt.payload), &p); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			switch {
			case tt.want == nil && p.Credential != nil:
				t.Errorf("Credential = %d, want nil", *p.Credential)
			case tt.want != nil && (p.Credential == nil || *p.Credential != *tt.want):
				t.Errorf("Credential = %v, want %d", p.Credential, *tt.want)
			}
		})
	}
}

// TestWorkflowJobUnifiedJobTemplateSingular checks the corrected JSON tag: AWX
// sends `unified_job_template` (singular). With the plural tag the field stayed
// silently 0.
func TestWorkflowJobUnifiedJobTemplateSingular(t *testing.T) {
	var wj WorkflowJob
	if err := json.Unmarshal([]byte(`{"id": 1, "unified_job_template": 42}`), &wj); err != nil {
		t.Fatalf("unmarshal WorkflowJob: %v", err)
	}
	if wj.UnifiedJobTemplate != 42 {
		t.Errorf("WorkflowJob.UnifiedJobTemplate = %d, want 42", wj.UnifiedJobTemplate)
	}

	var wl WorkflowJobLaunch
	if err := json.Unmarshal([]byte(`{"id": 1, "unified_job_template": 42}`), &wl); err != nil {
		t.Fatalf("unmarshal WorkflowJobLaunch: %v", err)
	}
	if wl.UnifiedJobTemplate != 42 {
		t.Errorf("WorkflowJobLaunch.UnifiedJobTemplate = %d, want 42", wl.UnifiedJobTemplate)
	}
}

// TestCredentialTypeMarshalsLowercaseID guards the JSON tag on write: AWX sends
// and expects `id`, so Create/Update must not marshal `ID`.
func TestCredentialTypeMarshalsLowercaseID(t *testing.T) {
	raw, err := json.Marshal(CredentialType{ID: 5, Name: "ssh"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"id":5`) {
		t.Errorf("payload = %s, want \"id\":5", raw)
	}
	if strings.Contains(string(raw), `"ID"`) {
		t.Errorf("payload = %s, must not contain uppercase \"ID\"", raw)
	}

	var ct CredentialType
	if err := json.Unmarshal([]byte(`{"id": 5, "name": "ssh"}`), &ct); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ct.ID != 5 {
		t.Errorf("ID = %d, want 5", ct.ID)
	}
}

// jobTemplateDetailPayload is a trimmed copy of a real AWX job template detail
// response (template 1969). It is shared by the decode regression tests below.
const jobTemplateDetailPayload = `{
    	"id": 1969,
    	"type": "job_template",
    	"name": "MCMP Proxmox: VM Power",
    	"organization": 29,
    	"execution_environment": 2,
    	"ask_execution_environment_on_launch": false,
    	"ask_labels_on_launch": true,
    	"job_slice_pinned_hosts": "",
    	"webhook_service": "",
    	"webhook_credential": null,
    	"prevent_instance_group_fallback": false,
    	"summary_fields": {
    		"execution_environment": {"id": 2, "name": "lhm-default", "image": "capquay.example/awx-ee:2"},
    		"resolved_environment": {"id": 2, "name": "lhm-default", "image": "capquay.example/awx-ee:2"},
    		"survey": {"title": "", "description": ""},
    		"labels": {"count": 0, "results": []},
    		"credentials": [{"id": 707, "name": "vault_pw", "kind": "vault", "cloud": false}]
    	}
    }`

// decodeJobTemplateDetail decodes jobTemplateDetailPayload into a JobTemplate.
func decodeJobTemplateDetail(t *testing.T) JobTemplate {
	t.Helper()

	var jt JobTemplate
	if err := json.Unmarshal([]byte(jobTemplateDetailPayload), &jt); err != nil {
		t.Fatalf("unmarshal real response: %v", err)
	}

	return jt
}

// TestJobTemplateDetailResponseDecodes pins the top-level wire types of a real
// AWX job template detail response. The important part is execution_environment:
// AWX sends a numeric FK id, so the string field of an older client failed here
// with "cannot unmarshal number into Go struct field .execution_environment of
// type string".
func TestJobTemplateDetailResponseDecodes(t *testing.T) {
	jt := decodeJobTemplateDetail(t)

	if jt.ExecutionEnvironment == nil {
		t.Fatal("ExecutionEnvironment is nil, want 2")
	}
	if *jt.ExecutionEnvironment != 2 {
		t.Errorf("ExecutionEnvironment = %d, want 2", *jt.ExecutionEnvironment)
	}
	if jt.Organization != 29 {
		t.Errorf("Organization = %d, want 29", jt.Organization)
	}
	if !jt.AskLabelsOnLaunch {
		t.Error("AskLabelsOnLaunch = false, want true")
	}
	if jt.AskExecutionEnvironmentOnLaunch {
		t.Error("AskExecutionEnvironmentOnLaunch = true, want false")
	}
	if jt.PreventInstanceGroupFallback {
		t.Error("PreventInstanceGroupFallback = true, want false")
	}
}

// TestJobTemplateDetailSummaryFields covers the nested summary_fields of the
// same response, especially the newly added resolved_environment and survey.
func TestJobTemplateDetailSummaryFields(t *testing.T) {
	jt := decodeJobTemplateDetail(t)

	if jt.SummaryFields == nil {
		t.Fatal("SummaryFields is nil")
	}
	if jt.SummaryFields.ExecutionEnvironmentSummary == nil ||
		jt.SummaryFields.ExecutionEnvironmentSummary.ID != 2 {
		t.Errorf("summary execution_environment = %+v, want id 2",
			jt.SummaryFields.ExecutionEnvironmentSummary)
	}
	if jt.SummaryFields.ResolvedEnvironment == nil ||
		jt.SummaryFields.ResolvedEnvironment.ID != 2 {
		t.Errorf("resolved_environment = %+v, want id 2",
			jt.SummaryFields.ResolvedEnvironment)
	}
	if jt.SummaryFields.Survey == nil {
		t.Error("survey is nil, want empty struct")
	}
	if len(jt.SummaryFields.Credentials) != 1 {
		t.Fatalf("credentials = %+v, want one entry", jt.SummaryFields.Credentials)
	}
	if jt.SummaryFields.Credentials[0].ID != 707 {
		t.Errorf("credential id = %d, want 707", jt.SummaryFields.Credentials[0].ID)
	}
	if jt.SummaryFields.Credentials[0].Cloud {
		t.Error("Cloud = true, want false")
	}
}

// TestJobTemplateWebhookFields covers the fields which are empty in the real
// response above. Only non-empty values can prove that the JSON tags match.
func TestJobTemplateWebhookFields(t *testing.T) {
	const payload = `{
    		"id": 1,
    		"job_slice_pinned_hosts": "host-a,host-b",
    		"webhook_service": "github",
    		"webhook_credential": 12,
    		"prevent_instance_group_fallback": true
    	}`

	var jt JobTemplate
	if err := json.Unmarshal([]byte(payload), &jt); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if jt.JobSlicePinnedHosts != "host-a,host-b" {
		t.Errorf("JobSlicePinnedHosts = %q", jt.JobSlicePinnedHosts)
	}
	if jt.WebhookService != "github" {
		t.Errorf("WebhookService = %q, want github", jt.WebhookService)
	}
	if jt.WebhookCredential != float64(12) {
		t.Errorf("WebhookCredential = %v, want 12", jt.WebhookCredential)
	}
	if !jt.PreventInstanceGroupFallback {
		t.Error("PreventInstanceGroupFallback = false, want true")
	}
}

func TestJobLaunchElapsedFloat(t *testing.T) {
	var launch JobLaunch
	if err := json.Unmarshal([]byte(`{"job":55932,"id":55932,"elapsed":0.0}`), &launch); err != nil {
		t.Fatalf("unmarshal JobLaunch: %v", err)
	}

	if launch.Elapsed != 0.0 {
		t.Errorf("Elapsed = %v, want 0.0", launch.Elapsed)
	}
}

func TestJobLaunchElapsedDecimal(t *testing.T) {
	var launch JobLaunch
	if err := json.Unmarshal([]byte(`{"job":55932,"id":55932,"elapsed":12.345}`), &launch); err != nil {
		t.Fatalf("unmarshal JobLaunch: %v", err)
	}

	if launch.Elapsed != 12.345 {
		t.Errorf("Elapsed = %v, want 12.345", launch.Elapsed)
	}
}

func TestEventResCmdStringOrList(t *testing.T) {
	for _, payload := range []string{
		`{"cmd": ["a", "b"]}`,
		`{"cmd": "plain"}`,
		`{"cmd": null}`,
	} {
		var res EventRes
		if err := json.Unmarshal([]byte(payload), &res); err != nil {
			t.Fatalf("unmarshal %s: %v", payload, err)
		}
	}
}
