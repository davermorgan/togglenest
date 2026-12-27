// Package httpapi serves the flags API (api/flags/openapi.yaml) over HTTP,
// using the server code generated in package api.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/libs/go/onbehalf"
	"github.com/davermorgan/togglenest/libs/go/operator"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/flags/internal/api"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// BasePath is where the gateway sends the service's requests: the spec's
// server URL. Locations in responses start with it.
const BasePath = "/flags"

// MaxBodyBytes is the largest request body accepted. A flag at every limit
// in the spec is well under this.
const MaxBodyBytes = 1 << 20

// Scope names the service's spans and metrics.
const Scope = "github.com/davermorgan/togglenest/services/flags"

// Attributes for what a request is about (docs/development/observability.md).
// Never the evaluation context: it's the customer's users' data.
const (
	OrganisationID = attribute.Key("togglenest.organisation.id")
	ProjectID      = attribute.Key("togglenest.project.id")
	FlagKey        = attribute.Key("togglenest.flag.key")
	Environment    = attribute.Key("togglenest.environment")
	SDKKeyID       = attribute.Key("togglenest.sdk_key.id")
	Reason         = attribute.Key("togglenest.evaluation.reason")
	Bulk           = attribute.Key("togglenest.evaluation.bulk")
)

// NewHandler returns the service's HTTP handler. Every request goes through,
// in order: tracing, recovering from panics, then either, for OFREP,
// checking the SDK key, or otherwise reading the caller from X-User-Id and
// keeping their token for calls to the identity service, and, for operator
// operations, asking it whether they're an operator; then limiting the
// body size and validating against the spec.
func NewHandler(svc *flags.Service, log *slog.Logger) (http.Handler, error) {
	validate, err := validator(log)
	if err != nil {
		return nil, err
	}
	s, err := newServer(svc, log)
	if err != nil {
		return nil, err
	}
	strict := api.NewStrictHandlerWithOptions(s, []api.StrictMiddlewareFunc{operation}, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			// Bodies are already checked against the spec, so this is rare.
			writeProblem(w, validationFailed([]fieldError{{Field: "", Message: err.Error()}}))
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if p, ok := suspended(err); ok {
				writeProblem(w, p)
				return
			}
			telemetry.Error(r.Context(), err)
			log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
			if isOFREP(r.URL.Path) {
				writeOFREPError(w, http.StatusInternalServerError, map[string]string{"errorDetails": "Something went wrong"})
				return
			}
			writeProblem(w, internalError())
		},
	})
	routes := api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseURL: BasePath,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, validationFailed([]fieldError{{Field: "", Message: err.Error()}}))
		},
	})

	checked := limitBody(validate(routes))
	evaluating := sdkKeys(svc, log, checked)
	managing := caller.Middleware(onbehalf.Middleware(checked))
	// Everything under /operator/ is for operators, so none can be missed.
	operating := caller.Middleware(onbehalf.Middleware(operator.Middleware(svc.CheckOperator, func(w http.ResponseWriter, r *http.Request, err error) {
		telemetry.Error(r.Context(), err)
		log.ErrorContext(r.Context(), "couldn't check the caller is an operator", "error", err)
		writeProblem(w, internalError())
	})(checked)))
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isOFREP(r.URL.Path) {
			evaluating.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, BasePath+"/operator/") {
			operating.ServeHTTP(w, r)
			return
		}
		managing.ServeHTTP(w, r)
	})
	h = recoverer(log, h)
	h = telemetry.Middleware(h)
	return h, nil
}

// operation names each request's span after its operation in the spec.
func operation(f api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		telemetry.Operation(ctx, operationID, r.Pattern)
		return f(ctx, w, r, req)
	}
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

