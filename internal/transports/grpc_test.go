//nolint:errcheck
package transports_test

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6/internal/testkit"
	"github.com/weaviate/weaviate-go-client/v6/internal/transports"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestNewGRPC(t *testing.T) {
	grpc, err := transports.NewGRPC(transports.GRPCConfig[any]{
		Host: "example.com",
		Port: "12345",

		NewGRPCClient: func(channel grpc.ClientConnInterface) any {
			require.NotNil(t, channel, "grpc channel")
			if assert.IsType(t, (*grpc.ClientConn)(nil), channel) {
				conn := channel.(*grpc.ClientConn)
				require.Equal(t, "dns:///example.com:12345", conn.CanonicalTarget(), "canonical target")
			}
			return struct{}{}
		},
	})

	require.NoError(t, err)
	require.NotNil(t, grpc, "grpc transport")
}

func TestGRPC_Do(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		gRPC, err := transports.NewGRPC(transports.GRPCConfig[any]{
			NewGRPCClient: func(channel grpc.ClientConnInterface) any {
				return 92
			},
		})
		require.NoError(t, err, "create grpc transport")
		require.NotNil(t, gRPC, "grpc transport")

		require.NoError(t, gRPC.Do(t.Context(), func(_ context.Context, client any) error {
			assert.Equal(t, 92, client, "injected client")
			return nil
		}), "request error")
	})

	t.Run("with error", func(t *testing.T) {
		grpc, err := transports.NewGRPC(transports.GRPCConfig[any]{
			NewGRPCClient: func(channel grpc.ClientConnInterface) any {
				return 92
			},
		})
		require.NoError(t, err, "create grpc transport")
		require.NotNil(t, grpc, "grpc transport")

		require.ErrorIs(t, grpc.Do(t.Context(), func(_ context.Context, client any) error {
			assert.Equal(t, 92, client, "injected client")
			return testkit.ErrWhaam
		}), testkit.ErrWhaam, "request error")
	})

	t.Run("default headers", func(t *testing.T) {
		// Arrange: start a local gRPC server and register a handler with assertions.
		srv := startTestService(t, func(_ any, ctx context.Context, _ func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
			md, ok := metadata.FromIncomingContext(ctx)
			assert.True(t, ok, "incoming context should contain metadata")
			assert.Subset(t, md, metadata.MD{"x-findme": {"foo"}}, "default headers not present in request metadata")
			return nil, nil
		})

		gRPC, err := transports.NewGRPC(transports.GRPCConfig[grpc.ClientConnInterface]{
			Host:          srv.Host(),
			Port:          srv.Port(),
			Header:        &metadata.MD{"X-FindMe": {"foo"}},
			NewGRPCClient: func(channel grpc.ClientConnInterface) grpc.ClientConnInterface { return channel },
		})
		require.NoError(t, err, "new grpc transport")

		// Act: our handler above will verify that the request included expected headers.
		assert.NoError(t, gRPC.Do(t.Context(), doEmpty(srv.MethodName())), "unary rpc")

		// Streaming RPCs (e.g. batch) must carry the same headers.
		gRPC.Do(t.Context(), func(ctx context.Context, client grpc.ClientConnInterface) error {
			stream, err := client.NewStream(ctx, srv.StreamDesc(), srv.StreamName())
			require.NoError(t, err, "open stream")
			require.NoError(t, stream.CloseSend(), "close stream")
			return stream.RecvMsg(new(emptypb.Empty)) // Wait for the server to close the stream.
		})
	})

	t.Run("credentials", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			tls  bool
			ts   oauth2.TokenSource
		}{
			{tls: false, ts: nil},
			{tls: false, ts: oauth2.StaticTokenSource(&oauth2.Token{
				AccessToken: "api-key",
			})},
		} {
			t.Run(fmt.Sprintf("tls=%t auth=%t", tt.tls, tt.ts != nil), func(t *testing.T) {
				// Arrange: start a local gRPC server and register a handler with assertions.
				srv := startTestService(t, func(_ any, ctx context.Context, _ func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					if tt.ts != nil {
						md, ok := metadata.FromIncomingContext(ctx)
						assert.True(t, ok, "incoming context should contain metadata")
						tok, err := tt.ts.Token()
						assert.NoError(t, err, "get token from %T", tt.ts)
						assert.Subset(t, md, metadata.MD{"authorization": {"Bearer " + tok.AccessToken}})
					}

					return nil, nil
				})

				gRPC, err := transports.NewGRPC(transports.GRPCConfig[grpc.ClientConnInterface]{
					Host:          srv.Host(),
					Port:          srv.Port(),
					TLS:           tt.tls,
					TokenSource:   tt.ts,
					NewGRPCClient: func(channel grpc.ClientConnInterface) grpc.ClientConnInterface { return channel },
				})
				require.NoError(t, err, "new grpc transport")

				// Act / Assert
				assert.NoError(t, gRPC.Do(t.Context(), doEmpty(srv.MethodName())), "unary rpc")

				// TODO(dyma): add test case for streaming RPC
			})
		}
	})

	t.Run("dial opts", func(t *testing.T) {
		// Arrange: start a local gRPC server and register a handler with assertions.
		srv := startTestService(t, func(_ any, ctx context.Context, _ func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
			md, ok := metadata.FromIncomingContext(ctx)
			assert.True(t, ok, "incoming context should contain metadata")
			assert.Subset(t, md, metadata.MD{
				"user-agent": {"Gunther" + " " + "grpc-go/" + grpc.Version},
			}, "user-agent not present in request metadata")
			return nil, nil
		})

		gRPC, err := transports.NewGRPC(transports.GRPCConfig[grpc.ClientConnInterface]{
			Host: srv.Host(),
			Port: srv.Port(),
			DialOpts: []grpc.DialOption{
				grpc.WithUserAgent("Gunther"),
			},
			NewGRPCClient: func(channel grpc.ClientConnInterface) grpc.ClientConnInterface { return channel },
		})
		require.NoError(t, err, "new grpc transport")

		assert.NoError(t, gRPC.Do(t.Context(), doEmpty(srv.MethodName())), "unary rpc")
	})
}

