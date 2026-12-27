package httpapi

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/flags/internal/api"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// What operators can see in the admin console (ADR 0029). NewHandler has
// checked that the caller is one.

func (s *server) ListAnyProjects(ctx context.Context, req api.ListAnyProjectsRequestObject) (api.ListAnyProjectsResponseObject, error) {
	limit, cursor := page(req.Params.Limit, req.Params.Cursor, 50)
	ps, err := s.svc.AnyProjects(ctx, req.Params.OrganisationId, limit, cursor)
	if errors.Is(err, flags.ErrInvalidCursor) {
		return api.ListAnyProjects400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(invalidCursor())}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListAnyProjects200JSONResponse{Items: make([]api.Project, 0, len(ps.Items)), NextCursor: nextCursor(ps.NextCursor)}
	for _, p := range ps.Items {
		out.Items = append(out.Items, project(p))
	}
	return out, nil
}

// flagSummary leaves out a flag's values and rules: they're the customer's.
func flagSummary(f flags.Flag) api.FlagSummary {
	on := []string{}
	for env, set := range f.Environments {
		if set.Enabled {
			on = append(on, env)
		}
	}
	slices.Sort(on)
	return api.FlagSummary{Key: f.Key, Name: f.Name, Type: api.FlagType(f.Type), EnabledIn: on, UpdatedAt: f.UpdatedAt}
}

func (s *server) ListAnyFlags(ctx context.Context, req api.ListAnyFlagsRequestObject) (api.ListAnyFlagsResponseObject, error) {
	limit, cursor := page(req.Params.Limit, req.Params.Cursor, 50)
	fs, err := s.svc.AnyFlags(aboutProject(ctx, req.ProjectId), req.ProjectId, limit, cursor)
	switch {
	case errors.Is(err, flags.ErrNotFound):
		return api.ListAnyFlags404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	case errors.Is(err, flags.ErrInvalidCursor):
		return api.ListAnyFlags400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(invalidCursor())}, nil
	case err != nil:
		return nil, err
	}
	out := api.ListAnyFlags200JSONResponse{Items: make([]api.FlagSummary, 0, len(fs.Items)), NextCursor: nextCursor(fs.NextCursor)}
	for _, f := range fs.Items {
		out.Items = append(out.Items, flagSummary(f))
	}
	return out, nil
}