func recoverer(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				telemetry.Error(r.Context(), fmt.Errorf("panic: %v", v))
				log.ErrorContext(r.Context(), "panic", "method", r.Method, "path", r.URL.Path, "panic", v)
				writeProblem(w, internalError())
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// server implements the generated api.StrictServerInterface.
type server struct {
	svc         *flags.Service
	log         *slog.Logger
	evaluations metric.Int64Counter
	changes     metric.Int64Counter
	actions     metric.Int64Counter
}

func newServer(svc *flags.Service, log *slog.Logger) (*server, error) {
	m := otel.Meter(Scope)
	s := &server{svc: svc, log: log}
	var err error
	if s.evaluations, err = m.Int64Counter("togglenest.flags.evaluations", metric.WithUnit("{evaluation}"), metric.WithDescription("Flags evaluated for SDKs, by reason and whether in bulk.")); err != nil {
		return nil, err
	}
	if s.changes, err = m.Int64Counter("togglenest.flags.changes", metric.WithUnit("{change}"), metric.WithDescription("Flags made, changed and deleted, by what happened.")); err != nil {
		return nil, err
	}
	if s.actions, err = m.Int64Counter("togglenest.flags.operator.actions", metric.WithUnit("{action}"), metric.WithDescription("Things operators did, by action.")); err != nil {
		return nil, err
	}
	return s, nil
}

var _ api.StrictServerInterface = (*server)(nil)

func (s *server) changed(ctx context.Context, what string) {
	s.changes.Add(ctx, 1, metric.WithAttributes(attribute.String("togglenest.flags.change", what)))
	s.log.InfoContext(ctx, "flag "+what)
}

func aboutProject(ctx context.Context, id uuid.UUID) context.Context {
	return telemetry.With(ctx, ProjectID.String(id.String()))
}

func aboutFlag(ctx context.Context, project uuid.UUID, key string) context.Context {
	return telemetry.With(ctx, ProjectID.String(project.String()), FlagKey.String(key))
}

func page(limit *int, cursor *string, defaultLimit int) (int, string) {
	l, c := defaultLimit, ""
	if limit != nil {
		l = *limit
	}
	if cursor != nil {
		c = *cursor
	}
	return l, c
}

func nextCursor(c string) *string {
	if c == "" {
		return nil
	}
	return &c
}

func or(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Projects.

func project(p flags.Project) api.Project {
	envs := make([]api.Environment, 0, len(p.Environments))
	for _, e := range p.Environments {
		envs = append(envs, api.Environment{Key: e.Key, Name: e.Name})
	}
	return api.Project{Id: p.ID, OrganisationId: p.OrganisationID, Name: p.Name, Environments: envs, CreatedAt: p.CreatedAt}
}

var (
	nf  = api.NotFoundApplicationProblemPlusJSONResponse(notFound())
	nm  = api.NotMemberApplicationProblemPlusJSONResponse(notMember())
	bad = func(p api.Problem) api.ValidationFailedApplicationProblemPlusJSONResponse {
		return api.ValidationFailedApplicationProblemPlusJSONResponse(p)
	}
)

func (s *server) ListProjects(ctx context.Context, req api.ListProjectsRequestObject) (api.ListProjectsResponseObject, error) {
	limit, cursor := page(req.Params.Limit, req.Params.Cursor, 50)
	ps, err := s.svc.Projects(ctx, req.Params.OrganisationId, limit, cursor)
	switch {
	case errors.Is(err, flags.ErrNotMember):
		return api.ListProjects403ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: nm}, nil
	case errors.Is(err, flags.ErrInvalidCursor):
		return api.ListProjects400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(invalidCursor())}, nil
	case err != nil:
		return nil, err
	}
	out := api.ListProjects200JSONResponse{Items: make([]api.Project, 0, len(ps.Items)), NextCursor: nextCursor(ps.NextCursor)}
	for _, p := range ps.Items {
		out.Items = append(out.Items, project(p))
	}
	return out, nil
}

func (s *server) CreateProject(ctx context.Context, req api.CreateProjectRequestObject) (api.CreateProjectResponseObject, error) {
	p, err := s.svc.CreateProject(ctx, req.Body.OrganisationId, req.Body.Name)
	if errors.Is(err, flags.ErrNotMember) {
		return api.CreateProject403ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: nm}, nil
	}
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(aboutProject(ctx, p.ID), "project created")
	loc := fmt.Sprintf("%s/projects/%s", BasePath, p.ID)
	return api.CreateProject201JSONResponse{Body: project(p), Headers: api.CreateProject201ResponseHeaders{Location: &loc}}, nil
}

