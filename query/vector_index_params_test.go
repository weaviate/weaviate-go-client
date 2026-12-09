package query_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6/collections/vectorindex"
	"github.com/weaviate/weaviate-go-client/v6/internal/api"
	"github.com/weaviate/weaviate-go-client/v6/internal/testkit"
	"github.com/weaviate/weaviate-go-client/v6/query"
)

// TestVectorIndexParams checks that every vector search type forwards the
// per-request vector index params, and that hybrid ignores nested ones.
func TestVectorIndexParams(t *testing.T) {
	rd := api.RequestDefaults{CollectionName: "Songs"}
	params := query.VectorIndexParams{Ef: 256, FilterStrategy: vectorindex.FilterStrategyACORN}
	perTarget := map[string]query.VectorIndexParams{"title_vec": {Ef: 64}}
	target := api.SearchTarget{Vectors: []api.TargetVector{{Vector: api.Vector{Name: "title_vec"}}}}

	for _, tt := range testkit.WithOnly(t, []struct {
		testkit.Only

		name string
		run  func(context.Context, *query.Client) error
		want api.SearchRequest
	}{
		{
			name: "near vector",
			run: func(ctx context.Context, c *query.Client) error {
				_, err := c.NearVector(ctx, query.NearVector{
					Target: query.VectorName("title_vec"), VectorIndexParams: params, TargetVectorIndexParams: perTarget,
				})
				return err
			},
			want: api.SearchRequest{NearVector: &api.NearVector{Target: target}},
		},
		{
			name: "near object",
			run: func(ctx context.Context, c *query.Client) error {
				_, err := c.NearObject(ctx, query.NearObject{
					UUID: testkit.UUID, Target: query.VectorName("title_vec"), VectorIndexParams: params, TargetVectorIndexParams: perTarget,
				})
				return err
			},
			want: api.SearchRequest{NearObject: &api.NearObject{UUID: testkit.UUID, Target: target}},
		},
		{
			name: "near text",
			run: func(ctx context.Context, c *query.Client) error {
				_, err := c.NearText(ctx, query.NearText{
					Concepts: []string{"birds"}, Target: query.VectorName("title_vec"), VectorIndexParams: params, TargetVectorIndexParams: perTarget,
				})
				return err
			},
			want: api.SearchRequest{NearText: &api.NearText{Concepts: []string{"birds"}, Target: target}},
		},
		{
			name: "near media",
			run: func(ctx context.Context, c *query.Client) error {
				_, err := c.NearMedia(ctx, query.NearMedia{
					Media: query.Image("hounds-mid-race=="), Target: query.VectorName("title_vec"),
					VectorIndexParams: params, TargetVectorIndexParams: perTarget,
				})
				return err
			},
			want: api.SearchRequest{NearMedia: &api.NearMedia{Kind: api.MediaImage, Media: "hounds-mid-race==", Target: target}},
		},
		{
			name: "hybrid ignores nested params",
			run: func(ctx context.Context, c *query.Client) error {
				_, err := c.Hybrid(ctx, query.Hybrid{
					Query: "yellow submarine", VectorIndexParams: params, TargetVectorIndexParams: perTarget,
					NearVector: &query.NearVector{
						Target:            query.VectorName("title_vec"),
						VectorIndexParams: query.VectorIndexParams{Ef: 999},
					},
				})
				return err
			},
			want: api.SearchRequest{Hybrid: &api.Hybrid{
				Query:      "yellow submarine",
				NearVector: &api.NearVector{Target: target},
			}},
		},
	}) {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			want.RequestDefaults = rd
			want.VectorIndexParams = api.VectorIndexParams{Ef: 256, FilterStrategy: vectorindex.FilterStrategyACORN}
			want.TargetVectorIndexParams = map[string]api.VectorIndexParams{"title_vec": {Ef: 64}}
			transport := testkit.NewTransport(t, []testkit.Stub[api.SearchRequest, api.SearchResponse]{
				{Request: &want, Response: api.SearchResponse{}},
			})

			require.NoError(t, tt.run(t.Context(), query.NewClient(transport, rd)))
		})
	}
}
