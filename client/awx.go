package awx

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// AWXError represents an error from the AWX API, including the HTTP status code.
type AWXError struct {
	StatusCode int
	Body       string
	Message    string
}

func (e *AWXError) Error() string {
	return e.Message
}

// AWX represents awx api endpoints with services, and using
// client to communicate with awx server.
type AWX struct {
	client *Client

	ApplicationService                              *ApplicationService
	ExecutionEnvironmentsService                    *ExecutionEnvironmentsService
	PingService                                     *PingService
	InventoriesService                              *InventoriesService
	JobService                                      *JobService
	WorkflowJobService                              *WorkflowJobService
	JobTemplateService                              *JobTemplateService
	JobTemplateNotificationTemplatesService         *JobTemplateNotificationTemplatesService
	ProjectService                                  *ProjectService
	ProjectUpdatesService                           *ProjectUpdatesService
	UserService                                     *UserService
	GroupService                                    *GroupService
	HostService                                     *HostService
	CredentialsService                              *CredentialsService
	CredentialTypeService                           *CredentialTypeService
	CredentialInputSourceService                    *CredentialInputSourceService
	InventorySourcesService                         *InventorySourcesService
	InventorySourcesSchedulesService                *InventorySourcesSchedulesService
	InventoryGroupService                           *InventoryGroupService
	InstanceGroupsService                           *InstanceGroupsService
	NotificationTemplatesService                    *NotificationTemplatesService
	OrganizationsService                            *OrganizationsService
	ScheduleService                                 *SchedulesService
	SettingService                                  *SettingService
	TeamService                                     *TeamService
	WorkflowJobTemplateScheduleService              *WorkflowJobTemplateScheduleService
	WorkflowJobTemplateService                      *WorkflowJobTemplateService
	WorkflowJobTemplateNodeService                  *WorkflowJobTemplateNodeService
	WorkflowJobTemplateNodeAlwaysService            *WorkflowJobTemplateNodeStepService
	WorkflowJobTemplateNodeFailureService           *WorkflowJobTemplateNodeStepService
	WorkflowJobTemplateNodeSuccessService           *WorkflowJobTemplateNodeStepService
	WorkflowJobTemplateNotificationTemplatesService *WorkflowJobTemplateNotificationTemplatesService
	WorkflowJobNodeService                          *WorkflowJobNodeService
	InventoryUpdatesService                         *InventoryUpdatesService
	SystemJobsService                               *SystemJobsService
	WorkflowApprovalsService                        *WorkflowApprovalsService
	LabelService                                    *LabelService
	InstancesService                                *InstancesService
}

// Client implement http client.
type Client struct {
	BaseURL   string
	Requester *Requester
}

