// Package servicetest helps services' integration tests (ADR 0011): a real
// MongoDB, started once per test binary, with a fresh database per test; and
// a client that sends requests through a service's whole handler and checks
// every response against the service's spec.
package servicetest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/testcontainers/testcontainers-go/modules/mongodb"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
)

// MongoImage matches deploy/compose/compose.yaml.
const MongoImage = "mirror.gcr.io/library/mongo:8.0.38"

// Mongo starts MongoDB as a single-node replica set, so transactions work
// as on Atlas, runs the tests, and stops it. Call it from TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(servicetest.Mongo(m, &client)) }
func Mongo(m *testing.M, client **mongo.Client) int {
	ctx := context.Background()
	container, err := mongodb.Run(ctx, MongoImage, mongodb.WithReplicaSet("rs0"))
	if err != nil {
		log.Printf("start MongoDB (is Docker running?): %v", err)
		return 1
	}
	defer func() { _ = container.Terminate(ctx) }()
	uri, err := container.ConnectionString(ctx)
	if err != nil {
		log.Print(err)
		return 1
	}
	c, err := mongo.Connect(options.Client().ApplyURI(uri).SetDirect(true).SetMonitor(telemetry.MongoMonitor()))
	if err != nil {
		log.Print(err)
		return 1
	}
	defer func() { _ = c.Disconnect(ctx) }()
	*client = c
	return m.Run()
}

// Database returns a new database's name, dropped when the test ends.
func Database(t *testing.T, client *mongo.Client) string {
	t.Helper()
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	db := "test_" + hex.EncodeToString(b)
	t.Cleanup(func() { _ = client.Database(db).Drop(context.Background()) })
	return db
}

// Client sends requests to a service's handler and checks the answers
// against its spec.
type Client struct {
	Handler http.Handler
	router  routers.Router
}

// NewClient checks responses against doc, the spec the service embeds.
func NewClient(t *testing.T, handler http.Handler, doc *openapi3.T) *Client {
	t.Helper()
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	return &Client{Handler: handler, router: router}
}

// Request is one request. Body is JSON-encoded, unless it's a string, which
// is sent as it is.
type Request struct {
	Method, Path string
	// User is sent as X-User-Id, as the gateway does; "" sends none.
	User   string
	Body   any
	Header map[string]string
}

// Response is what came back.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Decode decodes the body as JSON into v.
func (r Response) Decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
}

// Code is the Problem Details code of an error response.
func (r Response) Code(t *testing.T) string {
	t.Helper()
	if ct := r.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json: %s", ct, r.Body)
	}
	var p struct {
		Code   string `json:"code"`
		Status int    `json:"status"`
	}
	r.Decode(t, &p)
	if p.Status != r.Status {
		t.Fatalf("problem status %d, response status %d", p.Status, r.Status)
	}
	return p.Code
}

// Do sends req and checks the response against the spec, unless the status
// is one the spec doesn't document on purpose (405, 413, 500).
func (c *Client) Do(t *testing.T, req Request) Response {
	t.Helper()
	var raw []byte
	switch b := req.Body.(type) {
	case nil:
	case string:
		raw = []byte(b)
	default:
		var err error
		if raw, err = json.Marshal(b); err != nil {
			t.Fatal(err)
		}
	}
	var reader io.Reader
	if raw != nil {
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(req.Method, req.Path, reader)
	if raw != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if req.User != "" {
		r.Header.Set(caller.Header, req.User)
	}
	for k, v := range req.Header {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.Handler.ServeHTTP(rec, r)
	res := Response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
	c.check(t, req, raw, res)
	return res
}

func (c *Client) check(t *testing.T, req Request, body []byte, res Response) {
	t.Helper()
	switch res.Status {
	case http.StatusMethodNotAllowed, http.StatusRequestEntityTooLarge, http.StatusInternalServerError:
		return
	}
	r := httptest.NewRequest(req.Method, req.Path, bytes.NewReader(body))
	route, params, err := c.router.FindRoute(r)
	if err != nil {
		if res.Status != http.StatusNotFound {
			t.Fatalf("%s %s isn't in the spec but got %d", req.Method, req.Path, res.Status)
		}
		return
	}
	in := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request: r, PathParams: params, Route: route,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		},
		Status:  res.Status,
		Header:  res.Header,
		Options: &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true},
	}
	in.SetBodyBytes(res.Body)
	if err := openapi3filter.ValidateResponse(context.Background(), in); err != nil {
		t.Fatalf("%s %s: %d response doesn't match the spec: %v\n%s", req.Method, req.Path, res.Status, err, res.Body)
	}
}
