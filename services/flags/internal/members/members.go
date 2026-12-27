// Package members asks the identity service whether the caller belongs to an
// organisation, or runs the deployment: through the gateway, as the caller,
// with their token (ADR 0005). It implements flags.Members.
package members

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/onbehalf"
	"github.com/davermorgan/togglenest/libs/go/operator"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/flags/internal/api/identityapi"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// Client asks the identity API at its base URL, like
// http://localhost:8180/api/identity.
type Client struct {
	api *identityapi.ClientWithResponses
}

var _ flags.Members = (*Client)(nil)

// New returns a client for the identity API at baseURL. Calls carry the
// caller's token, kept by onbehalf.Middleware, and the trace.
func New(baseURL string) (*Client, error) {
	httpClient := &http.Client{
		Transport: telemetry.Transport(onbehalf.Transport(nil)),
		Timeout:   5 * time.Second,
	}
	c, err := identityapi.NewClientWithResponses(baseURL, identityapi.WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	return &Client{api: c}, nil
}

// Membership returns the caller's membership of the organisation,
// flags.ErrNotMember or flags.ErrAccountSuspended.
func (c *Client) Membership(ctx context.Context, organisationID uuid.UUID) (flags.Membership, error) {
	res, err := c.api.GetMembershipWithResponse(ctx, organisationID)
	if err != nil {
		return flags.Membership{}, fmt.Errorf("ask identity about membership: %w", err)
	}
	switch {
	case res.JSON200 != nil:
		m := flags.Membership{Role: string(res.JSON200.Role)}
		if s := res.JSON200.OrganisationSuspended; s != nil {
			m.Suspended = *s
		}
		return m, nil
	case res.StatusCode() == http.StatusNotFound:
		return flags.Membership{}, flags.ErrNotMember
	case res.ApplicationproblemJSON403 != nil && res.ApplicationproblemJSON403.Code == "account_suspended":
		return flags.Membership{}, flags.ErrAccountSuspended
	}
	return flags.Membership{}, fmt.Errorf("ask identity about membership: status %d", res.StatusCode())
}

// CheckOperator returns an *operator.Denied, with identity's own reason,
// unless the caller runs the deployment.
func (c *Client) CheckOperator(ctx context.Context) error {
	res, err := c.api.CheckOperatorWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("ask identity about operators: %w", err)
	}
	if res.StatusCode() == http.StatusNoContent {
		return nil
	}
	if p := res.ApplicationproblemJSON403; p != nil {
		d := &operator.Denied{Code: p.Code, Title: p.Title}
		if p.AcrValues != nil {
			d.ACRValues = *p.AcrValues
		}
		return d
	}
	return fmt.Errorf("ask identity about operators: status %d", res.StatusCode())
}
