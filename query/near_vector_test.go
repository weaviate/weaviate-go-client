package query_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6/collections/vectorindex"
	"github.com/weaviate/weaviate-go-client/v6/internal/api"
	"github.com/weaviate/weaviate-go-client/v6/internal/testkit"
	"github.com/weaviate/weaviate-go-client/v6/query"
	"github.com/weaviate/weaviate-go-client/v6/query/boost"
	"github.com/weaviate/weaviate-go-client/v6/query/filter"
	"github.com/weaviate/weaviate-go-client/v6/types"
)

var (
	singleVector = []float32{1, 2, 3}
	multiVector  = [][]float32{{1, 2, 3}, {4, 5, 6}}
)

func TestNearVector(t *testing.T) {
	rd := api.RequestDefaults{
		CollectionName:   "Songs",
		Tenant:           "john_doe",
		ConsistencyLevel: api.ConsistencyLevelQuorum,
	}

	for _, tt := range testkit.WithOnly(t, []struct {
		testkit.Only

		name  string
		nv    query.NearVector
		stubs []testkit.Stub[api.SearchRequest, api.SearchResponse]
		want  *query.Result // Expected return value.
		err   testkit.Error
	}{
		{
			name: "request ok",
			nv: query.NearVector{
				Limit:      1,
				Offset:     2,
				AutoLimit:  3,
				After:      testkit.UUID,
				Similarity: query.Distance(.456),
				Target: &types.Vector{
					Single: singleVector,
				},
				Filter: filter.And{
					filter.Not{
						P: &filter.Cond{
							Target:   "album",
							Operator: filter.Like,
							Value:    ".*Blood",
						},
					},
					filter.Or{
						&filter.Cond{
							Target:   filter.Len("tags"),
							Operator: filter.LessThanEqual,
							Value:    int64(22),
						},
						&filter.Cond{
							Target:   "tags",
							Operator: filter.ContainsNone,
							Value:    []string{"#doom", "#punk"},
						},
						&filter.Cond{
							Target:   filter.Reference("performedBy").Count(),
							Operator: filter.Equal,
							Value:    int64(4),
						},
					},
				},
				Boost: boost.PropertyValue{Property: "lyrics"},
				Rerank: query.RerankExpr{
					Property: "lyrics",
					Query:    "not too satanic",
				},
				ReturnMetadata: query.ReturnMetadata{
					CreatedAt:    true,
					LastUpdateAt: true,
					Distance:     true,
					Certainty:    true,
					Score:        true,
					ExplainScore: true,
				},
				ReturnVectors:    []string{"title_vec", "lyrics_vec"},
				ReturnProperties: []string{"title", "duration_sec", "release_date"},
				ReturnNestedProperties: []query.NestedProperty{
					{
						Name: "label",
						ReturnNestedProperties: []query.NestedProperty{
							{Name: "name"},
							{Name: "logo"},
							{
								Name: "address",
								ReturnNestedProperties: []query.NestedProperty{
									{Name: "street"},
									{Name: "building_nr"},
								},
							},
						},
					},
				},
				ReturnReferences: []query.Reference{
					{
						PropertyName:     "hasAwards",
						TargetCollection: "GrammyAward",
						ReturnProperties: []string{"categories"},
					},
					{
						PropertyName:     "hasAwards",
						TargetCollection: "TonyAward",
						ReturnVectors:    []string{"recording_vec"},
					},
				},
			},
			stubs: []testkit.Stub[api.SearchRequest, api.SearchResponse]{
				{
					Request: &api.SearchRequest{
						RequestDefaults: rd,
						Limit:           1,
						Offset:          2,
						AutoLimit:       3,
						After:           testkit.UUID,
						Filter: api.FilterExpr{
							Operator: api.FilterOperatorAnd,
							Exprs: []api.FilterExpr{
								{
									Operator: api.FilterOperatorNot,
									Exprs: []api.FilterExpr{{
										Operator: api.FilterOperatorLike,
										Target:   []string{"album"},
										Value:    ".*Blood",
									}},
								},
								{
									Operator: api.FilterOperatorOr,
									Exprs: []api.FilterExpr{
										{
											Operator: api.FilterOperatorLessThanEqual,
											Target:   []string{"len(tags)"},
											Value:    int64(22),
										},
										{
											Operator: api.FilterOperatorContainsNone,
											Target:   []string{"tags"},
											Value:    []string{"#doom", "#punk"},
										},
										{
											Operator: api.FilterOperatorEqual,
											Target:   []string{"count(performedBy)"},
											Value:    int64(4),
										},
									},
								},
							},
						},
						Boost: api.BoostExpr{
							Conds: []api.BoostCond{
								{Func: api.BoostFunc{
									PropertyValue: &api.PropertyValue{
										Property: "lyrics",
									},
								}},
							},
						},
						Rerank: api.RerankExpr{
							Property: "lyrics",
							Query:    "not too satanic",
						},
						ReturnMetadata: api.ReturnMetadata{
							CreatedAt:    true,
							LastUpdateAt: true,
							Distance:     true,
							Certainty:    true,
							Score:        true,
							ExplainScore: true,
						},
						ReturnVectors: []string{"title_vec", "lyrics_vec"},
						ReturnProperties: []api.ReturnProperty{
							{Name: "title"},
							{Name: "duration_sec"},
							{Name: "release_date"},
							{
								Name: "label",
								NestedProperties: []api.ReturnProperty{
									{Name: "name"},
									{Name: "logo"},
									{
										Name: "address",
										NestedProperties: []api.ReturnProperty{
											{Name: "street"},
											{Name: "building_nr"},
										},
									},
								},
							},
						},
						ReturnReferences: []api.ReturnReference{
							{
								PropertyName:     "hasAwards",
								TargetCollection: "GrammyAward",
								ReturnProperties: []api.ReturnProperty{
									{Name: "categories"},
								},
							},
							{
								PropertyName:     "hasAwards",
								TargetCollection: "TonyAward",
								ReturnVectors:    []string{"recording_vec"},
							},
						},
						NearVector: &api.NearVector{
							Similarity: api.VectorSimilarity{
								Distance: testkit.Ptr(.456),
							},
							Target: api.SearchTarget{
								Vectors: []api.TargetVector{{
									Vector: api.Vector{Single: singleVector},
								}},
							},
						},
					},
					Response: api.SearchResponse{
						Took: 92 * time.Second,
						Results: []api.Object{
							{
								Collection: "Songs",
								Metadata: api.ObjectMetadata{
									UUID:          testkit.UUID,
									CreatedAt:     &testkit.Now,
									LastUpdatedAt: &testkit.Now,
									Distance:      testkit.Ptr[float32](.123),
									Certainty:     testkit.Ptr[float32](.4),
									Score:         testkit.Ptr[float32](10),
									ExplainScore:  testkit.Ptr("10/10"),
									Vectors: api.Vectors{
										"title_vec":  {Name: "title_vec", Single: singleVector},
										"lyrics_vec": {Name: "lyrics_vec", Multi: multiVector},
									},
								},
								Properties: map[string]any{
									"title":        "High Speed Dirt",
									"duration_sec": 252,
									"release_date": testkit.Now,
									"label": map[string]any{
										"name": "Capitol Records",
										"logo": "logo.png",
										"address": map[string]any{
											"street":      "Vine St",
											"building_nr": 1750,
										},
									},
								},
								References: map[string][]api.Object{
									"hasAwards": {
										{
											Collection: "GrammyAward",
											Properties: map[string]any{
												"categories": []string{"thrash_metal", "heavy_metal"},
											},
										},
										{
											Collection: "TonyAward",
											Metadata: api.ObjectMetadata{
												UUID: testkit.UUID,
												Vectors: api.Vectors{
													"recording_vec": {
														Name:   "recording_vec",
														Single: []float32{4, 5, 6},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			want: &query.Result{
				Took: 92 * time.Second,
				Objects: []query.Object[map[string]any]{
					{
						Object: types.Object[map[string]any]{
							Collection: "Songs",
							UUID:       testkit.UUID,
							Properties: map[string]any{
								"title":        "High Speed Dirt",
								"duration_sec": 252,
								"release_date": testkit.Now,
								"label": map[string]any{
									"name": "Capitol Records",
									"logo": "logo.png",
									"address": map[string]any{
										"street":      "Vine St",
										"building_nr": 1750,
									},
								},
							},
							References: map[string][]types.Object[map[string]any]{
								"hasAwards": {
									{
										Collection: "GrammyAward",
										Properties: map[string]any{
											"categories": []string{"thrash_metal", "heavy_metal"},
										},
									},
									{
										Collection: "TonyAward",
										UUID:       testkit.UUID,
										Vectors: types.Vectors{
											"recording_vec": {
												Name:   "recording_vec",
												Single: []float32{4, 5, 6},
											},
										},
									},
								},
							},
							Vectors: types.Vectors{
								"title_vec":  {Name: "title_vec", Single: singleVector},
								"lyrics_vec": {Name: "lyrics_vec", Multi: multiVector},
							},
							CreatedAt:     &testkit.Now,
							LastUpdatedAt: &testkit.Now,
						},
						Metadata: query.Metadata{
							Distance:     testkit.Ptr[float32](.123),
							Certainty:    testkit.Ptr[float32](.4),
							Score:        testkit.Ptr[float32](10),
							ExplainScore: testkit.Ptr("10/10"),
						},
					},
				},
			},
		},
		{
			name: "with vector index params",
			nv: query.NearVector{
				Target: query.VectorName("title_vec"),
				VectorIndexParams: &query.VectorIndexParams{
					Ef:             256,
					FilterStrategy: vectorindex.FilterStrategyACORN,
				},
				TargetVectorIndexParams: map[string]query.VectorIndexParams{
					"title_vec": {Ef: 64},
				},
			},
			stubs: []testkit.Stub[api.SearchRequest, api.SearchResponse]{
				{
					Request: &api.SearchRequest{
						RequestDefaults: rd,
						NearVector: &api.NearVector{
							Target: api.SearchTarget{
								Vectors: []api.TargetVector{{Vector: api.Vector{Name: "title_vec"}}},
							},
						},
						VectorIndexParams: api.VectorIndexParams{
							Ef:             256,
							FilterStrategy: vectorindex.FilterStrategyACORN,
						},
						TargetVectorIndexParams: map[string]api.VectorIndexParams{
							"title_vec": {Ef: 64},
						},
					},
					Response: api.SearchResponse{
						Took: 92 * time.Second,
						Results: []api.Object{
							{
								Collection: "Songs",
								Metadata:   api.ObjectMetadata{UUID: testkit.UUID},
							},
						},
					},
				},
			},
			want: &query.Result{
				Took: 92 * time.Second,
				Objects: []query.Object[map[string]any]{
					{
						Object: types.Object[map[string]any]{
							Collection: "Songs",
							UUID:       testkit.UUID,
						},
					},
				},
			},
		},
		{
			name: "request error",
			stubs: []testkit.Stub[api.SearchRequest, api.SearchResponse]{
				{Err: testkit.ErrWhaam},
			},
			err: testkit.ExpectError,
		},
	}) {
		t.Run(tt.name, func(t *testing.T) {
			transport := testkit.NewTransport(t, tt.stubs)

			c := query.NewClient(transport, rd)
			require.NotNil(t, c, "client")

			got, err := c.NearVector(t.Context(), tt.nv)
			tt.err.Require(t, err, "near vector query")
			require.EqualExportedValues(t, tt.want, got, "query result")
		})
	}

	t.Run("group by", func(t *testing.T) {
		for _, tt := range []struct {
			name    string
			nv      query.NearVector // Object to be inserted.
			groupBy query.GroupBy    // GroupBy clause.
			stubs   []testkit.Stub[api.SearchRequest, api.SearchResponse]
			want    *query.GroupByResult // Expected return value.
			err     testkit.Error
		}{
			{
				name: "request ok",
				nv: query.NearVector{
					Similarity: query.Certainty(.123),
					Target: &types.Vector{
						Single: singleVector,
					},
				},
				groupBy: query.GroupBy{
					Property:       "album",
					ObjectLimit:    2,
					NumberOfGroups: 2,
				},
				stubs: []testkit.Stub[api.SearchRequest, api.SearchResponse]{
					{
						Request: &api.SearchRequest{
							RequestDefaults: rd,
							NearVector: &api.NearVector{
								Similarity: api.VectorSimilarity{
									Certainty: testkit.Ptr(.123),
								},
								Target: api.SearchTarget{
									Vectors: []api.TargetVector{{
										Vector: api.Vector{Single: singleVector},
									}},
								},
							},
							GroupBy: &api.GroupBy{
								Property:       "album",
								Limit:          2,
								NumberOfGroups: 2,
							},
						},
						Response: api.SearchResponse{
							Took: 92 * time.Second,
							GroupByResults: []api.Group{
								{
									Name:        "Countdown To Extinction",
									MinDistance: .123,
									MaxDistance: .456,
									Size:        2,
									Objects: []api.GroupObject{
										{
											BelongsToGroup: "Countdown To Extinction",
											Object: api.Object{
												Properties: map[string]any{
													"title": "High Speed Dirt",
												},
											},
										},
										{
											BelongsToGroup: "Countdown To Extinction",
											Object: api.Object{
												Properties: map[string]any{
													"title": "Architechture Of Aggression",
												},
											},
										},
									},
								},
								{
									Name:        "Youthanasia",
									MinDistance: .321,
									MaxDistance: .654,
									Size:        1,
									Objects: []api.GroupObject{
										{
											BelongsToGroup: "Youthanasia",
											Object: api.Object{
												Properties: map[string]any{
													"title": "New World Order",
												},
											},
										},
									},
								},
							},
						},
					},
				},
				want: &query.GroupByResult{
					Took: 92 * time.Second,
					Objects: []query.GroupObject[map[string]any]{
						{
							BelongsToGroup: "Countdown To Extinction",
							Object: query.Object[map[string]any]{
								Object: types.Object[map[string]any]{
									Properties: map[string]any{
										"title": "High Speed Dirt",
									},
								},
							},
						},
						{
							BelongsToGroup: "Countdown To Extinction",
							Object: query.Object[map[string]any]{
								Object: types.Object[map[string]any]{
									Properties: map[string]any{
										"title": "Architechture Of Aggression",
									},
								},
							},
						},
						{
							BelongsToGroup: "Youthanasia",
							Object: query.Object[map[string]any]{
								Object: types.Object[map[string]any]{
									Properties: map[string]any{
										"title": "New World Order",
									},
								},
							},
						},
					},
					Groups: map[string]query.Group[map[string]any]{
						"Countdown To Extinction": {
							Name:        "Countdown To Extinction",
							MinDistance: .123,
							MaxDistance: .456,
							Size:        2,
							Objects: []query.GroupObject[map[string]any]{
								{
									BelongsToGroup: "Countdown To Extinction",
									Object: query.Object[map[string]any]{
										Object: types.Object[map[string]any]{
											Properties: map[string]any{
												"title": "High Speed Dirt",
											},
										},
									},
								},
								{
									BelongsToGroup: "Countdown To Extinction",
									Object: query.Object[map[string]any]{
										Object: types.Object[map[string]any]{
											Properties: map[string]any{
												"title": "Architechture Of Aggression",
											},
										},
									},
								},
							},
						},
						"Youthanasia": {
							Name:        "Youthanasia",
							MinDistance: .321,
							MaxDistance: .654,
							Size:        1,
							Objects: []query.GroupObject[map[string]any]{
								{
									BelongsToGroup: "Youthanasia",
									Object: query.Object[map[string]any]{
										Object: types.Object[map[string]any]{
											Properties: map[string]any{
												"title": "New World Order",
											},
										},
									},
								},
							},
						},
					},
				},
			},
			{
				name: "request error",
				stubs: []testkit.Stub[api.SearchRequest, api.SearchResponse]{
					{Err: testkit.ErrWhaam},
				},
				err: testkit.ExpectError,
			},
		} {
			t.Run(tt.name, func(t *testing.T) {
				transport := testkit.NewTransport(t, tt.stubs)

				c := query.NewClient(transport, rd)
				require.NotNil(t, c, "client")

				got, err := c.NearVector.GroupBy(t.Context(), tt.nv, tt.groupBy)
				tt.err.Require(t, err, "near vector query")
				require.EqualExportedValues(t, tt.want, got, "query result")
			})
		}
	})
}

func TestVectorSimilarity(t *testing.T) {
	t.Run("not set", func(t *testing.T) {
		var s query.VectorSimilarity
		assert.Nil(t, s.Distance(), "distance")
		assert.Nil(t, s.Certainty(), "certainty")
	})

	t.Run("distance", func(t *testing.T) {
		s := query.Distance(.1)
		assert.Equal(t, s.Distance(), testkit.Ptr(.1), "distance")
		assert.Nil(t, s.Certainty(), "certainty")
	})

	t.Run("certainty", func(t *testing.T) {
		s := query.Certainty(.1)
		assert.Equal(t, s.Certainty(), testkit.Ptr(.1), "certainty")
		assert.Nil(t, s.Distance(), "distance")
	})
}
