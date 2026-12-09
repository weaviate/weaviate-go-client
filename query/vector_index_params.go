package query

import "github.com/weaviate/weaviate-go-client/v6/internal/api"

// VectorIndexParams tune the vector index for a single request, overriding the
// collection's vectorIndexConfig for the fields that are set: Ef for HNSW (and
// the HNSW stage of a dynamic index), SearchProbe for HFresh and FilterStrategy
// for a filtered HNSW walk. An index ignores fields it does not know; servers
// older than v1.42 ignore all of them. Not applied by Aggregate.
//
//	query.VectorIndexParams{Ef: 256, FilterStrategy: vectorindex.FilterStrategyACORN}
type VectorIndexParams api.VectorIndexParams

func marshalTargetVectorIndexParams(m map[string]VectorIndexParams) map[string]api.VectorIndexParams {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]api.VectorIndexParams, len(m))
	for target, p := range m {
		out[target] = api.VectorIndexParams(p)
	}
	return out
}