func (s *server) GetProject(ctx context.Context, req api.GetProjectRequestObject) (api.GetProjectResponseObject, error) {
	p, err := s.svc.Project(aboutProject(ctx, req.ProjectId), req.ProjectId)
	if errors.Is(err, flags.ErrNotFound) {
		return api.GetProject404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetProject200JSONResponse(project(p)), nil
}

// Flags.

// setting is an environment's setting in the API's shape (ADR 0027).
func setting(set flags.Setting) api.FlagEnvironment {
	out := api.FlagEnvironment{Enabled: set.Enabled, Variant: set.Variant, Rollout: rollout(set.Rollout)}
	if len(set.Rules) > 0 {
		rules := make([]api.Rule, len(set.Rules))
		for i, r := range set.Rules {
			conds := make([]api.Condition, len(r.Conditions))
			for j, c := range r.Conditions {
				conds[j] = api.Condition{Attribute: c.Attribute, Operator: api.Operator(c.Operator), Values: c.Values}
			}
			rules[i] = api.Rule{Conditions: conds, Serve: api.Serve{Rollout: rollout(r.Serve.Rollout)}}
			if r.Name != "" {
				rules[i].Name = &r.Name
			}
			if r.Serve.Rollout == nil {
				rules[i].Serve.Variant = &r.Serve.Variant
			}
		}
		out.Rules = &rules
	}
	return out
}

func rollout(shares []flags.Share) *api.Rollout {
	if shares == nil {
		return nil
	}
	out := make(api.Rollout, len(shares))
	for i, sh := range shares {
		out[i] = api.RolloutShare{Variant: sh.Variant, Weight: sh.Weight}
	}
	return &out
}

func toSetting(in api.FlagEnvironment) flags.Setting {
	out := flags.Setting{Enabled: in.Enabled, Variant: in.Variant, Rollout: toShares(in.Rollout)}
	if in.Rules != nil {
		for _, r := range *in.Rules {
			rule := flags.Rule{Serve: flags.Serve{Rollout: toShares(r.Serve.Rollout)}}
			if r.Name != nil {
				rule.Name = strings.TrimSpace(*r.Name)
			}
			if r.Serve.Variant != nil {
				rule.Serve.Variant = *r.Serve.Variant
			}
			for _, c := range r.Conditions {
				rule.Conditions = append(rule.Conditions, flags.Condition{Attribute: c.Attribute, Operator: flags.Operator(c.Operator), Values: c.Values})
			}
			out.Rules = append(out.Rules, rule)
		}
	}
	return out
}

func toShares(in *api.Rollout) []flags.Share {
	if in == nil {
		return nil
	}
	out := make([]flags.Share, len(*in))
	for i, sh := range *in {
		out[i] = flags.Share{Variant: sh.Variant, Weight: sh.Weight}
	}
	return out
}

func flag(f flags.Flag) api.Flag {
	envs := make(api.FlagEnvironments, len(f.Environments))
	for k, v := range f.Environments {
		envs[k] = setting(v)
	}
	return api.Flag{
		Key: f.Key, Name: f.Name, Description: f.Description, Type: api.FlagType(f.Type),
		Variants: api.Variants(f.Variants), Environments: envs, Version: f.Version,
		CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
	}
}

func (s *server) ListFlags(ctx context.Context, req api.ListFlagsRequestObject) (api.ListFlagsResponseObject, error) {
	limit, cursor := page(req.Params.Limit, req.Params.Cursor, 50)
	fs, err := s.svc.Flags(aboutProject(ctx, req.ProjectId), req.ProjectId, limit, cursor)
	switch {
	case errors.Is(err, flags.ErrNotFound):
		return api.ListFlags404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	case errors.Is(err, flags.ErrInvalidCursor):
		return api.ListFlags400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(invalidCursor())}, nil
	case err != nil:
		return nil, err
	}
	out := api.ListFlags200JSONResponse{Items: make([]api.Flag, 0, len(fs.Items)), NextCursor: nextCursor(fs.NextCursor)}
	for _, f := range fs.Items {
		out.Items = append(out.Items, flag(f))
	}
	return out, nil
}

func (s *server) CreateFlag(ctx context.Context, req api.CreateFlagRequestObject) (api.CreateFlagResponseObject, error) {
	ctx = aboutFlag(ctx, req.ProjectId, req.Body.Key)
	f, err := s.svc.CreateFlag(ctx, req.ProjectId, flags.NewFlag{
		Key: req.Body.Key, Name: or(req.Body.Name), Description: or(req.Body.Description),
		Type: flags.Type(req.Body.Type), Variants: req.Body.Variants, DefaultVariant: req.Body.DefaultVariant,
	})
	var ve *flags.ValidationError
	switch {
	case errors.As(err, &ve):
		return api.CreateFlag400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(fromValidationError(ve))}, nil
	case errors.Is(err, flags.ErrNotFound):
		return api.CreateFlag404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	case errors.Is(err, flags.ErrFlagExists):
		return api.CreateFlag409ApplicationProblemPlusJSONResponse(flagExists()), nil
	case err != nil:
		return nil, err
	}
	s.changed(ctx, "created")
	loc := fmt.Sprintf("%s/projects/%s/flags/%s", BasePath, req.ProjectId, f.Key)
	return api.CreateFlag201JSONResponse{Body: flag(f), Headers: api.CreateFlag201ResponseHeaders{Location: &loc}}, nil
}

