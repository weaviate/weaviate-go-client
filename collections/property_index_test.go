package collections_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6"
	"github.com/weaviate/weaviate-go-client/v6/collections"
)

func TestPropertyIndexRequests(t *testing.T) {
	ctx := t.Context()
	const indexURL = "/v1/schema/Songs/properties/title/index/"
	tests := []struct {
		name, method, url, body, response string
		status                            int
		call                              func(*testing.T, *collections.ConfigClient)
	}{
		{
			name: "upsert starts a migration", method: http.MethodPut,
			url: indexURL + "searchable", body: `{"tokenization":"field"}`,
			status: http.StatusAccepted, response: `{"status":"STARTED","taskId":"task-1"}`,
			call: func(t *testing.T, c *collections.ConfigClient) {
				got, err := c.UpsertPropertyIndex(ctx, collections.UpsertPropertyIndexOptions{
					PropertyName: "title", IndexType: collections.IndexSearchable, Tokenization: "field",
				})
				require.NoError(t, err)
				assert.Equal(t, collections.PropertyIndexUpdate{Status: "STARTED", TaskID: "task-1"}, got)
			},
		},
		{
			name: "upsert sends an empty object for the default config", method: http.MethodPut,
			url: indexURL + "rangeFilters", body: "{}",
			status: http.StatusOK, response: `{"status":"NO_OP"}`,
			call: func(t *testing.T, c *collections.ConfigClient) {
				got, err := c.UpsertPropertyIndex(ctx, collections.UpsertPropertyIndexOptions{
					PropertyName: "title", IndexType: collections.IndexRangeable,
				})
				require.NoError(t, err)
				assert.Equal(t, collections.PropertyIndexUpdate{Status: "NO_OP"}, got)
			},
		},
		{
			name: "rebuild targets the requested tenants", method: http.MethodPost,
			url:    indexURL + "filterable/rebuild?tenants=one%2Ctwo",
			status: http.StatusAccepted, response: `{"status":"STARTED","taskId":"task-2"}`,
			call: func(t *testing.T, c *collections.ConfigClient) {
				got, err := c.RebuildPropertyIndex(ctx, collections.RebuildPropertyIndexOptions{
					PropertyName: "title", IndexType: collections.IndexFilterable, Tenants: []string{"one", "two"},
				})
				require.NoError(t, err)
				assert.Equal(t, collections.PropertyIndexUpdate{Status: "STARTED", TaskID: "task-2"}, got)
			},
		},
		{
			name: "rebuild propagates the server conflict", method: http.MethodPost,
			url: indexURL + "filterable/rebuild", status: http.StatusConflict, response: `{"error":[{"message":"reindex is already running"}]}`,
			call: func(t *testing.T, c *collections.ConfigClient) {
				_, err := c.RebuildPropertyIndex(ctx, collections.RebuildPropertyIndexOptions{
					PropertyName: "title", IndexType: collections.IndexFilterable,
				})
				var httpErr *weaviate.HTTPError
				require.ErrorAs(t, err, &httpErr)
				assert.Equal(t, http.StatusConflict, httpErr.Code)
			},
		},
		{
			name: "cancel can return no operation", method: http.MethodPost,
			url: indexURL + "searchable/cancel", status: http.StatusAccepted, response: `{"status":"NO_OP"}`,
			call: func(t *testing.T, c *collections.ConfigClient) {
				got, err := c.CancelPropertyReindex(ctx, "title", collections.IndexSearchable)
				require.NoError(t, err)
				assert.Equal(t, collections.PropertyIndexUpdate{Status: "NO_OP"}, got)
			},
		},
		{
			name: "list decodes progress and task ID", method: http.MethodGet,
			url: "/v1/schema/Songs/indexes", status: http.StatusOK,
			response: `{"collection":"Songs","properties":[{"name":"title","dataType":"text","description":"Track title","indexes":[{"type":"searchable","status":"partial","taskId":"task-1","progress":0.5,"tokenization":"word","targetTokenization":"field","algorithm":"wand","targetAlgorithm":"blockmax","migratedTenants":1,"totalTenants":2}]}]}`,
			call: func(t *testing.T, c *collections.ConfigClient) {
				got, err := c.ListPropertyIndexes(ctx)
				require.NoError(t, err)
				assert.Equal(t, []collections.PropertyIndexes{{
					Name: "title", DataType: "text", Description: "Track title",
					Indexes: []collections.PropertyIndexStatus{{
						Type: collections.IndexSearchable, Status: "partial", TaskID: "task-1", Progress: 0.5,
						Tokenization: "word", TargetTokenization: "field", Algorithm: "wand", TargetAlgorithm: "blockmax",
						MigratedTenants: 1, TotalTenants: 2,
					}},
				}}, got)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen := make(chan struct{}, 1)
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/v1/meta" {
					_, _ = io.WriteString(w, `{"version":"1.41.0"}`)
					return
				}

				select {
				case seen <- struct{}{}:
				default:
					t.Error("unexpected extra request")
				}
				assert.Equal(t, tt.method, r.Method)
				assert.Equal(t, tt.url, r.URL.RequestURI())
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				if tt.body != "" {
					assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
					assert.JSONEq(t, tt.body, string(body))
				} else {
					assert.Empty(t, body)
				}
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.response)
			})
			server := httptest.NewServer(handler)
			t.Cleanup(server.Close)
			host, port, err := net.SplitHostPort(server.Listener.Addr().String())
			require.NoError(t, err)
			c, err := weaviate.NewLocal(ctx, weaviate.WithHost(host), weaviate.WithHTTPPort(port))
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, c.Close()) })
			tt.call(t, c.Collections.Use("Songs").Config)
			require.Len(t, seen, 1)
		})
	}
}
