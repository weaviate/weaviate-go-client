package weaviate_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestIsGRPCReady(t *testing.T) {
	rest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/meta":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"version":"1.41.0"}`)
		case "/v1/.well-known/ready":
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(rest.Close)
	restURL, err := url.Parse(rest.URL)
	require.NoError(t, err)

	for _, tc := range []struct {
		name      string
		register  bool
		serving   healthpb.HealthCheckResponse_ServingStatus
		cancel    bool
		wantReady bool
		wantCode  codes.Code
	}{
		{name: "serving", register: true, serving: healthpb.HealthCheckResponse_SERVING, wantReady: true},
		{name: "not serving", register: true, serving: healthpb.HealthCheckResponse_NOT_SERVING},
		{name: "not a health endpoint", wantCode: codes.Unimplemented},
		{name: "canceled", register: true, cancel: true, wantCode: codes.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lis, err := net.Listen("tcp4", "127.0.0.1:0")
			require.NoError(t, err)
			grpcServer := grpc.NewServer(grpc.UnaryInterceptor(func(
				ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
			) (any, error) {
				md, _ := metadata.FromIncomingContext(ctx)
				if got := md.Get("x-test-health"); len(got) != 1 || got[0] != "startup" {
					return nil, status.Error(codes.InvalidArgument, "missing configured header")
				}
				if got := md.Get("authorization"); len(got) != 1 || got[0] != "Bearer test-key" {
					return nil, status.Error(codes.Unauthenticated, "missing configured credentials")
				}
				return handler(ctx, req)
			}))
			t.Cleanup(grpcServer.Stop)
			if tc.register {
				h := health.NewServer()
				h.SetServingStatus("", tc.serving)
				healthpb.RegisterHealthServer(grpcServer, h)
			}
			go func() { _ = grpcServer.Serve(lis) }()
			host, port, err := net.SplitHostPort(lis.Addr().String())
			require.NoError(t, err)

			var methods []string
			client, err := weaviate.NewLocal(t.Context(),
				weaviate.WithHTTPHost(restURL.Hostname()),
				weaviate.WithHTTPPort(restURL.Port()),
				weaviate.WithGRPCHost(host),
				weaviate.WithGRPCPort(port),
				weaviate.WithReadTimeout(2*time.Second),
				weaviate.WithHeader(http.Header{"X-Test-Health": {"startup"}}),
				weaviate.WithAPIKey("test-key"),
				weaviate.WithGRPCDialOptions([]grpc.DialOption{grpc.WithChainUnaryInterceptor(func(
					ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
					invoke grpc.UnaryInvoker, opts ...grpc.CallOption,
				) error {
					methods = append(methods, method)
					deadline, ok := ctx.Deadline()
					require.True(t, ok, "health call should apply the read timeout")
					require.LessOrEqual(t, time.Until(deadline), 2*time.Second)
					return invoke(ctx, method, req, reply, cc, opts...)
				})}),
			)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Close()) })
			require.Empty(t, methods, "the constructor must remain lazy")
			restReady, err := client.IsReady(t.Context())
			require.NoError(t, err)
			require.True(t, restReady)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancel {
				cancel()
			}
			ready, err := client.IsGRPCReady(ctx)
			require.Equal(t, tc.wantReady, ready)
			require.Equal(t, tc.wantCode, status.Code(err), "error: %v", err)
			require.Equal(t, []string{healthpb.Health_Check_FullMethodName}, methods)
		})
	}
}
