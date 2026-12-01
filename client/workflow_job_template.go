package awx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// WorkflowJobTemplateService implements awx workflow job template apis.
type WorkflowJobTemplateService struct {
	client *Client
}

// ListWorkflowJobTemplatesResponse represents `ListWorkflowJobTemplate` endpoint response.
type ListWorkflowJobTemplatesResponse struct {
	Pagination
	Results []*WorkflowJobTemplate `json:"results"`
}

const workflowJobTemplateAPIEndpoint = "/api/v2/workflow_job_templates/"

// GetWorkflowJobTemplateByID shows the details of a workflow job template.
func (jt *WorkflowJobTemplateService) GetWorkflowJobTemplateByID(id int, params map[string]string) (*WorkflowJobTemplate, error) {
	result := new(WorkflowJobTemplate)
	endpoint := fmt.Sprintf("%s%d/", workflowJobTemplateAPIEndpoint, id)
	resp, err := jt.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

// ListWorkflowJobTemplates shows a list of workflow job templates.
func (jt *WorkflowJobTemplateService) ListWorkflowJobTemplates(params map[string]string) ([]*WorkflowJobTemplate, *ListWorkflowJobTemplatesResponse, error) {
	result := new(ListWorkflowJobTemplatesResponse)
	resp, err := jt.client.Requester.GetJSON(workflowJobTemplateAPIEndpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}

	return result.Results, result, nil
}

// CreateWorkflowJobTemplate creates a workflow job template
func (jt *WorkflowJobTemplateService) CreateWorkflowJobTemplate(data map[string]interface{}, params map[string]string) (*WorkflowJobTemplate, error) {
	result := new(WorkflowJobTemplate)
	mandatoryFields := []string{fieldName}
	validate, status := ValidateParams(data, mandatoryFields)
	if !status {
		err := fmt.Errorf("mandatory input arguments are absent: %s", validate)
		return nil, err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	resp, err := jt.client.Requester.PostJSON(workflowJobTemplateAPIEndpoint, bytes.NewReader(payload), result, params)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp); err != nil {
		return nil, err
	}
	return result, nil
}

// UpdateWorkflowJobTemplate updates a workflow job template.
func (jt *WorkflowJobTemplateService) UpdateWorkflowJobTemplate(id int, data map[string]interface{}, params map[string]string) (*WorkflowJobTemplate, error) {
	result := new(WorkflowJobTemplate)
	endpoint := fmt.Sprintf("%s%d", workflowJobTemplateAPIEndpoint, id)
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	resp, err := jt.client.Requester.PatchJSON(endpoint, bytes.NewReader(payload), result, params)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp); err != nil {
		return nil, err
	}
	return result, nil
}

