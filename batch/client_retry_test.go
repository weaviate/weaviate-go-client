package batch

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6/internal/api"
	"github.com/weaviate/weaviate-go-client/v6/internal/api/ssb"
)

type retryTestStream struct {
	ctx    context.Context
	sent   chan struct{}
	events chan ssb.Event
	closed chan struct{}
}

func (s *retryTestStream) NewStream(context.Context) (ssb.Stream, error) { return s, nil }
func (s *retryTestStream) NewRequest() ssb.BatchRequest                  { return retryTestRequest{} }
func (s *retryTestStream) Prepare(ssb.Data) (any, error)                 { return struct{}{}, nil }
func (s *retryTestStream) Send(any) error {
	select {
	case s.sent <- struct{}{}:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}
func (s *retryTestStream) Recv() (ssb.Event, error) {
	select {
	case event := <-s.events:
		return event, nil
	case <-s.closed:
		return ssb.Event{}, io.EOF
	case <-s.ctx.Done():
		return ssb.Event{}, s.ctx.Err()
	}
}
func (s *retryTestStream) Close() error { close(s.closed); return nil }

type retryTestRequest struct{}

func (retryTestRequest) Add(any) (bool, bool) { return true, true }

func TestWaitReportsFinalOutcome(t *testing.T) {
	transient := errors.New("transient")
	final := errors.New("final")
	for _, tc := range []struct {
		name  string
		first error
		last  error
	}{
		{name: "success"},
		{name: "failure", last: final},
		{name: "retry succeeds", first: transient},
		{name: "retry fails", first: transient, last: final},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			s := &retryTestStream{ctx: ctx, sent: make(chan struct{}), events: make(chan ssb.Event), closed: make(chan struct{})}
			client := ssb.NewClient(ssb.ClientConfig{Context: ctx, Transport: s, QueueSize: 1, BatchSize: 1, Reconnect: ssb.ReconnectPolicy{Limit: 1, DelayFunc: func(int) time.Duration { return 0 }}, CanRetry: func(_ string, n int, _ error) bool { return tc.first != nil && n < 1 }})
			id := uuid.New()
			inner, err := client.Add(ctx, ssb.Data{Object: &api.BatchObject{UUID: id}})
			require.NoError(t, err)
			task := &Task{t: inner}
			s.events <- ssb.Event{Started: true}
			result := func(err error) {
				select {
				case <-s.sent:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				s.events <- ssb.Event{Ack: true}
				results := &ssb.Results{}
				if err == nil {
					results.OK = []string{id.String()}
				} else {
					results.Failed = map[string]error{id.String(): err}
				}
				s.events <- ssb.Event{Results: results}
			}
			if tc.first != nil {
				result(tc.first)
			}
			result(tc.last)
			done := make(chan error, 1)
			go func() { done <- task.Wait() }()
			select {
			case err := <-done:
				require.ErrorIs(t, err, tc.last)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			require.NoError(t, client.Close())
		})
	}
}