func (s *server) GetFlag(ctx context.Context, req api.GetFlagRequestObject) (api.GetFlagResponseObject, error) {
	f, err := s.svc.Flag(aboutFlag(ctx, req.ProjectId, req.FlagKey), req.ProjectId, req.FlagKey)
	if errors.Is(err, flags.ErrNotFound) {
		return api.GetFlag404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetFlag200JSONResponse(flag(f)), nil
}

func (s *server) UpdateFlag(ctx context.Context, req api.UpdateFlagRequestObject) (api.UpdateFlagResponseObject, error) {
	ctx = aboutFlag(ctx, req.ProjectId, req.FlagKey)
	envs := make(map[string]flags.Setting, len(req.Body.Environments))
	for k, v := range req.Body.Environments {
		envs[k] = toSetting(v)
	}
	f, err := s.svc.UpdateFlag(ctx, req.ProjectId, req.FlagKey, flags.FlagChange{
		Name: or(req.Body.Name), Description: or(req.Body.Description),
		Variants: req.Body.Variants, Environments: envs, Version: req.Body.Version,
	})
	var ve *flags.ValidationError
	switch {
	case errors.As(err, &ve):
		return api.UpdateFlag400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(fromValidationError(ve))}, nil
	case errors.Is(err, flags.ErrNotFound):
		return api.UpdateFlag404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	case errors.Is(err, flags.ErrVersionConflict):
		return api.UpdateFlag409ApplicationProblemPlusJSONResponse(versionConflict()), nil
	case err != nil:
		return nil, err
	}
	s.changed(ctx, "changed")
	return api.UpdateFlag200JSONResponse(flag(f)), nil
}

func (s *server) DeleteFlag(ctx context.Context, req api.DeleteFlagRequestObject) (api.DeleteFlagResponseObject, error) {
	ctx = aboutFlag(ctx, req.ProjectId, req.FlagKey)
	err := s.svc.DeleteFlag(ctx, req.ProjectId, req.FlagKey)
	if errors.Is(err, flags.ErrNotFound) {
		return api.DeleteFlag404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	}
	if err != nil {
		return nil, err
	}
	s.changed(ctx, "deleted")
	return api.DeleteFlag204Response{}, nil
}

// SDK keys.

func sdkKeyOut(k flags.SDKKey) api.SdkKey {
	out := api.SdkKey{Id: k.ID, Environment: k.Environment, Name: k.Name, Hint: k.Hint, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt}
	if k.Revoked != nil {
		out.Revoked = &struct {
			At     time.Time `json:"at"`
			Reason string    `json:"reason"`
		}{At: k.Revoked.At, Reason: k.Revoked.Reason}
	}
	return out
}

func (s *server) ListSdkKeys(ctx context.Context, req api.ListSdkKeysRequestObject) (api.ListSdkKeysResponseObject, error) {
	ks, err := s.svc.SDKKeys(aboutProject(ctx, req.ProjectId), req.ProjectId)
	if errors.Is(err, flags.ErrNotFound) {
		return api.ListSdkKeys404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListSdkKeys200JSONResponse{Items: make([]api.SdkKey, 0, len(ks))}
	for _, k := range ks {
		out.Items = append(out.Items, sdkKeyOut(k))
	}
	return out, nil
}

func (s *server) CreateSdkKey(ctx context.Context, req api.CreateSdkKeyRequestObject) (api.CreateSdkKeyResponseObject, error) {
	ctx = aboutProject(ctx, req.ProjectId)
	k, secret, err := s.svc.CreateSDKKey(ctx, req.ProjectId, req.Body.Environment, req.Body.Name)
	var ve *flags.ValidationError
	switch {
	case errors.As(err, &ve):
		return api.CreateSdkKey400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: bad(fromValidationError(ve))}, nil
	case errors.Is(err, flags.ErrNotFound):
		return api.CreateSdkKey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	case err != nil:
		return nil, err
	}
	s.log.InfoContext(telemetry.With(ctx, SDKKeyID.String(k.ID.String()), Environment.String(k.Environment)), "SDK key created")
	out := sdkKeyOut(k)
	return api.CreateSdkKey201JSONResponse{
		Id: out.Id, Environment: out.Environment, Name: out.Name, Hint: out.Hint, CreatedAt: out.CreatedAt, Secret: secret,
	}, nil
}