func (s *server) ListAnySdkKeys(ctx context.Context, req api.ListAnySdkKeysRequestObject) (api.ListAnySdkKeysResponseObject, error) {
	ks, err := s.svc.AnySDKKeys(aboutProject(ctx, req.ProjectId), req.ProjectId)
	if errors.Is(err, flags.ErrNotFound) {
		return api.ListAnySdkKeys404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListAnySdkKeys200JSONResponse{Items: make([]api.SdkKey, 0, len(ks))}
	for _, k := range ks {
		out.Items = append(out.Items, sdkKeyOut(k))
	}
	return out, nil
}

func (s *server) GetUsage(ctx context.Context, req api.GetUsageRequestObject) (api.GetUsageResponseObject, error) {
	u, err := s.svc.Usage(ctx, req.Params.OrganisationId)
	if err != nil {
		return nil, err
	}
	return api.GetUsage200JSONResponse{WithProject: u.WithProject, WithSdkKey: u.WithSDKKey, Evaluating: u.Evaluating}, nil
}

func (s *server) CountEvaluations(ctx context.Context, req api.CountEvaluationsRequestObject) (api.CountEvaluationsResponseObject, error) {
	days := 7
	if req.Params.Days != nil {
		days = *req.Params.Days
	}
	from, to, counts, err := s.svc.EvaluationCounts(ctx, req.Params.By == api.CountEvaluationsParamsByProject, days)
	if err != nil {
		return nil, err
	}
	out := api.CountEvaluations200JSONResponse{From: openapi_types.Date{Time: from}, To: openapi_types.Date{Time: to}, Items: make([]api.EvaluationCount, 0, len(counts))}
	for _, c := range counts {
		item := api.EvaluationCount{
			OrganisationId: c.OrganisationID, Requests: c.Single + c.Bulk, Single: c.Single, Bulk: c.Bulk,
			Unchanged: c.Unchanged, Refused: c.Refused, Previous: c.Previous, Days: c.Days,
		}
		if c.Project != nil {
			item.Project = &struct {
				Id   uuid.UUID `json:"id"`
				Name string    `json:"name"`
			}{c.Project.ID, c.Project.Name}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// FindSdkKey never logs the secret, nor says anything of it in an error.
func (s *server) FindSdkKey(ctx context.Context, req api.FindSdkKeyRequestObject) (api.FindSdkKeyResponseObject, error) {
	k, p, err := s.svc.FindSDKKey(ctx, req.Body.Secret)
	if errors.Is(err, flags.ErrNotFound) {
		return api.FindSdkKey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.FindSdkKey200JSONResponse{Key: sdkKeyOut(k), Project: project(p)}, nil
}

func (s *server) RevokeAnySdkKey(ctx context.Context, req api.RevokeAnySdkKeyRequestObject) (api.RevokeAnySdkKeyResponseObject, error) {
	ctx = telemetry.With(ctx, SDKKeyID.String(req.SdkKeyId.String()))
	by, _ := caller.FromContext(ctx)
	k, err := s.svc.RevokeAnySDKKey(ctx, by, req.SdkKeyId, req.Body.Reason)
	switch {
	case errors.Is(err, flags.ErrNotFound):
		return api.RevokeAnySdkKey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	case errors.Is(err, flags.ErrAlreadyRevoked):
		return api.RevokeAnySdkKey409ApplicationProblemPlusJSONResponse(alreadyRevoked()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, flags.SDKKeyRevoked)
	s.log.InfoContext(ctx, "SDK key revoked by an operator")
	return api.RevokeAnySdkKey200JSONResponse(sdkKeyOut(k)), nil
}

func (s *server) ListOperatorActions(ctx context.Context, req api.ListOperatorActionsRequestObject) (api.ListOperatorActionsResponseObject, error) {
	limit, cursor := page(req.Params.Limit, req.Params.Cursor, 50)
	as, err := s.svc.Actions(ctx, limit, cursor)
	if errors.Is(err, flags.ErrInvalidCursor) {
		return api.ListOperatorActions400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(invalidCursor())}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListOperatorActions200JSONResponse{Items: make([]api.OperatorAction, 0, len(as.Items)), NextCursor: nextCursor(as.NextCursor)}
	for _, a := range as.Items {
		o := api.OperatorAction{Id: a.ID, Action: string(a.Name), At: a.At, Reason: &a.Reason}
		o.Operator.Id = a.OperatorID
		o.Target.Type, o.Target.Id = a.Target.Type, a.Target.ID
		out.Items = append(out.Items, o)
	}
	return out, nil
}

// acted counts an operator's action. The record of it is the store's job.
func (s *server) acted(ctx context.Context, name flags.ActionName) {
	s.actions.Add(ctx, 1, metric.WithAttributes(attribute.String("togglenest.operator.action", string(name))))
}

func (s *server) RemoveOrganisation(ctx context.Context, req api.RemoveOrganisationRequestObject) (api.RemoveOrganisationResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	by, _ := caller.FromContext(ctx)
	removed, err := s.svc.RemoveOrganisation(ctx, by, req.OrganisationId, req.Body.Reason)
	if err != nil {
		return nil, err
	}
	if removed {
		s.acted(ctx, flags.OrganisationRemoved)
		s.log.InfoContext(ctx, "organisation's projects removed by an operator")
	}
	return api.RemoveOrganisation204Response{}, nil
}

func limits(l flags.Limits) api.Limits {
	set := func(n int) *int {
		if n == 0 {
			return nil
		}
		return &n
	}
	return api.Limits{Projects: set(l.Projects), Flags: set(l.Flags), SdkKeys: set(l.SDKKeys), RequestsPerSecond: set(l.RequestsPerSecond)}
}

func (s *server) GetFlagsDeployment(ctx context.Context, _ api.GetFlagsDeploymentRequestObject) (api.GetFlagsDeploymentResponseObject, error) {
	d := s.svc.Deployment(ctx)
	out := api.GetFlagsDeployment200JSONResponse{
		Service: api.FlagsService{Version: d.About.Version, Telemetry: d.About.Telemetry, DatabaseReachable: d.DatabaseReachable},
		Limits:  limits(d.Limits),
	}
	if d.About.Commit != "" {
		out.Service.Commit = &d.About.Commit
	}
	return out, nil
}

func (s *server) GetLimits(ctx context.Context, req api.GetLimitsRequestObject) (api.GetLimitsResponseObject, error) {
	defaults, own, err := s.svc.OrganisationLimits(ctx, req.OrganisationId)
	if err != nil {
		return nil, err
	}
	return api.GetLimits200JSONResponse{Defaults: limits(defaults), Own: limits(own)}, nil
}

func (s *server) SetLimits(ctx context.Context, req api.SetLimitsRequestObject) (api.SetLimitsResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	by, _ := caller.FromContext(ctx)
	get := func(n *int) int {
		if n == nil {
			return 0
		}
		return *n
	}
	l := req.Body.Own
	own := flags.Limits{Projects: get(l.Projects), Flags: get(l.Flags), SDKKeys: get(l.SdkKeys), RequestsPerSecond: get(l.RequestsPerSecond)}
	if err := s.svc.SetLimits(ctx, by, req.OrganisationId, own, req.Body.Reason); err != nil {
		return nil, err
	}
	s.acted(ctx, flags.LimitsChanged)
	s.log.InfoContext(ctx, "organisation's limits changed by an operator")
	defaults, own, err := s.svc.OrganisationLimits(ctx, req.OrganisationId)
	if err != nil {
		return nil, err
	}
	return api.SetLimits200JSONResponse{Defaults: limits(defaults), Own: limits(own)}, nil
}
