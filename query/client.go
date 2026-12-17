package query

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/weaviate/weaviate-go-client/v6/internal"
	"github.com/weaviate/weaviate-go-client/v6/internal/api"
	"github.com/weaviate/weaviate-go-client/v6/internal/dev"
	"github.com/weaviate/weaviate-go-client/v6/query/boost"
	"github.com/weaviate/weaviate-go-client/v6/query/filter"
	"github.com/weaviate/weaviate-go-client/v6/types"
)

func NewClient(t internal.Transport, rd api.RequestDefaults) *Client {
	dev.AssertNotNil(t, "transport")

	return &Client{
		transport:  t,
		defaults:   rd,
		OverAll:    overAllFunc(t, rd),
		NearVector: nearVectorFunc(t, rd),
		NearObject: nearObjectFunc(t, rd),
		NearMedia:  nearMediaFunc(t, rd),
		NearText:   nearTextFunc(t, rd),
		Hybrid:     hybridFunc(t, rd),
		BM25:       bm25Func(t, rd),
	}
}

type Client struct {
	transport internal.Transport
	defaults  api.RequestDefaults

	OverAll    OverAllFunc
	NearVector NearVectorFunc
	NearObject NearObjectFunc
	NearMedia  NearMediaFunc
	NearText   NearTextFunc
	Hybrid     HybridFunc
	BM25       BM25Func
}

type (
	ReturnMetadata api.ReturnMetadata
	GroupBy        struct {
		Property       string // Property to group by.
		ObjectLimit    int32  // Maximum number of objects per group.
		NumberOfGroups int32  // Maximum number of groups to return.
	}
	Profile struct {
		Shards []ShardProfile
	}
	ShardProfile struct {
		Name     string
		Node     string
		Searches map[string]SearchProfile
	}
	SearchProfile struct {
		Details map[string]string
	}
)

type NestedProperty struct {
	Name                   string
	ReturnProperties       []string
	ReturnNestedProperties []NestedProperty
}

type Reference struct {
	PropertyName     string // Name of the reference property. Required.
	TargetCollection string // Target collection. Required for multi-target reference properties.

	ReturnMetadata         ReturnMetadata   // Select object metadata to return for each reference.
	ReturnVectors          []string         // List vectors to return for each reference in the result set.
	ReturnReferences       []Reference      // Select reference properties to return.
	ReturnNestedProperties []NestedProperty // Return object properties and a subset of their nested properties.

	// Select a subset of properties to return. By default, all properties are returned.
	// To not return any properties, initialize this value to an empty slice explicitly.
	ReturnProperties []string
}

// VectorTarget can be used as an input for a vector similarity search.
type VectorTarget interface {
	// Vectors returns vectors included in the search target.
	Vectors() []api.TargetVector
}

type (
	RerankExpr api.RerankExpr
	SortExpr   api.SortExpr
)

type Result struct {
	Took         time.Duration
	Objects      []Object[map[string]any]
	QueryProfile Profile // Per-shard profiling data. Empty unless requested via [ReturnMetadata].
}

type Object[T any] struct {
	types.Object[T]
	Metadata Metadata
}

type Metadata struct {
	Distance     *float32 // Distance from the search vector. Nil if not requested via [ReturnMetadata].
	Certainty    *float32 // Normalized distance metric. Nil if not requested via [ReturnMetadata].
	Score        *float32
	ExplainScore *string
}

type GroupByResult struct {
	Took         time.Duration
	Objects      []GroupObject[map[string]any]
	Groups       map[string]Group[map[string]any]
	QueryProfile Profile
}

type Group[T any] struct {
	Name                     string
	MinDistance, MaxDistance float32
	Size                     int64
	Objects                  []GroupObject[T]
}

type GroupObject[T any] struct {
	Object[T]
	BelongsToGroup string
}

