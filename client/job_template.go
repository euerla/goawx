package awx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// JobTemplateService implements awx job template apis.
type JobTemplateService struct {
	client *Client
}

// ListJobTemplatesResponse represents `ListJobTemplates` endpoint response.
type ListJobTemplatesResponse struct {
	Pagination
	Results []*JobTemplate `json:"results"`
}

const jobTemplateAPIEndpoint = "/api/v2/job_templates/"

// GetJobTemplateByID shows the details of a job template.
func (jt *JobTemplateService) GetJobTemplateByID(id int, params map[string]string) (*JobTemplate, error) {
	result := new(JobTemplate)
	endpoint := fmt.Sprintf("%s%d/", jobTemplateAPIEndpoint, id)
	resp, err := jt.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

// ListJobTemplates shows a list of job templates.
func (jt *JobTemplateService) ListJobTemplates(params map[string]string) ([]*JobTemplate, *ListJobTemplatesResponse, error) {
	result := new(ListJobTemplatesResponse)
	resp, err := jt.client.Requester.GetJSON(jobTemplateAPIEndpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}

	return result.Results, result, nil
}

// Launch lauchs a job with the job template.
func (jt *JobTemplateService) Launch(id int, data map[string]interface{}, params map[string]string) (*JobLaunch, error) {
	result := new(JobLaunch)
	endpoint := fmt.Sprintf("%s%d/launch/", jobTemplateAPIEndpoint, id)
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

	// in case invalid job id return
	if result.Job == 0 {
		return nil, errors.New("invalid job id 0")
	}

	return result, nil
}

const jobTemplateLabelsAPIEndpoint = "/api/v2/job_templates/%d/labels/"

// jobTemplateLabelCheck is the deliberately minimal decode target used by
// LaunchWithLabels. The label pre-check only needs a single field, so decoding
// the full JobTemplate here is unnecessary and makes every launch fail as soon
// as AWX changes the type of an unrelated field (e.g. execution_environment
// becoming a numeric FK id instead of a string).
type jobTemplateLabelCheck struct {
	AskLabelsOnLaunch *bool `json:"ask_labels_on_launch"`
}

// getAskLabelsOnLaunch returns ask_labels_on_launch of the given job template.
// Errors are wrapped, but keep the original error in the chain so callers can
// still classify them via errors.As (e.g. *awx.DecodeError).
func (jt *JobTemplateService) getAskLabelsOnLaunch(id int) (bool, error) {
	result := new(jobTemplateLabelCheck)
	endpoint := fmt.Sprintf("%s%d/", jobTemplateAPIEndpoint, id)

	resp, err := jt.client.Requester.GetJSON(endpoint, result, nil)
	if err != nil {
		return false, fmt.Errorf("awx: cannot read label capability of job template %d: %w", id, err)
	}

	if err := CheckResponse(resp); err != nil {
		return false, fmt.Errorf("awx: cannot read label capability of job template %d: %w", id, err)
	}

	// AWX always sends the field on job template detail. If it is missing the
	// response is not trustworthy enough to allow or deny labels silently.
	if result.AskLabelsOnLaunch == nil {
		return false, fmt.Errorf("awx: job template %d response does not contain ask_labels_on_launch", id)
	}

	return *result.AskLabelsOnLaunch, nil
}

// LaunchWithLabels launches a job template and applies the given label IDs to the launch data.
// If label IDs are provided, it verifies that labels are allowed on launch for the template.
// It returns the launched job details or an error.
func (jt *JobTemplateService) LaunchWithLabels(id int, data map[string]interface{}, labelIDs []int, params map[string]string) (*JobLaunch, error) {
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

// LaunchWithLabelsVerified launches a job template with the given label IDs without
// re-reading the template. Use it when the caller already knows ask_labels_on_launch,
// e.g. because the template was fetched while building the launch request. This keeps
// the launch path free of any additional decode dependency.
func (jt *JobTemplateService) LaunchWithLabelsVerified(id int, data map[string]interface{}, labelIDs []int, askLabelsOnLaunch bool, params map[string]string) (*JobLaunch, error) {
	if err := EnsureLabelsAllowed(askLabelsOnLaunch, labelIDs); err != nil {
		return nil, err
	}

	return jt.Launch(id, LaunchDataWithLabels(data, labelIDs), params)
}

// ListJobTemplatesByLabel lists job templates associated with the given label ID.
// It passes params to the list request and returns the matching templates, the list response,
// and any request error.
func (jt *JobTemplateService) ListJobTemplatesByLabel(labelID int, params map[string]string) ([]*JobTemplate, *ListJobTemplatesResponse, error) {
	return jt.ListJobTemplates(withQuery(params, "labels", strconv.Itoa(labelID)))
}

// ListJobTemplatesByLabelName lists job templates associated with the label name.
// It forwards name and params to the list request and returns templates, response, and error.
func (jt *JobTemplateService) ListJobTemplatesByLabelName(name string, params map[string]string) ([]*JobTemplate, *ListJobTemplatesResponse, error) {
	return jt.ListJobTemplates(withQuery(params, "labels__name", name))
}

// ListLabelsForJobTemplate returns labels for a job template, the list response, and any error.
func (jt *JobTemplateService) ListLabelsForJobTemplate(id int, params map[string]string) ([]*Label, *ListLabelsResponse, error) {
	result := new(ListLabelsResponse)
	endpoint := fmt.Sprintf(jobTemplateLabelsAPIEndpoint, id)

	resp, err := jt.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}

	return result.Results, result, nil
}

// CreateJobTemplate creates a job template
func (jt *JobTemplateService) CreateJobTemplate(data map[string]interface{}, params map[string]string) (*JobTemplate, error) {
	result := new(JobTemplate)
	mandatoryFields := []string{fieldName, "job_type", fieldInventory, "project"}
	validate, status := ValidateParams(data, mandatoryFields)
	if !status {
		err := fmt.Errorf("mandatory input arguments are absent: %s", validate)
		return nil, err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	resp, err := jt.client.Requester.PostJSON(jobTemplateAPIEndpoint, bytes.NewReader(payload), result, params)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp); err != nil {
		return nil, err
	}
	return result, nil
}

// UpdateJobTemplate updates a job template
func (jt *JobTemplateService) UpdateJobTemplate(id int, data map[string]interface{}, params map[string]string) (*JobTemplate, error) {
	result := new(JobTemplate)
	endpoint := fmt.Sprintf("%s%d", jobTemplateAPIEndpoint, id)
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

// DeleteJobTemplate deletes a job template
func (jt *JobTemplateService) DeleteJobTemplate(id int) (*JobTemplate, error) {
	result := new(JobTemplate)
	endpoint := fmt.Sprintf("%s%d", jobTemplateAPIEndpoint, id)

	resp, err := jt.client.Requester.Delete(endpoint, result, nil)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

// DisAssociateCredentials remove Credentials form an awx job template
func (jt *JobTemplateService) DisAssociateCredentials(id int, data map[string]interface{}, params map[string]string) (*JobTemplate, error) {
	result := new(JobTemplate)
	endpoint := fmt.Sprintf("%s%d/credentials/", jobTemplateAPIEndpoint, id)

	payloadData := withField(data, fieldDisassociate)
	validate, status := ValidateParams(payloadData, []string{fieldID})
	if !status {
		err := fmt.Errorf("mandatory input arguments are absent: %s", validate)
		return nil, err
	}

	payload, err := json.Marshal(payloadData)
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

// AssociateCredentials  adding credentials to JobTemplate.
func (jt *JobTemplateService) AssociateCredentials(id int, data map[string]interface{}, params map[string]string) (*JobTemplate, error) {
	result := new(JobTemplate)
	endpoint := fmt.Sprintf("%s%d/credentials/", jobTemplateAPIEndpoint, id)

	payloadData := withField(data, fieldAssociate)
	validate, status := ValidateParams(payloadData, []string{fieldID})
	if !status {
		err := fmt.Errorf("mandatory input arguments are absent: %s", validate)
		return nil, err
	}

	payload, err := json.Marshal(payloadData)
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
