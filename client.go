package weaviate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/weaviate/weaviate-go-client/v6/alias"
	"github.com/weaviate/weaviate-go-client/v6/backup"
	"github.com/weaviate/weaviate-go-client/v6/cluster"
	"github.com/weaviate/weaviate-go-client/v6/collections"
	"github.com/weaviate/weaviate-go-client/v6/export"
	"github.com/weaviate/weaviate-go-client/v6/internal/api"
	"github.com/weaviate/weaviate-go-client/v6/internal/api/transport"
	"github.com/weaviate/weaviate-go-client/v6/internal/auth"
	"github.com/weaviate/weaviate-go-client/v6/internal/transports"
	"github.com/weaviate/weaviate-go-client/v6/rbac"
	"github.com/weaviate/weaviate-go-client/v6/replication"
	"github.com/weaviate/weaviate-go-client/v6/tokenize"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
)

type Client struct {
	transport *hybridTransport

	Alias       *alias.Client
	Backup      *backup.Client
	Export      *export.Client
	Collections *collections.Client
	Roles       *rbac.RolesClient
	Users       *rbac.UsersClient
	Groups      *rbac.GroupsClient
	Cluster     *cluster.Client
	Replication *replication.Client
	Tokenize    *tokenize.Client
}

var _ io.Closer = (*Client)(nil)

// NewClient returns a new client. Nothing is configured by default and
// the following must be provided:
//   - schema
//   - HTTP host and port
//   - gRPC host and port
func NewClient(ctx context.Context, options ...Option) (*Client, error) {
	return newClient(ctx, options)
}

// NewLocal sets default options for connecting to an locally running instance.
//
// Example:
//
//	// Use default local configuration
//	c, err := weaviate.NewLocal(ctx)
//
//	// Change HTTP port
//	c, err := weaviate.NewLocal(ctx, weaviate.WithHTTPPort(8081))
func NewLocal(ctx context.Context, options ...Option) (*Client, error) {
	return newClient(ctx, append([]Option{
		WithScheme("http"),
		WithHost("localhost"),
		WithHTTPPort("8080"),
		WithGRPCPort("50051"),
	}, options...))
}

// NewWeaviateCloud sets default options for connecting to a Weaviate Cloud instance.
//
// Example:
//
//	// Use default connection to Weaviate Cloud instance
//	c, err := weaviate.NewWeaviateCloud(ctx, "my.weaviate.io")
//
//	// Set additional headers
//	c, err := weaviate.NewWeaviateCloud(ctx, "my.weaviate.io",
//		 weaviate.WithHeader(http.Header{
//			"Custom-X-Value": {"my-header"}
//		 }),
//	)
func NewWeaviateCloud(ctx context.Context, host string, apiKey string, options ...Option) (*Client, error) {
	return newClient(ctx, append([]Option{
		WithScheme("https"),
		WithHTTPHost(host),
		WithGRPCHost("grpc-" + host),
		WithHTTPPort("443"),
		WithGRPCPort("443"),
		WithAPIKey(apiKey),
	}, options...))
}

const (
	headerWeaviateClient = "X-Weaviate-Client"
	clientName           = "weaviate-client-go"

	headerWeaviateClusterURL = "X-Weaviate-Cluster-URL"
	domainWeaviateIO         = "weaviate.io"
	domainWeaviateCloud      = "weaviate.cloud"
	domainSemiTechnology     = "semi.technology"

	modulePath   = "github.com/weaviate/weaviate-go-client/v6"
	develVersion = "(devel)"
)

// Version reports the version of the package, read from the module versions
// Go records in the binary. This is sent in the X-Weaviate-Client header for telemetry.
//
// Version returns "(devel)" in this module's own tests, when a replace directive
// points the module elsewhere, and in builds that record no module versions.
func Version() string {
	return versionFrom(debug.ReadBuildInfo())
}

func versionFrom(info *debug.BuildInfo, ok bool) string {
	if !ok {
		return develVersion
	}
	for _, dep := range info.Deps {
		if dep.Path == modulePath && dep.Replace == nil {
			return dep.Version
		}
	}
	return develVersion
}

func newDefaultConfig(options ...Option) config {
	c := config{
		Header: http.Header{
			headerWeaviateClient: {clientName + "/" + Version()},
		},
		Timeout: transport.Timeout{
			Read:  30 * time.Second,
			Write: 90 * time.Second,
		},
	}
	for _, opt := range options {
		opt(&c)
	}
	return c
}

