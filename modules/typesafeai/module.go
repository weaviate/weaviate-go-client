package typesafeai

import "github.com/weaviate/weaviate-go-client/v6/modules"

func init() {
	modules.Register(*new(Reranker))
}

// Reranker configures the reranker-typesafeai collection module.
// Unset fields inherit the server defaults.
type Reranker struct {
	// BaseURL overrides the provider host. Weaviate appends /v1/systemone.
	BaseURL string `json:"baseURL,omitempty"`
	// Model is the decision model name.
	Model string `json:"model,omitempty"`
}

func (Reranker) Name() string { return "reranker-typesafeai" }
