package syrvecloud

import (
	"context"

	"github.com/google/uuid"
)

// UUID is the identifier type used by the generated Syrve Cloud contracts.
type UUID = uuid.UUID

// OrganizationsRequest contains optional filters for GetOrganizations.
type OrganizationsRequest = V1OrganizationsJSONRequestBody

// OrganizationsResponse contains the organizations visible to the API key.
type OrganizationsResponse = IikoTransportPublicApiContractsOrganizationsGetOrganizationsResponse

// OrganizationsSettingsRequest contains optional filters and settings selectors.
type OrganizationsSettingsRequest = V1OrganizationsSettingsJSONRequestBody

// OrganizationsSettingsResponse contains settings for the selected organizations.
type OrganizationsSettingsResponse = IikoTransportPublicApiContractsOrganizationsOrganizationsSettingsResponse

// GetOrganizations calls POST /api/1/organizations. A nil request sends {}.
// A nil timeoutSeconds uses 15 seconds. The Connection supplies Authorization.
func (c *Connection) GetOrganizations(ctx context.Context, request *OrganizationsRequest, timeoutSeconds *int) (*OrganizationsResponse, error) {
	seconds, err := requestTimeout(timeoutSeconds)
	if err != nil {
		return nil, err
	}
	var body OrganizationsRequest
	if request != nil {
		body = *request
	}
	resp, err := c.V1OrganizationsWithResponse(ctx, &V1OrganizationsParams{Timeout: &seconds}, body)
	if err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, responseError("POST /api/1/organizations", resp.StatusCode())
	}
	return resp.JSON200, nil
}

// GetOrganizationsSettings calls POST /api/1/organizations/settings. A nil
// request sends {}. Pass OrganizationIds to select the organizations by ID.
// A nil timeoutSeconds uses 15 seconds. The Connection supplies Authorization.
func (c *Connection) GetOrganizationsSettings(ctx context.Context, request *OrganizationsSettingsRequest, timeoutSeconds *int) (*OrganizationsSettingsResponse, error) {
	seconds, err := requestTimeout(timeoutSeconds)
	if err != nil {
		return nil, err
	}
	var body OrganizationsSettingsRequest
	if request != nil {
		body = *request
	}
	resp, err := c.V1OrganizationsSettingsWithResponse(ctx, &V1OrganizationsSettingsParams{Timeout: &seconds}, body)
	if err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, responseError("POST /api/1/organizations/settings", resp.StatusCode())
	}
	return resp.JSON200, nil
}