// doEmpty returns an RPC call for method with an empty body.
func doEmpty(method string) transports.RPC[grpc.ClientConnInterface] {
	return func(ctx context.Context, client grpc.ClientConnInterface) error {
		return client.Invoke(ctx, method, nil, new(emptypb.Empty))
	}
}

type testService struct {
	lis  net.Listener
	srv  *grpc.Server
	host string
	port string
}

// startTestService starts a local TCP [net.Listener] and creates a [grpc.Server]
// using that listener. The mh handler can be used to make assertions about the
// request or control how the requeset is processed.
//
// All resources are freed via [testing.T.Cleanup] hook.
func startTestService(t *testing.T, mh grpc.MethodHandler) *testService {
	lis, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	t.Cleanup(func() { lis.Close() })

	addr := strings.Split(lis.Addr().String(), ":")
	srv := grpc.NewServer()
	srv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "testService",
		Methods: []grpc.MethodDesc{
			{MethodName: "Test", Handler: mh},
		},
		Streams: []grpc.StreamDesc{{
			StreamName:    "TestStream",
			ClientStreams: true,
			ServerStreams: true,
			Handler: func(srv any, ss grpc.ServerStream) error {
				_, err := mh(srv, ss.Context(), ss.RecvMsg, nil)
				return err
			},
		}},
	}, nil)

	go srv.Serve(lis)
	t.Cleanup(srv.Stop)

	return &testService{
		lis:  lis,
		srv:  srv,
		host: addr[0],
		port: addr[1],
	}
}

func (ts *testService) Host() string       { return ts.host }
func (ts *testService) Port() string       { return ts.port }
func (ts *testService) MethodName() string { return "/testService/Test" }
func (ts *testService) StreamName() string { return "/testService/TestStream" }

func (ts *testService) StreamDesc() *grpc.StreamDesc {
	return &grpc.StreamDesc{ClientStreams: true, ServerStreams: true}
}
