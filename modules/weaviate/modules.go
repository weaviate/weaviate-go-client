package weaviate

import (
	"github.com/weaviate/weaviate-go-client/v6/internal"
	"github.com/weaviate/weaviate-go-client/v6/modules"
)

func init() {
	modules.Register(*new(Text2Vec))
	modules.Register(*new(Multi2MultiVec))
}

// Text2Vec is a vectorizer for text properties based on the text2vec-weaviate module.
type Text2Vec struct {
	URL        string   `json:"baseURL,omitempty"`
	Properties []string `json:"properties,omitempty"`
	Model      string   `json:"model,omitempty"`
	Dimensions int      `json:"dimensions,omitzero"`
}

func (Text2Vec) Name() string { return "text2vec-weaviate" }

const (
	SnowflakeArcticEmbedMv1_5 = "Snowflake/snowflake-arctic-embed-m-v1.5"
	SnowflakeArcticEmbedLv2_0 = "Snowflake/snowflake-arctic-embed-l-v2.0"
)

type Multi2MultiVec struct {
	URL        string
	Model      string
	ImageField string
}

func (Multi2MultiVec) Name() string { return "multi2multivec-weaviate" }

type multi2multivecJSON struct {
	URL         string   `json:"baseURL,omitempty"`
	Model       string   `json:"model,omitempty"`
	ImageFields []string `json:"imageFields,omitempty"`
}

func (m2v Multi2MultiVec) EncodeMap() (map[string]any, error) {
	var img []string
	if m2v.ImageField != "" {
		img = append(img, m2v.ImageField)
	}

	dest := make(map[string]any)
	if err := internal.Encode(multi2multivecJSON{
		URL:         m2v.URL,
		Model:       m2v.Model,
		ImageFields: img,
	}, dest); err != nil {
		return nil, err
	}
	return dest, nil
}

func (m2v *Multi2MultiVec) DecodeMap(m map[string]any) error {
	var dest multi2multivecJSON
	if err := internal.Decode(m, &dest); err != nil {
		return err
	}
	var img string
	if len(dest.ImageFields) > 0 {
		img = dest.ImageFields[0]
	}
	*m2v = Multi2MultiVec{
		URL:        dest.URL,
		Model:      dest.Model,
		ImageField: img,
	}
	return nil
}