// CheckResponse do http response check, and return err if not in [200, 300).
func CheckResponse(resp *http.Response) error {
	if resp == nil {
		return fmt.Errorf("response is nil")
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	bodyStr := ""
	if resp.Body != nil {
		bodyBytes, err := io.ReadAll(resp.Body)
		// The original body is tied to the underlying connection and must be
		// closed, otherwise the connection never returns to the pool.
		_ = resp.Body.Close()
		if err == nil {
			bodyStr = strings.TrimSpace(string(bodyBytes))
			// Restore a fresh reader so callers can still inspect the payload.
			resp.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		}
	}

	// A clean error message without headers or cookie information
	msg := fmt.Sprintf("AWX API responded with HTTP %d (%s)", resp.StatusCode, resp.Status)
	if bodyStr != "" {
		msg = fmt.Sprintf("%s: %s", msg, bodyStr)
	}

	return &AWXError{
		StatusCode: resp.StatusCode,
		Body:       bodyStr,
		Message:    msg,
	}
}

// ValidateParams is to validate the input to use the services.
func ValidateParams(data map[string]interface{}, mandatoryFields []string) (notfound []string, status bool) {
	status = true
	for _, key := range mandatoryFields {
		_, exists := data[key]

		if !exists {
			notfound = append(notfound, key)
			status = false
		}
	}
	return notfound, status
}

// withField returns a copy of data with key set to true.
//
// Associate and disassociate calls add a marker field to the payload. They must
// not modify the caller's map: it is often reused for a later, different
// request and would then carry a stale marker.
func withField(data map[string]interface{}, key string) map[string]interface{} {
	merged := make(map[string]interface{}, len(data)+1)
	for k, v := range data {
		merged[k] = v
	}
	merged[key] = true

	return merged
}

// allPagesRequested reports whether the caller asked for every result page. A
// nil request means "first page only".
func allPagesRequested(p *PaginationRequest) bool {
	return p != nil && p.AllPages != nil && *p.AllPages
}

// paginate follows the AWX pagination links starting at firstPath and returns
// all accumulated entries. fetch returns the entries of a single page together
// with the `next` link reported by that page.
func paginate[T any](
	firstPath string,
	params map[string]string,
	fetch func(path string, params map[string]string) ([]T, interface{}, error),
) ([]T, error) {
	results := make([]T, 0)

	path, query := firstPath, params
	for {
		entries, next, err := fetch(path, query)
		if err != nil {
			return nil, err
		}
		results = append(results, entries...)

		nextPath, nextQuery, ok := nextPageFrom(next)
		if !ok {
			return results, nil
		}
		path, query = nextPath, nextQuery
	}
}

// NewAWX news an awx handler with basic auth support, you could customize the http
// transport by passing custom client.
func NewAWX(baseURL, userName, passwd string, client *http.Client) (*AWX, error) {
	return NewAWXWithLogger(baseURL, userName, passwd, client, false, nil)
}

// NewAWXWithLogger creates an AWX handler with optional debug logging.
func NewAWXWithLogger(baseURL, userName, passwd string, client *http.Client, debug bool, logger DebugLogger) (*AWX, error) {
	r := &Requester{
		Base:          baseURL,
		Authenticator: &BasicAuth{Username: userName, Password: passwd},
		Client:        client,
		Debug:         debug,
		Logger:        logger,
	}
	if r.Client == nil {
		r.Client = http.DefaultClient
	}

	awxClient := &Client{
		BaseURL:   baseURL,
		Requester: r,
	}

	newAWX := newAWX(awxClient)

	// test the connection and return and error if there's an issue
	_, err := newAWX.PingService.Ping()
	if err != nil {
		return nil, err
	}

	return newAWX, nil
}

// NewAWXToken creates an AWX handler with token support.
func NewAWXToken(baseURL, token string, client *http.Client) (*AWX, error) {
	return NewAWXTokenWithLogger(baseURL, token, client, false, nil)
}

// NewAWXTokenWithLogger creates an AWX handler with token support and optional debug logging.
func NewAWXTokenWithLogger(baseURL, token string, client *http.Client, debug bool, logger DebugLogger) (*AWX, error) {
	r := &Requester{
		Base:          baseURL,
		Authenticator: &TokenAuth{Token: token},
		Client:        client,
		Debug:         debug,
		Logger:        logger,
	}
	if r.Client == nil {
		r.Client = http.DefaultClient
	}

	awxClient := &Client{
		BaseURL:   baseURL,
		Requester: r,
	}

	newAWX := newAWX(awxClient)

	// test the connection and return and error if there's an issue
	_, err := newAWX.PingService.Ping()
	if err != nil {
		return nil, err
	}

	return newAWX, nil
}

// newAWXNews the AWX handler and wires all services to the given client.
func newAWX(c *Client) *AWX {
	awx := &AWX{client: c}

	awx.initAccessServices(c)
	awx.initInventoryServices(c)
	awx.initAutomationServices(c)
	awx.initWorkflowServices(c)

	return awx
}

// initAccessServices wires the services for users, teams, organizations,
// credentials and settings.
func (a *AWX) initAccessServices(c *Client) {
	a.ApplicationService = &ApplicationService{client: c}
	a.UserService = &UserService{client: c}
	a.TeamService = &TeamService{client: c}
	a.OrganizationsService = &OrganizationsService{client: c}
	a.CredentialsService = &CredentialsService{client: c}
	a.CredentialTypeService = &CredentialTypeService{client: c}
	a.CredentialInputSourceService = &CredentialInputSourceService{client: c}
	a.SettingService = &SettingService{client: c}
	a.PingService = &PingService{client: c}
}

// initInventoryServices wires the services for inventories, hosts and runtimes.
func (a *AWX) initInventoryServices(c *Client) {
	a.InventoriesService = &InventoriesService{client: c}
	a.InventorySourcesService = &InventorySourcesService{client: c}
	a.InventorySourcesSchedulesService = &InventorySourcesSchedulesService{client: c}
	a.InventoryGroupService = &InventoryGroupService{client: c}
	a.GroupService = &GroupService{client: c}
	a.HostService = &HostService{client: c}
	a.InstanceGroupsService = &InstanceGroupsService{client: c}
	a.ExecutionEnvironmentsService = &ExecutionEnvironmentsService{client: c}
	a.InstancesService = &InstancesService{client: c}
	a.LabelService = &LabelService{client: c}
}

// initAutomationServices wires the services for projects and jobs.
func (a *AWX) initAutomationServices(c *Client) {
	a.ProjectService = &ProjectService{client: c}
	a.ProjectUpdatesService = &ProjectUpdatesService{client: c}
	a.JobService = &JobService{client: c}
	a.JobTemplateService = &JobTemplateService{client: c}
	a.JobTemplateNotificationTemplatesService = &JobTemplateNotificationTemplatesService{client: c}
	a.InventoryUpdatesService = &InventoryUpdatesService{client: c}
	a.SystemJobsService = &SystemJobsService{client: c}
	a.WorkflowApprovalsService = &WorkflowApprovalsService{client: c}
	a.ScheduleService = &SchedulesService{client: c}
	a.NotificationTemplatesService = &NotificationTemplatesService{client: c}
}

// initWorkflowServices wires the services for workflow templates, nodes and jobs.
func (a *AWX) initWorkflowServices(c *Client) {
	a.WorkflowJobService = &WorkflowJobService{client: c}
	a.WorkflowJobTemplateService = &WorkflowJobTemplateService{client: c}
	a.WorkflowJobTemplateScheduleService = &WorkflowJobTemplateScheduleService{client: c}
	a.WorkflowJobTemplateNodeService = &WorkflowJobTemplateNodeService{client: c}
	a.WorkflowJobTemplateNodeSuccessService = &WorkflowJobTemplateNodeStepService{
		endpoint: fmt.Sprintf("%s%s", workflowJobTemplateNodeAPIEndpoint, "%d/success_nodes/"),
		client:   c,
	}
	a.WorkflowJobTemplateNodeFailureService = &WorkflowJobTemplateNodeStepService{
		endpoint: fmt.Sprintf("%s%s", workflowJobTemplateNodeAPIEndpoint, "%d/failure_nodes/"),
		client:   c,
	}
	a.WorkflowJobTemplateNodeAlwaysService = &WorkflowJobTemplateNodeStepService{
		endpoint: fmt.Sprintf("%s%s", workflowJobTemplateNodeAPIEndpoint, "%d/always_nodes/"),
		client:   c,
	}
	a.WorkflowJobTemplateNotificationTemplatesService = &WorkflowJobTemplateNotificationTemplatesService{client: c}
	a.WorkflowJobNodeService = &WorkflowJobNodeService{client: c}
}
