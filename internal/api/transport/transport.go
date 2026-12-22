package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/weaviate/weaviate-go-client/v6/internal"
	"github.com/weaviate/weaviate-go-client/v6/internal/dev"
	"github.com/weaviate/weaviate-go-client/v6/internal/transports"
	proto "github.com/weaviate/weaviate/grpc/generated/protocol/v1"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
)

type Config struct {
	Scheme         string             // Scheme for request URLs, "http" or "https".
	RESTHost       string             // Hostname of the REST host.
	RESTPort       string             // Port number of the REST host
	GRPCHost       string             // Hostname of the gRPC host.
	GRPCPort       string             // Port number of the gRPC host.
	Header         http.Header        // Request headers.
	Auth           any                // Authentication provider.
	Timeout        Timeout            // Request timeout options.
	KeepAlive      *KeepAlive         // Keepalive configuration.
	HTTPClientFunc func(*http.Client) // Custom http.Client configuration.
	GRPCDialOpts   []grpc.DialOption  // User-provided gRPC connection options.
	Version        string             // API version, e.g. "v1"
}

// Timeout sets client-side timeouts.
type Timeout struct {
	// Timeout for REST requests using HTTP GET or HEAD methods,
	// and gRPC health checks or requests using [WeaviateClient.Search],
	// [WeaviateClient.Aggregate], or [WeaviateClient.TenantsGet] methods.
	Read time.Duration

	// Timeout for REST requests using HTTP POST, PUT, PATCH, or DELETE methods,
	// and gRPC requests using [WeaviateClient.BatchDelete],
	// [WeaviateClient.BatchObjects] or [WeaviateClient.BatchReferences] methods.
	Write time.Duration // Timeout for insert requests.
	Batch time.Duration // Timeout for batch insert requests.
}

// Streaming supports asynchronous bidirectional streaming.
type Streaming interface {
	// NewStream opens a new [BatchStream].
	NewStream(context.Context) (BatchStream, error)
	// The maximum request size in bytes that can be sent via the stream.
	MaxSize() int
}

// StreamingTransport supports REST, unary gRPC, and bidirectional gRPC requests.
type StreamingTransport interface {
	internal.Transport
	Streaming
}

// NewFunc returns an [StreamingTransport] instance for [Config].
type NewFunc func(context.Context, Config) (StreamingTransport, error)

// New creates a new [transport] instance with [transports.REST] and [transports.GRPC] handles.
var New NewFunc = newTransport

func newTransport(ctx context.Context, conf Config) (StreamingTransport, error) {
	restKeepAlive, gRPCKeepAlive := conf.KeepAlive.dialOptions()

	// tokenSources nil conf.Auth correctly and returns nil TokenSource.
	ts := &tokenSourcer{provider: conf.Auth, expiryDelta: defaultExpiryDelta}
	rest, err := transports.NewREST(ctx, transports.RESTConfig{
		Scheme:     conf.Scheme,
		Host:       conf.RESTHost,
		Port:       conf.RESTPort,
		Header:     conf.Header,
		Version:    conf.Version,
		ClientFunc: conf.HTTPClientFunc,
		KeepAlive:  restKeepAlive,
		Auth:       ts,
	})
	if err != nil {
		return nil, fmt.Errorf("new transport: %w", err)
	}

	// Other client libraries ping the server at /live before requesting /meta.
	// Since retry-on-error is meant to be implemented by the user, we can rely
	// on a successful /meta request to decide if the server is ready.
	var meta GetInstanceMetadataResponse
	if err := rest.Do(ctx, GetInstanceMetadataRequest, &meta); err != nil {
		return nil, fmt.Errorf("get instance metadata: %w", err)
	}

	gRPC, err := transports.NewGRPC(transports.GRPCConfig[proto.WeaviateClient]{
		Host:           conf.GRPCHost,
		Port:           conf.GRPCPort,
		TLS:            conf.Scheme == "https",
		Header:         (*metadata.MD)(&conf.Header),
		DialOpts:       conf.GRPCDialOpts,
		KeepAlive:      gRPCKeepAlive,
		TokenSource:    ts.src,
		MaxMessageSize: meta.GRPCMaxMessageSize,
		NewGRPCClient:  proto.NewWeaviateClient,
	})
	if err != nil {
		return nil, fmt.Errorf("new transport: %w", err)
	}

	// Start the refresh goroutine when all error handing is done,
	// so that we don't accidentally leak a goroutine on early return.
	ctx, cancelTokenSource := context.WithCancel(context.Background())
	go tokenKeepalive(ctx, ts.src, time.After)

	return &transport{
		rest:              rest,
		gRPC:              gRPC,
		timeout:           conf.Timeout,
		MaxMessageSize:    meta.GRPCMaxMessageSize,
		cancelTokenSource: cancelTokenSource,
	}, nil
}