type Request struct {
	api.RequestDefaults
	Limit                  int32
	Offset                 int32
	AutoLimit              int32
	After                  uuid.UUID
	Filter                 filter.Expr
	Boost                  boost.Expr
	Rerank                 RerankExpr
	Sort                   []SortExpr
	ReturnMetadata         ReturnMetadata
	ReturnVectors          []string
	ReturnReferences       []Reference
	ReturnNestedProperties []NestedProperty
	ReturnProperties       []string
	GroupBy                *GroupBy
	SetSearch              func(*api.SearchRequest)
	Label                  string

	VectorIndexParams       *VectorIndexParams
	TargetVectorIndexParams map[string]VectorIndexParams
}

func query(ctx context.Context, t internal.Transport, r Request) (*Result, error) {
	req := r.Marshal()

	var resp api.SearchResponse
	if err := t.Do(ctx, req, &resp); err != nil {
		return nil, fmt.Errorf("%s: %w", r.Label, err)
	}

	// query was called from the GroupBy() method. This means we should put
	// GroupByResult in the context, as the first return value will be discarded.
	if r.GroupBy != nil {
		groups := internal.MakeMap[string, Group[map[string]any]](len(resp.GroupByResults))
		objects := make([]GroupObject[map[string]any], 0)
		for _, group := range resp.GroupByResults {

			objects = slices.Grow(objects, len(group.Objects))
			for _, obj := range group.Objects {
				objects = append(objects, GroupObject[map[string]any]{
					BelongsToGroup: group.Name,
					Object:         UnmarshalObject(&obj.Object),
				})
			}

			// Create a view into the objects slice rather than allocating a separate one.
			from, to := len(objects)-len(group.Objects), len(objects)
			groups[group.Name] = Group[map[string]any]{
				Name:        group.Name,
				MinDistance: group.MinDistance,
				MaxDistance: group.MaxDistance,
				Size:        group.Size,
				Objects:     objects[from:to],
			}
		}
		internal.SetContextValue(ctx, groupByResultKey, &GroupByResult{
			Took:         resp.Took,
			Groups:       groups,
			Objects:      objects,
			QueryProfile: unmarshalQueryProfile(resp.QueryProfile),
		})
		return nil, nil
	}

	objects := slices.Grow([]Object[map[string]any](nil), len(resp.Results))
	for _, obj := range resp.Results {
		objects = append(objects, UnmarshalObject(&obj))
	}
	return &Result{
		Took:         resp.Took,
		Objects:      objects,
		QueryProfile: unmarshalQueryProfile(resp.QueryProfile),
	}, nil
}

func unmarshalQueryProfile(p *api.QueryProfile) Profile {
	if p == nil {
		return Profile{}
	}

	profile := Profile{Shards: make([]ShardProfile, 0, len(p.Shards))}
	for _, shard := range p.Shards {
		searches := make(map[string]SearchProfile, len(shard.Searches))
		for name, search := range shard.Searches {
			searches[name] = SearchProfile{Details: search.Details}
		}
		profile.Shards = append(profile.Shards, ShardProfile{
			Name:     shard.Name,
			Node:     shard.Node,
			Searches: searches,
		})
	}
	return profile
}

func marshalReturnProperties(properties []string, nested []NestedProperty) []api.ReturnProperty {
	// A nil selection requests all properties. An explicit empty slice requests none.
	if properties == nil && len(nested) == 0 {
		return nil
	}

	out := make([]api.ReturnProperty, len(properties)+len(nested))
	for i, p := range properties {
		out[i] = api.ReturnProperty{Name: p}
	}

	for i, np := range nested {
		out[i+len(properties)] = api.ReturnProperty{
			Name:             np.Name,
			NestedProperties: marshalReturnProperties(np.ReturnProperties, np.ReturnNestedProperties),
		}
	}
	return out
}

func marshalReturnReferences(in []Reference) []api.ReturnReference {
	if len(in) == 0 {
		return nil
	}
	out := make([]api.ReturnReference, len(in))
	for i, ref := range in {
		out[i] = api.ReturnReference{
			PropertyName:     ref.PropertyName,
			TargetCollection: ref.TargetCollection,
			ReturnVectors:    ref.ReturnVectors,
			ReturnMetadata:   api.ReturnMetadata(ref.ReturnMetadata),
			ReturnProperties: marshalReturnProperties(ref.ReturnProperties, ref.ReturnNestedProperties),
		}
	}
	return out
}

