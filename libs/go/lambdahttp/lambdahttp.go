// Package lambdahttp runs a service's http.Handler on AWS Lambda, behind API
// Gateway's HTTP API (payload format 2.0). It's the same handler that runs as
// an HTTP server in Docker Compose (ADR 0009).
//
// API Gateway checks the token with its JWT authorizer. This package then does
// what the local gateway does in Docker Compose (ADR 0004): it strips the /api
// prefix, sets X-User-Id to the token's sub (ADR 0006), X-Auth-Acr to its acr
// (ADR 0029) and X-Request-Id to
// API Gateway's request ID, replacing anything the client sent. Services
// still read the caller only through the caller package, and never look at
// tokens.
package lambdahttp

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/awslabs/aws-lambda-go-api-proxy/httpadapter"

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
)

// Prefix is the path every API request arrives under (ADR 0004). Services
// serve their paths without it (ADR 0004).
const Prefix = "/api"

// SubjectClaim is the claim the caller's ID is in.
const SubjectClaim = "sub"

// ACRClaim is the claim saying how strongly the caller signed in.
const ACRClaim = "acr"

// OnLambda reports whether the process is running on Lambda.
func OnLambda() bool {
	return os.Getenv("AWS_LAMBDA_RUNTIME_API") != ""
}

// Handler adapts h for lambda.Start.
func Handler(h http.Handler) func(context.Context, events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	adapter := httpadapter.NewV2(h)
	return func(ctx context.Context, e events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
		return adapter.ProxyWithContext(ctx, Prepare(e))
	}
}

// Prepare strips the /api prefix from the event's path, sets X-User-Id from
// the JWT authorizer's sub, X-Auth-Acr from its acr and X-Request-Id from API
// Gateway's request ID, dropping any of them if the client sent it. Routes without an authorizer (the
// open paths, ADR 0007) get no X-User-Id.
func Prepare(e events.APIGatewayV2HTTPRequest) events.APIGatewayV2HTTPRequest {
	e.RawPath = strip(e.RawPath)
	e.RequestContext.HTTP.Path = strip(e.RequestContext.HTTP.Path)

	headers := make(map[string]string, len(e.Headers)+3)
	for name, value := range e.Headers {
		if !strings.EqualFold(name, caller.Header) && !strings.EqualFold(name, caller.ACRHeader) && !strings.EqualFold(name, telemetry.RequestIDHeader) {
			headers[name] = value
		}
	}
	if id := e.RequestContext.RequestID; id != "" {
		headers[strings.ToLower(telemetry.RequestIDHeader)] = id
	}
	if a := e.RequestContext.Authorizer; a != nil && a.JWT != nil {
		if sub := a.JWT.Claims[SubjectClaim]; sub != "" {
			headers[strings.ToLower(caller.Header)] = sub
			if acr := a.JWT.Claims[ACRClaim]; acr != "" {
				headers[strings.ToLower(caller.ACRHeader)] = acr
			}
		}
	}
	e.Headers = headers
	return e
}

func strip(path string) string {
	if path == Prefix {
		return "/"
	}
	if rest, ok := strings.CutPrefix(path, Prefix+"/"); ok {
		return "/" + rest
	}
	return path
}