// GRPCHealthRequest checks the standard health service on the gRPC channel.
type GRPCHealthRequest struct{}

func (t *transport) Do(ctx context.Context, req any, dest any) error {
	switch req := req.(type) {
	case GRPCHealthRequest:
		dev.AssertType[*bool](dest, "dest")
		ctx, cancel := context.WithTimeout(ctx, t.timeout.Read)
		defer cancel()

		ready, err := t.gRPC.CheckHealth(ctx)
		if err != nil {
			return err
		}
		*dest.(*bool) = ready
		return nil
	case transports.Endpoint:

		var timeout time.Duration
		switch req.Method() {
		case http.MethodGet, http.MethodHead:
			timeout = t.timeout.Read
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			timeout = t.timeout.Write
		}

		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		return t.rest.Do(ctx, req, dest)
	default:
		var rpc transports.RPC[proto.WeaviateClient]
		var timeout time.Duration

		switch msg := req.(type) {
		case Message[proto.SearchRequest, proto.SearchReply]:
			rpc = newRPC(msg, dest)
			timeout = t.timeout.Read
		case Message[proto.AggregateRequest, proto.AggregateReply]:
			rpc = newRPC(msg, dest)
			timeout = t.timeout.Read
		case Message[proto.TenantsGetRequest, proto.TenantsGetReply]:
			rpc = newRPC(msg, dest)
			timeout = t.timeout.Read
		case Message[proto.BatchObjectsRequest, proto.BatchObjectsReply]:
			rpc = newRPC(msg, dest)
			timeout = t.timeout.Write
		case Message[proto.BatchReferencesRequest, proto.BatchReferencesReply]:
			rpc = newRPC(msg, dest)
			timeout = t.timeout.Write
		case Message[proto.BatchDeleteRequest, proto.BatchDeleteReply]:
			rpc = newRPC(msg, dest)
			timeout = t.timeout.Write
		default:
			dev.Assert(false, "%T does not implement MessageMarshaler for any of the supported request types", msg)
		}

		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		return t.gRPC.Do(ctx, rpc)
	}
}

func newRPC[In RequestMessage, Out ReplyMessage](req Message[In, Out], dest any) transports.RPC[proto.WeaviateClient] {
	dev.AssertType[MessageUnmarshaler[Out]](dest, "dest")
	out := dest.(MessageUnmarshaler[Out])

	body := req.Body()
	dev.AssertNotNil(body, "body")

	return func(ctx context.Context, wc proto.WeaviateClient) error {
		in, err := body.MarshalMessage()
		if err != nil {
			return fmt.Errorf("%s: marshal message: %w", req, err)
		}

		// Call the WeaviateClient method declared by [RPC] on the provided instance.
		rpc := req.Method()
		reply, err := rpc(wc, ctx, in)
		if err != nil {
			return err
		}

		if err := unmarshal(reply, out); err != nil {
			return err
		}
		return nil
	}
}

// unmarshal unmarshals reply Out into dest. A nil dest means the reply can be ignored,
// which returns with a nil error immediately. A nil reply returns an non-nil error.
// A dest that does not implement MessageUnmarshaler[R] returns a non-nil error.
// Otherwise UnmarshalMessage() is called with reply *R and the unmarshaling error is returned.
func unmarshal[Out ReplyMessage](reply *Out, dest any) error {
	if dest == nil {
		return nil
	}
	if reply == nil {
		// Since gRPC client is generated and is essentially a third-party dependency,
		// we cannot guarantee the response to be always non-nil, so we return an error
		// on nil replies instead of doing dev.Assert.
		return errors.New("nil reply")
	}
	if out, ok := dest.(MessageUnmarshaler[Out]); ok {
		if err := out.UnmarshalMessage(reply); err != nil {
			return fmt.Errorf("unmarshal %T: %w", reply, err)
		}
		return nil
	}
	return fmt.Errorf(
		"cannot unmarshal %T into %T: dest does not implement %T",
		reply, dest, *new(MessageUnmarshaler[Out]),
	)
}

