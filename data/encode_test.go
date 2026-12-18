package data_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6/data"
	"github.com/weaviate/weaviate-go-client/v6/internal/api"
	"github.com/weaviate/weaviate-go-client/v6/types"
)

func TestEncode(t *testing.T) {
	type Song struct {
		Title    string               `json:"title"`
		Duration int                  `json:"duration_sec"`
		Artist   string               `json:"artist"`
		Location types.GeoCoordinates `json:"location"`
	}

	t.Run("ok", func(t *testing.T) {
		song, err := data.Encode(&Song{
			Title:    "This Is My Bassdrum",
			Artist:   "Telebrains",
			Duration: 202,
			Location: types.GeoCoordinates{
				Latitude:  -37.815389,
				Longitude: 144.970806,
			},
		})
		require.NoError(t, err, "encode error")

		assert.Equal(t, map[string]any{
			"title":        "This Is My Bassdrum",
			"artist":       "Telebrains",
			"duration_sec": 202,
			"location": map[string]any{
				"latitude":  float32(-37.815389),
				"longitude": float32(144.970806),
			},
		}, song)
	})

	t.Run("invalid input type", func(t *testing.T) {
		var f func()
		song, err := data.Encode(&f)
		require.Error(t, err, "encode error")
		require.Nil(t, song, "result map")
	})
}

func TestEncodeObjectProperties(t *testing.T) {
	type Brand struct {
		Name   string `json:"name"`
		Hidden string `json:"-"`
	}
	type Item struct {
		Modified time.Time   `json:"modified"`
		Parent   *string     `json:"parent"`
		Note     *string     `json:"note"`
		Brands   []Brand     `json:"brands"`
		Dates    []time.Time `json:"dates"`
	}
	now := time.Date(2026, 12, 16, 8, 39, 53, 123, time.UTC)
	parent := "root"
	props, err := data.Encode(&Item{
		Modified: now,
		Parent:   &parent,
		Brands:   []Brand{{Name: "one", Hidden: "ignored"}, {Name: "two"}},
		Dates:    []time.Time{now},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"modified": now,
		"parent":   parent,
		"note":     nil,
		"brands":   []map[string]any{{"name": "one"}, {"name": "two"}},
		"dates":    []time.Time{now},
	}, props)

	req := api.InsertObjectsRequest{Objects: []api.BatchObject{{Properties: props}}}
	msg, err := req.MarshalMessage()
	require.NoError(t, err)
	require.Len(t, msg.Objects, 1)
	require.Len(t, msg.Objects[0].Properties.ObjectArrayProperties, 1)
	assert.Len(t, msg.Objects[0].Properties.ObjectArrayProperties[0].Values, 2)
}

func TestEncodeInterface(t *testing.T) {
	type Item struct {
		Modified time.Time `json:"modified"`
		Note     *string   `json:"note"`
	}

	now := time.Date(2026, 12, 16, 8, 39, 53, 123, time.UTC)
	note := "updated"
	var item any = Item{Modified: now, Note: &note}
	props, err := data.Encode(&item)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"modified": now, "note": note}, props)
}

func TestEncodeNestedTimestampForInsert(t *testing.T) {
	type Details struct {
		Modified time.Time `json:"modified"`
	}
	type Item struct {
		Details Details `json:"details"`
	}
	now := time.Date(2026, 12, 16, 8, 39, 53, 123, time.UTC)
	props, err := data.Encode(&Item{Details: Details{Modified: now}})
	require.NoError(t, err)
	req := api.InsertObjectsRequest{Objects: []api.BatchObject{{Properties: props}}}
	msg, err := req.MarshalMessage()
	require.NoError(t, err)
	require.Len(t, msg.Objects, 1)
	details := msg.Objects[0].Properties.NonRefProperties.Fields["details"].GetStructValue()
	require.NotNil(t, details)
	assert.Equal(t, now.Format(api.TimeLayout), details.Fields["modified"].GetStringValue())
}

func TestEncodeCyclicObjectArray(t *testing.T) {
	type Node struct {
		Children []Node
	}
	nodes := make([]Node, 1)
	nodes[0].Children = nodes
	_, err := data.Encode(&nodes[0])
	require.ErrorContains(t, err, "cyclic object property")
}

func TestMustEncode(t *testing.T) {
	var f func()
	require.Panics(t, func() { data.MustEncode(&f) })
}