func (s *server) RevokeSdkKey(ctx context.Context, req api.RevokeSdkKeyRequestObject) (api.RevokeSdkKeyResponseObject, error) {
	ctx = telemetry.With(aboutProject(ctx, req.ProjectId), SDKKeyID.String(req.SdkKeyId.String()))
	err := s.svc.RevokeSDKKey(ctx, req.ProjectId, req.SdkKeyId)
	if errors.Is(err, flags.ErrNotFound) {
		return api.RevokeSdkKey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: nf}, nil
	}
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "SDK key revoked")
	return api.RevokeSdkKey204Response{}, nil
}

// OFREP (ADR 0001).

func evaluation(ev flags.Evaluation) api.EvaluationSuccess {
	out := api.EvaluationSuccess{Key: ev.Key, Reason: api.EvaluationReason(ev.Reason)}
	if ev.Variant != "" {
		out.Variant = &ev.Variant
	}
	if ev.HasValue {
		out.Value = ev.Value
	}
	return out
}

// bulkResult is one flag of a bulk answer: OFREP's success or failure shape.
func bulkResult(ev flags.Evaluation) api.BulkEvaluationResult {
	if ev.Reason == flags.Failed {
		code := api.BulkEvaluationResultErrorCode(ev.ErrorCode)
		details := failureDetails(ev)
		return api.BulkEvaluationResult{Key: ev.Key, ErrorCode: &code, ErrorDetails: &details}
	}
	ok := evaluation(ev)
	return api.BulkEvaluationResult{Key: ok.Key, Reason: &ok.Reason, Variant: ok.Variant, Value: ok.Value}
}

func failureDetails(ev flags.Evaluation) string {
	if ev.ErrorCode == flags.TargetingKeyMissing {
		return fmt.Sprintf("Flag '%s' has a rollout, which needs a targetingKey in the context", ev.Key)
	}
	return ev.ErrorCode
}

// evaluationContext is the request's context as attributes. It's the
// customer's users' data: passed to evaluate, never logged (ADR 0007).
func evaluationContext(req *api.EvaluationRequest) flags.Context {
	if req == nil {
		return flags.Context{}
	}
	ec := make(flags.Context, len(req.Context.AdditionalProperties)+1)
	for k, v := range req.Context.AdditionalProperties {
		ec[k] = v
	}
	if req.Context.TargetingKey != nil {
		ec["targetingKey"] = *req.Context.TargetingKey
	}
	return ec
}

func (s *server) EvaluateFlag(ctx context.Context, req api.EvaluateFlagRequestObject) (api.EvaluateFlagResponseObject, error) {
	key := sdkKey(ctx)
	ctx = telemetry.With(ctx, FlagKey.String(req.Key))
	ev, err := s.svc.Evaluate(ctx, key, req.Key, evaluationContext(req.Body))
	if errors.Is(err, flags.ErrNotFound) {
		details := fmt.Sprintf("Flag '%s' was not found", req.Key)
		return api.EvaluateFlag404JSONResponse{Key: req.Key, ErrorCode: "FLAG_NOT_FOUND", ErrorDetails: &details}, nil
	}
	if err != nil {
		return nil, err
	}
	s.evaluations.Add(ctx, 1, metric.WithAttributes(Reason.String(string(ev.Reason)), Bulk.Bool(false)))
	if ev.Reason == flags.Failed {
		details := failureDetails(ev)
		return api.EvaluateFlag400JSONResponse{Key: ev.Key, ErrorCode: api.EvaluationFailureErrorCode(ev.ErrorCode), ErrorDetails: &details}, nil
	}
	return api.EvaluateFlag200JSONResponse(evaluation(ev)), nil
}

func (s *server) EvaluateFlags(ctx context.Context, req api.EvaluateFlagsRequestObject) (api.EvaluateFlagsResponseObject, error) {
	evs, etag, err := s.svc.EvaluateAll(ctx, sdkKey(ctx), evaluationContext(req.Body))
	if err != nil {
		return nil, err
	}
	if req.Params.IfNoneMatch != nil && *req.Params.IfNoneMatch == etag {
		s.svc.CountUnchanged(sdkKey(ctx))
		return api.EvaluateFlags304Response{}, nil
	}
	out := api.BulkEvaluationSuccess{Flags: make([]api.BulkEvaluationResult, 0, len(evs))}
	counts := map[flags.Reason]int64{}
	for _, ev := range evs {
		out.Flags = append(out.Flags, bulkResult(ev))
		counts[ev.Reason]++
	}
	for reason, n := range counts {
		s.evaluations.Add(ctx, n, metric.WithAttributes(Reason.String(string(reason)), Bulk.Bool(true)))
	}
	return api.EvaluateFlags200JSONResponse{Body: out, Headers: api.EvaluateFlags200ResponseHeaders{ETag: &etag}}, nil
}