type transport struct {
	// Transport for servicing REST requests.
	rest interface {
		Do(context.Context, transports.Endpoint, any) error
	}

	// Maximum message size that can be sent via gRPC transport.
	MaxMessageSize int

	// Transport for servicing gRPC requests.
	gRPC interface {
		Client() proto.WeaviateClient
		CheckHealth(context.Context) (bool, error)
		Do(context.Context, transports.RPC[proto.WeaviateClient]) error
	}

	// An appropriate timeout is applied to each request based on the operation type.
	timeout Timeout

	// cancelTokenSource stops the goroutine refreshing the token.
	cancelTokenSource context.CancelFunc
}

var (
	_ internal.Transport = (*transport)(nil)
	_ io.Closer          = (*transport)(nil)
)

func (t *transport) Close() error {
	defer t.cancelTokenSource()
	if c, ok := t.gRPC.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

// getOpenIDConfigRequest fetches the server's OIDC configuration.
var getOpenIDConfigRequest = transports.StaticEndpoint(http.MethodGet, "/.well-known/openid-configuration")

// Exchanger obtains an [oauth2.TokenSource]. Pretty much every other provider
// besides a "static token source" like API-Key should implement Exchanger to
// use server-defined OpenID configuration in its [oauth2.TokenSource].
type Exchanger interface {
	Exchange(context.Context, oauth2.Config) (oauth2.TokenSource, error)
}

// Default expiry buffer.
const defaultExpiryDelta = 30 * time.Second

type tokenSourcer struct {
	expiryDelta time.Duration // Token expiry buffer, see [oauth2.Token.expiryDelta].
	provider    any           // Authentication provider.

	// src and err are set on the first call to TokenSource.
	src oauth2.TokenSource
	err error
}

// TokenSource must not be called concurrently.
func (ts *tokenSourcer) TokenSource(ctx context.Context, rest *transports.REST) (oauth2.TokenSource, error) {
	if ts.provider != nil && ts.src == nil && ts.err == nil {
		switch provider := ts.provider.(type) {
		case oauth2.TokenSource:
			ts.src = provider
		case Exchanger:
			var resp struct {
				TokenURL string   `json:"href"`
				ClientID string   `json:"clientId"`
				Scopes   []string `json:"scopes"`
			}

			dev.AssertNotNil(rest, "rest")
			if err := rest.Do(ctx, getOpenIDConfigRequest, &resp); err != nil {
				ts.err = fmt.Errorf("get openid configuration: %w", err)
			} else {
				ctx = context.WithoutCancel(ctx) // Pass TokenSource a background context.
				src, err := provider.Exchange(ctx, oauth2.Config{
					ClientID: resp.ClientID,
					Scopes:   resp.Scopes,
					Endpoint: oauth2.Endpoint{
						TokenURL: resp.TokenURL,
					},
				})
				if err != nil {
					ts.err = fmt.Errorf("exchange grant: %w", err)
				} else {
					ts.src, ts.err = expireEarly(src, ts.expiryDelta)
				}
			}
		}
	}
	return ts.src, ts.err
}

// expireEarly returns [oauth2.TokenSource] with an expiry buffer.
func expireEarly(src oauth2.TokenSource, expiryDelta time.Duration) (oauth2.TokenSource, error) {
	dev.AssertNotNil(src, "src")
	t, err := src.Token()
	if err != nil {
		return nil, fmt.Errorf("get token: %w", err)
	}
	return oauth2.ReuseTokenSourceWithExpiry(t, src, expiryDelta), nil
}

// tokenKeepalive prevents the TokenSource from becoming stale during
// prolonged periods of unuse. It repeatedly fetches a new token just
// about when the old one expires. A failed attempt to fetch the token
// is not retried and the function exits early. It is safe to call with
// a nil src. The ctx is different from the context used by src.
//
// The ticker is intentionally a function and not a [time.Ticker]
// or even the chan time.Time itself. The expiration may vary from
// between tokens, so using a ticker with constant interval would
// be incorrect. This does create more garbage, as [time.After] creates
// a fresh [time.Ticker] on every iteration.
func tokenKeepalive(ctx context.Context, src oauth2.TokenSource, tickFunc func(time.Duration) <-chan time.Time) {
	if src == nil {
		return
	}

	// When ExpiresIn is zero, oauth2 will never refresh the token,
	// so pre-empting it like this is not useful. Expiry is an optional value
	// and might not always be populated.
	for t, err := src.Token(); err == nil && t != nil && t.ExpiresIn > 0; t, err = src.Token() {
		select {
		case <-ctx.Done():
			return
		case <-tickFunc(time.Duration(t.ExpiresIn) * time.Second):
		}
	}
}

type BatchStream grpc.BidiStreamingClient[proto.BatchStreamRequest, proto.BatchStreamReply]

// NewStream opens a new batch streaming client.
func (t *transport) NewStream(ctx context.Context) (BatchStream, error) {
	c := t.gRPC.Client()
	dev.AssertNotNil(c, "gRPC client")

	bs, err := c.BatchStream(ctx)
	if err != nil {
		return nil, err
	}
	return bs, nil
}

func (t *transport) MaxSize() int { return t.MaxMessageSize }

const (
	minIdle     = time.Minute      // gRPC recommends clients do not go below 1 minute to avoid DDoS.
	minInterval = 20 * time.Second // Somewhere between the minimum 15s and the default 30s for http.Client.
	minRetry    = 3                // minRetry*minInterval result in 1 minute timeout for gRPC connections.
)

type KeepAlive struct {
	// Idle is the time that the connection must be idle before
	// the first keep-alive probe is sent. If set below 1 minute,
	// a minimum value of 1 minute will be used.
	Idle time.Duration

	// Interval is the time between keep-alive probes.
	// If zero, a default value of 20 seconds is used.
	//
	// When applied to [gRPC connections], [keepalive.ClientParameters.Timeout]
	// is calculated as Interval * Retry.
	//
	// [gRPC connections]: https://github.com/grpc/proposal/blob/master/A8-client-side-keepalive.md#basic-keepalive
	Interval time.Duration

	// Retry is the maximum number of keep-alive probes that
	// can go unanswered before dropping a connection.
	// If zero, a default value of 6 is used.
	//
	// When applied to [gRPC connections], [keepalive.ClientParameters.Timeout]
	// is calculated as Interval * Retry.
	//
	// [gRPC connections]: https://github.com/grpc/proposal/blob/master/A8-client-side-keepalive.md#basic-keepalive
	Retry int

	// If true, client sends keepalive pings even with no active RPCs. If false,
	// when there are no active RPCs, Retry and Interval will be ignored and no
	// keepalive pings will be sent.
	//
	// This setting is only relevant to gRPC connections and must be coordinated with the server.
	// Unless it too has [keepalive.EnforcementPolicy.PermitWithoutStream] enabled, setting it to true
	// in the client will result in server breaking the connection with GOAWAY via.
	PermitWithoutStream bool
}

// If k is not nil, dialOptions returns non-nil configuration for
// [transports.RESTConfig.KeepAlive] and [transports.GRPCConfig.KeepAlive] respectively.
// If k is nil, both values are nil too.
func (k *KeepAlive) dialOptions() (*net.KeepAliveConfig, *keepalive.ClientParameters) {
	if k == nil {
		return nil, nil
	}
	idle := max(minIdle, k.Idle)
	interval := max(minInterval, k.Interval)
	retry := max(minRetry, k.Retry)
	return &net.KeepAliveConfig{
			Enable:   true,
			Idle:     idle,
			Interval: interval,
			Count:    retry,
		}, &keepalive.ClientParameters{
			PermitWithoutStream: k.PermitWithoutStream,
			Time:                idle,
			Timeout:             interval * time.Duration(retry),
		}
}