// DeleteWorkflowJobTemplate deletes a workflow job template.
func (jt *WorkflowJobTemplateService) DeleteWorkflowJobTemplate(id int) (*WorkflowJobTemplate, error) {
	result := new(WorkflowJobTemplate)
	endpoint := fmt.Sprintf("%s%d", workflowJobTemplateAPIEndpoint, id)

	resp, err := jt.client.Requester.Delete(endpoint, result, nil)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

// Launch a job with the workflow job template.
//
// AWX reports the new workflow job in JobLaunch.ID, not in JobLaunch.Job; use
// JobLaunch.JobID to get the id regardless of the template type.
func (jt *WorkflowJobTemplateService) Launch(id int, data map[string]interface{}, params map[string]string) (*JobLaunch, error) {
	result := new(JobLaunch)
	endpoint := fmt.Sprintf("%s%d/launch/", workflowJobTemplateAPIEndpoint, id)
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	resp, err := jt.client.Requester.PostJSON(endpoint, bytes.NewReader(payload), result, params)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

const workflowJobTemplateLabelsAPIEndpoint = "/api/v2/workflow_job_templates/%d/labels/"

// workflowJobTemplateLabelCheck is the deliberately minimal decode target used by
// LaunchWithLabels. See jobTemplateLabelCheck for the rationale: the label check
// only needs a single field, so it must not depend on the full response shape.
type workflowJobTemplateLabelCheck struct {
	AskLabelsOnLaunch *bool `json:"ask_labels_on_launch"`
}

// getAskLabelsOnLaunch returns ask_labels_on_launch of the given workflow job template.
// Errors are wrapped, but keep the original error in the chain so callers can
// still classify them via errors.As (e.g. *awx.DecodeError).
func (jt *WorkflowJobTemplateService) getAskLabelsOnLaunch(id int) (bool, error) {
	result := new(workflowJobTemplateLabelCheck)
	endpoint := fmt.Sprintf("%s%d/", workflowJobTemplateAPIEndpoint, id)

	resp, err := jt.client.Requester.GetJSON(endpoint, result, nil)
	if err != nil {
		return false, fmt.Errorf("awx: cannot read label capability of workflow job template %d: %w", id, err)
	}

	if err := CheckResponse(resp); err != nil {
		return false, fmt.Errorf("awx: cannot read label capability of workflow job template %d: %w", id, err)
	}

	if result.AskLabelsOnLaunch == nil {
		return false, fmt.Errorf("awx: workflow job template %d response does not contain ask_labels_on_launch", id)
	}

	return *result.AskLabelsOnLaunch, nil
}

// LaunchWithLabels launches a workflow job and applies the given labels.
func (jt *WorkflowJobTemplateService) LaunchWithLabels(id int, data map[string]interface{}, labelIDs []int, params map[string]string) (*JobLaunch, error) {
	if len(labelIDs) > 0 {
		askLabelsOnLaunch, err := jt.getAskLabelsOnLaunch(id)
		if err != nil {
			return nil, err
		}

		if err := EnsureLabelsAllowed(askLabelsOnLaunch, labelIDs); err != nil {
			return nil, err
		}
	}

	return jt.Launch(id, LaunchDataWithLabels(data, labelIDs), params)
}

// LaunchWithLabelsVerified launches a workflow job with the given label IDs without
// re-reading the template. Use it when the caller already knows ask_labels_on_launch.
func (jt *WorkflowJobTemplateService) LaunchWithLabelsVerified(id int, data map[string]interface{}, labelIDs []int, askLabelsOnLaunch bool, params map[string]string) (*JobLaunch, error) {
	if err := EnsureLabelsAllowed(askLabelsOnLaunch, labelIDs); err != nil {
		return nil, err
	}

	return jt.Launch(id, LaunchDataWithLabels(data, labelIDs), params)
}

// ListWorkflowJobTemplatesByLabel shows a list of workflow job templates which are
// tagged with the given label id.
func (jt *WorkflowJobTemplateService) ListWorkflowJobTemplatesByLabel(labelID int, params map[string]string) ([]*WorkflowJobTemplate, *ListWorkflowJobTemplatesResponse, error) {
	return jt.ListWorkflowJobTemplates(withQuery(params, "labels", strconv.Itoa(labelID)))
}

// ListWorkflowJobTemplatesByLabelName shows a list of workflow job templates which
// are tagged with a label with the given name.
func (jt *WorkflowJobTemplateService) ListWorkflowJobTemplatesByLabelName(name string, params map[string]string) ([]*WorkflowJobTemplate, *ListWorkflowJobTemplatesResponse, error) {
	return jt.ListWorkflowJobTemplates(withQuery(params, "labels__name", name))
}

// ListLabelsForWorkflowJobTemplate lists the labels attached to a workflow job template.
func (jt *WorkflowJobTemplateService) ListLabelsForWorkflowJobTemplate(id int, params map[string]string) ([]*Label, *ListLabelsResponse, error) {
	result := new(ListLabelsResponse)
	endpoint := fmt.Sprintf(workflowJobTemplateLabelsAPIEndpoint, id)

	resp, err := jt.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}

	return result.Results, result, nil
}
