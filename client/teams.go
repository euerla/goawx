package awx

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// TeamService implements awx teams apis.
type TeamService struct {
	client *Client
}

// ListTeamsResponse represents `ListTeams` endpoint response.
type ListTeamsResponse struct {
	Pagination
	Results []*Team `json:"results"`
}

type ListTeamRolesResponse struct {
	Pagination
	Results []*ApplyRole `json:"results"`
}

type ListTeamObjectRolesResponse struct {
	Pagination
	Results []*ObjectRoles `json:"results"`
}

type ListTeamUsersResponse struct {
	Pagination
	Results []*User `json:"results"`
}

const teamsAPIEndpoint = "/api/v2/teams/"

// ListTeams shows list of awx teams.
func (t *TeamService) ListTeams(params map[string]string) ([]*Team, *ListTeamsResponse, error) {
	result := new(ListTeamsResponse)
	resp, err := t.client.Requester.GetJSON(teamsAPIEndpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}

	return result.Results, result, nil
}

func (t *TeamService) ListTeamRoleEntitlements(id int, params map[string]string) ([]*ApplyRole, *ListTeamRolesResponse, error) {
	result := new(ListTeamRolesResponse)
	endpoint := fmt.Sprintf("%s%d/roles/", teamsAPIEndpoint, id)
	resp, err := t.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}
	return result.Results, result, nil
}

func (t *TeamService) GetTeamObjectRoles(id int, params map[string]string, pagination *PaginationRequest) ([]*ApplyRole, *ListTeamRolesResponse, error) {
	endpoint := fmt.Sprintf("%s%d/object_roles/", teamsAPIEndpoint, id)

	if allPagesRequested(pagination) {
		roles, err := paginate(endpoint, params, func(path string, query map[string]string) ([]*ApplyRole, interface{}, error) {
			page := new(ListTeamRolesResponse)
			resp, err := t.client.Requester.GetJSON(path, page, query)
			if err != nil {
				return nil, nil, err
			}

			if err := CheckResponse(resp); err != nil {
				return nil, nil, err
			}

			return page.Results, page.Next, nil
		})
		if err != nil {
			return nil, nil, err
		}

		return roles, nil, nil
	}

	result := new(ListTeamRolesResponse)
	resp, err := t.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}
	return result.Results, result, nil
}

func (t *TeamService) GetTeamUsers(id int, params map[string]string, pagination *PaginationRequest) ([]*User, *ListTeamUsersResponse, error) {
	endpoint := fmt.Sprintf("%s%d/users/", teamsAPIEndpoint, id)

	if allPagesRequested(pagination) {
		users, err := t.getAllTeamUsersPages(endpoint, params)
		if err != nil {
			return nil, nil, err
		}
		return users, nil, nil
	}

	result := new(ListTeamUsersResponse)
	resp, err := t.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}

	return result.Results, result, nil
}

func (t *TeamService) GetTeamAccessList(id int, params map[string]string, pagination *PaginationRequest) ([]*User, *ListTeamUsersResponse, error) {
	endpoint := fmt.Sprintf("%s%d/access_list/", teamsAPIEndpoint, id)

	if allPagesRequested(pagination) {
		users, err := t.getAllTeamUsersPages(endpoint, params)
		if err != nil {
			return nil, nil, err
		}
		return users, nil, nil
	}

	result := new(ListTeamUsersResponse)
	resp, err := t.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, result, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, result, err
	}

	return result.Results, result, nil
}

// AddTeamUser will add the user as member in destination team
func (t *TeamService) AddTeamUser(id int, data map[string]interface{}) error {
	endpoint := fmt.Sprintf("%s%d/users/", teamsAPIEndpoint, id)

	payloadData := withField(data, fieldAssociate)
	validate, status := ValidateParams(payloadData, []string{fieldID, fieldAssociate})
	if !status {
		err := fmt.Errorf("mandatory input arguments are absent: %s", validate)
		return err
	}

	payload, err := json.Marshal(payloadData)
	if err != nil {
		return err
	}
	resp, err := t.client.Requester.PostJSON(endpoint, bytes.NewReader(payload), nil, nil)
	if err != nil {
		return err
	}

	if err := CheckResponse(resp); err != nil {
		return err
	}

	return nil
}

// RemoveTeamUser will remove the user from destination team without deleting the user
func (t *TeamService) RemoveTeamUser(id int, data map[string]interface{}) error {
	endpoint := fmt.Sprintf("%s%d/users/", teamsAPIEndpoint, id)

	payloadData := withField(data, fieldDisassociate)
	validate, status := ValidateParams(payloadData, []string{fieldID, fieldDisassociate})
	if !status {
		err := fmt.Errorf("mandatory input arguments are absent: %s", validate)
		return err
	}

	payload, err := json.Marshal(payloadData)
	if err != nil {
		return err
	}
	resp, err := t.client.Requester.PostJSON(endpoint, bytes.NewReader(payload), nil, nil)
	if err != nil {
		return err
	}

	if err := CheckResponse(resp); err != nil {
		return err
	}

	return nil
}

// GetTeamByID shows the details of a team.
func (t *TeamService) GetTeamByID(id int, params map[string]string) (*Team, error) {
	result := new(Team)
	endpoint := fmt.Sprintf("%s%d/", teamsAPIEndpoint, id)
	resp, err := t.client.Requester.GetJSON(endpoint, result, params)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

// CreateTeam creates an awx team.
func (t *TeamService) CreateTeam(data map[string]interface{}, params map[string]string) (*Team, error) {
	mandatoryFields := []string{fieldName, fieldOrganization}
	validate, status := ValidateParams(data, mandatoryFields)

	if !status {
		err := fmt.Errorf("mandatory input arguments are absent: %s", validate)
		return nil, err
	}

	result := new(Team)
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	resp, err := t.client.Requester.PostJSON(teamsAPIEndpoint, bytes.NewReader(payload), result, params)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

func (t *TeamService) UpdateTeam(id int, data map[string]interface{}, params map[string]string) (*Team, error) {
	result := new(Team)
	endpoint := fmt.Sprintf("%s%d", teamsAPIEndpoint, id)
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	resp, err := t.client.Requester.PatchJSON(endpoint, bytes.NewReader(payload), result, params)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

func (t *TeamService) UpdateTeamRoleEntitlement(id int, data map[string]interface{}, params map[string]string) (interface{}, error) {
	result := new(interface{})
	endpoint := fmt.Sprintf("%s%d/roles/", teamsAPIEndpoint, id)
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	resp, err := t.client.Requester.PostJSON(endpoint, bytes.NewReader(payload), result, params)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

// DeleteTeam delete an awx Team.
func (t *TeamService) DeleteTeam(id int) (*Team, error) {
	result := new(Team)
	endpoint := fmt.Sprintf("%s%d", teamsAPIEndpoint, id)

	resp, err := t.client.Requester.Delete(endpoint, result, nil)
	if err != nil {
		return nil, err
	}

	if err := CheckResponse(resp); err != nil {
		return nil, err
	}

	return result, nil
}

// getAllTeamUsersPages follows the pagination of the team users endpoint.
func (t *TeamService) getAllTeamUsersPages(firstURL string, params map[string]string) ([]*User, error) {
	return paginate(firstURL, params, func(path string, query map[string]string) ([]*User, interface{}, error) {
		page := new(ListTeamUsersResponse)
		resp, err := t.client.Requester.GetJSON(path, page, query)
		if err != nil {
			return nil, nil, err
		}

		if err := CheckResponse(resp); err != nil {
			return nil, nil, err
		}

		return page.Results, page.Next, nil
	})
}