func marshalSearchTarget(target VectorTarget) api.SearchTarget {
	dev.AssertNotNil(target, "target")

	out := api.SearchTarget{Vectors: target.Vectors()}
	if cm, ok := target.(interface{ CombinationMethod() api.CombinationMethod }); ok {
		out.CombinationMethod = cm.CombinationMethod()
	}
	return out
}

// UnmarshalObject converts internal result object object into [Object].
func UnmarshalObject(o *api.Object) Object[map[string]any] {
	vectors := internal.MakeMap[string, types.Vector](len(o.Metadata.Vectors))
	for k, v := range o.Metadata.Vectors {
		vectors[k] = types.Vector(v)
	}

	references := internal.MakeMap[string, []types.Object[map[string]any]](len(o.References))
	for k, refs := range o.References {
		objects := make([]types.Object[map[string]any], len(refs))
		for i, ref := range refs {
			objects[i] = UnmarshalObject(&ref).Object
		}
		references[k] = objects
	}

	return Object[map[string]any]{
		Object: types.Object[map[string]any]{
			UUID:          o.Metadata.UUID,
			Collection:    o.Collection,
			Properties:    o.Properties,
			Vectors:       vectors,
			References:    references,
			CreatedAt:     o.Metadata.CreatedAt,
			LastUpdatedAt: o.Metadata.LastUpdatedAt,
		},
		Metadata: Metadata{
			Distance:     o.Metadata.Distance,
			Certainty:    o.Metadata.Certainty,
			Score:        o.Metadata.Score,
			ExplainScore: o.Metadata.ExplainScore,
		},
	}
}

func (r *Request) Marshal() *api.SearchRequest {
	req := &api.SearchRequest{
		RequestDefaults:  r.RequestDefaults,
		Limit:            r.Limit,
		AutoLimit:        r.AutoLimit,
		Offset:           r.Offset,
		After:            r.After,
		Rerank:           api.RerankExpr(r.Rerank),
		ReturnVectors:    r.ReturnVectors,
		ReturnMetadata:   api.ReturnMetadata(r.ReturnMetadata),
		ReturnProperties: marshalReturnProperties(r.ReturnProperties, r.ReturnNestedProperties),
		ReturnReferences: marshalReturnReferences(r.ReturnReferences),

		TargetVectorIndexParams: internal.MakeMap[string, api.VectorIndexParams](len(r.TargetVectorIndexParams)),
	}
	if r.VectorIndexParams != nil {
		req.VectorIndexParams = api.VectorIndexParams(*r.VectorIndexParams)
	}
	for target, p := range r.TargetVectorIndexParams {
		req.TargetVectorIndexParams[target] = api.VectorIndexParams(p)
	}

	for i := range r.Sort {
		req.Sort = append(req.Sort, api.SortExpr(r.Sort[i]))
	}

	if r.Filter != nil {
		if expr := r.Filter.Expr(); expr != nil {
			req.Filter = *expr
		}
	}

	if r.Boost != nil {
		req.Boost = r.Boost.Expr()
	}

	if r.SetSearch != nil {
		r.SetSearch(req)
	}

	if r.GroupBy != nil {
		req.GroupBy = &api.GroupBy{
			Property:       r.GroupBy.Property,
			Limit:          r.GroupBy.ObjectLimit,
			NumberOfGroups: r.GroupBy.NumberOfGroups,
		}
	}
	return req
}

// groupByResultKey is used to pass grouped query results to the GroupBy caller.
var groupByResultKey = internal.ContextKey{}

func queryGroupBy[In any](ctx context.Context, f func(context.Context, In) (*Result, error), in In) (*GroupByResult, error) {
	ctx = internal.ContextWithPlaceholder[GroupByResult](ctx, groupByResultKey)
	if _, err := f(ctx, in); err != nil {
		return nil, err
	}
	return internal.ValueFromContext[GroupByResult](ctx, groupByResultKey), nil
}
