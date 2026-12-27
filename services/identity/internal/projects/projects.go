// Package projects asks the flags service to delete what an organisation has
// there: through the gateway, as the operator removing it, with their token
// (ADR 0005, ADR 0030). It implements accounts.Projects.
package projects

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/onbehalf"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api/flagsapi"
)

// Client asks the flags API at its base URL, like
// http://localhost:8180/api/flags.
type Client struct {
	api *flagsapi.ClientWithResponses
}

var _ accounts.Projects = (*Client)(nil)

// New returns a client for the flags API at baseURL. Calls carry the
// caller's token, kept by onbehalf.Middleware, and the trace.
func New(baseURL string) (*Client, error) {
	httpClient := &http.Client{
		Transport: telemetry.Transport(onbehalf.Transport(nil)),
		// An organisation can have a lot to delete, but this is still under
		// the function's own limit.
		Timeout: 10 * time.Second,
	}
	c, err := flagsapi.NewClientWithResponses(baseURL, flagsapi.WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	return &Client{api: c}, nil
}

// Remove deletes the organisation's projects, flags and SDK keys. Doing it
// again is fine.
func (c *Client) Remove(ctx context.Context, organisationID uuid.UUID, reason string) error {
	res, err := c.api.RemoveOrganisationWithResponse(ctx, organisationID, flagsapi.RemoveOrganisationJSONRequestBody{Reason: reason})
	if err != nil {
		return fmt.Errorf("ask flags to remove an organisation: %w", err)
	}
	if res.StatusCode() != http.StatusNoContent {
		return fmt.Errorf("ask flags to remove an organisation: status %d", res.StatusCode())
	}
	return nil
}