func newClient(ctx context.Context, options []Option) (*Client, error) {
	c := newDefaultConfig(options...)

	if strings.Contains(c.RESTHost, domainWeaviateIO) ||
		strings.Contains(c.RESTHost, domainWeaviateCloud) ||
		strings.Contains(c.RESTHost, domainSemiTechnology) {
		clusterURL := c.Scheme + "://" + c.RESTHost + ":" + c.RESTPort
		c.Header.Add(headerWeaviateClusterURL, clusterURL)
	}

	t, err := newTransport(ctx, c)
	if err != nil {
		return nil, fmt.Errorf("weaviate: new client: %w", err)
	}

	return &Client{
		transport:   t,
		Alias:       alias.NewClient(t),
		Collections: collections.NewClient(t),
		Backup:      backup.NewClient(t),
		Export:      export.NewClient(t),
		Roles:       rbac.NewRolesClient(t),
		Users:       rbac.NewUsersClient(t),
		Groups:      rbac.NewGroupsClient(t),
		Cluster:     cluster.NewClient(t),
		Replication: replication.NewClient(t),
		Tokenize:    tokenize.NewClient(t),
	}, nil
}

type (
	config transport.Config
	Option func(*config)
)

// Scheme for request URLs, "http" or "https".
func WithScheme(scheme string) Option {
	return func(c *config) {
		c.Scheme = scheme
	}
}

// Set HTTPHost and GRPCHost to the same value.
func WithHost(host string) Option {
	return func(c *config) {
		c.RESTHost = host
		c.GRPCHost = host
	}
}

// Hostname of the HTTP host.
func WithHTTPHost(host string) Option {
	return func(c *config) {
		c.RESTHost = host
	}
}

// Hostname of the gRPC host.
func WithGRPCHost(host string) Option {
	return func(c *config) {
		c.GRPCHost = host
	}
}

// Port number of the HTTP host.
func WithHTTPPort(port string) Option {
	return func(c *config) {
		c.RESTPort = port
	}
}

// Port number of the gRPC host.
func WithGRPCPort(port string) Option {
	return func(c *config) {
		c.GRPCPort = port
	}
}

// Add request headers.
func WithHeader(h http.Header) Option {
	return func(c *config) {
		if c.Header == nil {
			c.Header = make(http.Header)
		}
		for k, v := range h {
			for i := range v {
				c.Header.Add(k, v[i])
			}
		}
	}
}

// Set read, write, and batch timeouts.
func WithTimeout(d time.Duration) Option {
	return func(c *config) {
		c.Timeout.Read = d
		c.Timeout.Write = d
		c.Timeout.Batch = d
	}
}

// Client-side timeout for read operations. Default: 30s.
func WithReadTimeout(d time.Duration) Option {
	return func(c *config) {
		c.Timeout.Read = d
	}
}

// Client-side timeout for write operations. Default: 90s.
func WithWriteTimeout(d time.Duration) Option {
	return func(c *config) {
		c.Timeout.Write = d
	}
}

// Client-side timeout for SSB (Server-Side Batching) insert requests. Not set by default.
func WithBatchTimeout(d time.Duration) Option {
	return func(c *config) {
		c.Timeout.Batch = d
	}
}

// Authenticate requests via a Weaviate API key.
func WithAPIKey(apiKey string) Option {
	return WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: apiKey}))
}

// Authenticate requests via a pre-existing bearer token.
func WithBearerToken(t oauth2.Token) Option {
	return func(c *config) {
		c.Auth = auth.RefreshToken(t)
	}
}

// Authenticate requests via client credentials.
func WithClientCredentials(clientSecret string, scopes []string) Option {
	return func(c *config) {
		c.Auth = auth.ClientCredentials{
			ClientSecret: clientSecret,
			Scopes:       scopes,
		}
	}
}

// Authenticate requests via the ROPC grant.
func WithResourceOwnerPasswordCredentials(clientSecret, username, password string, scopes []string) Option {
	return func(c *config) {
		c.Auth = auth.ResourceOwnerPasswordCredentials{
			ClientSecret: clientSecret,
			Username:     username,
			Password:     password,
			Scopes:       scopes,
		}
	}
}

// Custom [oauth2.TokenSource] for making authenticated requests.
func WithTokenSource(src oauth2.TokenSource) Option {
	return func(c *config) {
		c.Auth = src
	}
}

type KeepAlive transport.KeepAlive

