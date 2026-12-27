package httpapi

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// The admin console's operations (ADR 0029).

// operatorAction is the attribute for what an operator did.
const operatorAction = attribute.Key("togglenest.operator.action")

// acted counts an operator's action. The record of it is the store's job.
func (s *server) acted(ctx context.Context, name accounts.ActionName) {
	s.actions.Add(ctx, 1, metric.WithAttributes(operatorAction.String(string(name))))
}

// refused turns the errors every operator operation can have into its 403.
func (s *server) refused(err error) (api.NotOperatorApplicationProblemPlusJSONResponse, bool) {
	switch {
	case errors.Is(err, accounts.ErrNotOperator):
		return api.NotOperatorApplicationProblemPlusJSONResponse(notOperator()), true
	case errors.Is(err, accounts.ErrStepUp):
		return api.NotOperatorApplicationProblemPlusJSONResponse(stepUp(s.svc.OperatorACR())), true
	}
	return api.NotOperatorApplicationProblemPlusJSONResponse{}, false
}

func (s *server) CheckOperator(ctx context.Context, _ api.CheckOperatorRequestObject) (api.CheckOperatorResponseObject, error) {
	if p, ok := s.refused(s.svc.CheckOperator(signedIn(ctx))); ok {
		return api.CheckOperator403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	return api.CheckOperator204Response{}, nil
}

func (s *server) ListOperatorActions(ctx context.Context, req api.ListOperatorActionsRequestObject) (api.ListOperatorActionsResponseObject, error) {
	limit, cursor := 20, ""
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	page, err := s.svc.Actions(ctx, signedIn(ctx), limit, cursor)
	if p, ok := s.refused(err); ok {
		return api.ListOperatorActions403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if errors.Is(err, accounts.ErrInvalidCursor) {
		return api.ListOperatorActions400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: api.ValidationFailedApplicationProblemPlusJSONResponse(invalidCursor())}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListOperatorActions200JSONResponse{Items: make([]api.OperatorAction, 0, len(page.Items))}
	for _, a := range page.Items {
		item := api.OperatorAction{Id: a.ID, Action: string(a.Name), At: a.At}
		item.Operator.Id = a.OperatorID
		if a.OperatorName != "" {
			item.Operator.DisplayName = &a.OperatorName
		}
		item.Target.Type, item.Target.Id = a.Target.Type, a.Target.ID
		if a.Reason != "" {
			item.Reason = &a.Reason
		}
		out.Items = append(out.Items, item)
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	return out, nil
}
