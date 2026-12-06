package api

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/weaviate/weaviate-go-client/v6/internal/api/internal/gen/rest"
	"github.com/weaviate/weaviate-go-client/v6/internal/transports"
)

type (
	IndexStatusResponse = rest.IndexStatusResponse
	IndexUpdateResponse = rest.IndexUpdateResponse
	IndexUpsertConfig   = rest.IndexUpsertRequest
)

type ListPropertyIndexesRequest struct {
	transports.BaseEndpoint
	RequestDefaults
}

func (*ListPropertyIndexesRequest) Method() string { return http.MethodGet }
func (r *ListPropertyIndexesRequest) Path() string {
	return "/schema/" + url.PathEscape(r.CollectionName) + "/indexes"
}

// PropertyIndexTarget addresses one inverted index of a collection property.
type PropertyIndexTarget struct {
	transports.BaseEndpoint
	RequestDefaults
	PropertyName string
	IndexType    PropertyIndexType
}

func (r PropertyIndexTarget) Path() string {
	return "/schema/" + url.PathEscape(r.CollectionName) +
		"/properties/" + url.PathEscape(r.PropertyName) +
		"/index/" + url.PathEscape(string(r.IndexType))
}

type UpsertPropertyIndexRequest struct {
	PropertyIndexTarget
	Config IndexUpsertConfig
}

func (*UpsertPropertyIndexRequest) Method() string { return http.MethodPut }
func (r *UpsertPropertyIndexRequest) Body() any    { return &r.Config }

type RebuildPropertyIndexRequest struct {
	PropertyIndexTarget
	Tenants []string
}

func (*RebuildPropertyIndexRequest) Method() string { return http.MethodPost }
func (r *RebuildPropertyIndexRequest) Path() string {
	return r.PropertyIndexTarget.Path() + "/rebuild"
}
func (r *RebuildPropertyIndexRequest) Query() url.Values {
	if len(r.Tenants) == 0 {
		return nil
	}
	return url.Values{"tenants": {strings.Join(r.Tenants, ",")}}
}

type CancelPropertyReindexRequest struct {
	PropertyIndexTarget
}

func (*CancelPropertyReindexRequest) Method() string { return http.MethodPost }
func (r *CancelPropertyReindexRequest) Path() string {
	return r.PropertyIndexTarget.Path() + "/cancel"
}