// Set custom keepalive parameters.
//
// The REST transport inherits the settings from [http.DefaultTransport].
// By default, keepalive is disabled for the gRPC transport.
func WithKeepAlive(keepalive KeepAlive) Option {
	return func(c *config) {
		c.KeepAlive = (*transport.KeepAlive)(&keepalive)
	}
}

// Modify underlying [http.Client].
//
// This function is called once all default configurations have been applied.
// You may change any field in the given http.Client or set your own instance.
// Any OAuth2 configuration should still be set via one of the options in this
// package, as it will be applied after ClientFunc runs.
func WithHTTPClientFunc(f func(*http.Client)) Option {
	return func(c *config) {
		c.HTTPClientFunc = f
	}
}

// Pass options to the underlying gRPC transport.
//
// These options will be applied last, which mean they can override
// any configurations Weaviate client sets by default. Keep that in mind
// and avoid passing similar configurations through [Option] and
// [grpc.DialOption] at once.
func WithGRPCDialOptions(options []grpc.DialOption) Option {
	return func(c *config) {
		c.GRPCDialOpts = append(c.GRPCDialOpts, options...)
	}
}

// IsLive reports instance / cluster liveness.
func (c *Client) IsLive(ctx context.Context) (bool, error) {
	if err := c.transport.Do(ctx, api.IsLiveRequest, nil); err != nil {
		return false, fmt.Errorf("is live: %w", err)
	}
	return true, nil
}

// IsReady reports instance / cluster readiness.
func (c *Client) IsReady(ctx context.Context) (bool, error) {
	if err := c.transport.Do(ctx, api.IsReadyRequest, nil); err != nil {
		return false, fmt.Errorf("is ready: %w", err)
	}
	return true, nil
}

// IsGRPCReady checks whether the configured gRPC endpoint is serving. It uses
// the client's existing connection and read timeout, and does not check REST.
// A health response other than SERVING returns false with no error.
func (c *Client) IsGRPCReady(ctx context.Context) (bool, error) {
	var ready bool
	if err := c.transport.Do(ctx, transport.GRPCHealthRequest{}, &ready); err != nil {
		return false, fmt.Errorf("is gRPC ready: %w", err)
	}
	return ready, nil
}

type InstanceMetadata api.GetInstanceMetadataResponse

// Metadata fetches instance / cluster metadata.
func (c *Client) Metadata(ctx context.Context) (*InstanceMetadata, error) {
	var resp api.GetInstanceMetadataResponse
	if err := c.transport.Do(ctx, api.GetInstanceMetadataRequest, &resp); err != nil {
		return nil, fmt.Errorf("get metadata: %w", err)
	}
	return &InstanceMetadata{
		Hostname:           resp.Hostname,
		Version:            resp.Version,
		Modules:            resp.Modules,
		GRPCMaxMessageSize: resp.GRPCMaxMessageSize,
	}, nil
}

func (c *Client) Close() error {
	return c.transport.Close()
}

// HTTPError is returned if the underlying REST request returns an unexpected error code.
type HTTPError struct {
	httpErr *transports.HTTPError

	Code int    // HTTP status code.
	Body string // Response body, if any.
}

func (err *HTTPError) Error() string {
	return err.httpErr.Error()
}

// hybridTransport supports HTTP as well as unary and bidi-streaming gRPC requests.
// It also maps errors returned by the underlying transport to their public variants.
type hybridTransport struct{ transport.StreamingTransport }

var _ transport.StreamingTransport = (*hybridTransport)(nil)

func (ht *hybridTransport) Do(ctx context.Context, req, dest any) error {
	err := ht.StreamingTransport.Do(ctx, req, dest)
	if err == nil {
		return nil
	}

	var httpErr *transports.HTTPError
	switch {
	case errors.As(err, &httpErr):
		err = &HTTPError{
			httpErr: httpErr,
			Code:    httpErr.Code,
			Body:    httpErr.Body,
		}
	}
	return err
}

func (ht *hybridTransport) Close() error {
	if cl, ok := ht.StreamingTransport.(io.Closer); ok {
		return cl.Close()
	}
	return nil
}

// newTransport returns an [internal.Transport] for REST and gRPC requests.
func newTransport(ctx context.Context, c config) (*hybridTransport, error) {
	conf := transport.Config(c)
	conf.Version = api.Version
	t, err := transport.New(ctx, conf)
	if err != nil {
		return nil, err
	}
	return &hybridTransport{t}, nil
}
