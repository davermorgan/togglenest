package httpapi

import (
	"context"
	"errors"
	"slices"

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
	return api.GetUsage200JSONResponse{WithProject: u.WithProject, WithSdkKey: u.WithSDKKey}, nil
}
