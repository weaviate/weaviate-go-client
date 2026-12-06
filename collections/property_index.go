package collections

import (
	"context"
	"fmt"

	"github.com/weaviate/weaviate-go-client/v6/internal/api"
)

// PropertyIndexUpdate describes what the server did. TaskID may be empty when no task was needed.
type PropertyIndexUpdate struct {
	Status string
	TaskID string
}

// PropertyIndexes describes the inverted indexes for a single collection property.
type PropertyIndexes struct {
	Name        string
	DataType    string
	Description string
	Indexes     []PropertyIndexStatus
}

// PropertyIndexStatus describes an index and, when present, its reindex task.
type PropertyIndexStatus struct {
	Type               PropertyIndexType
	Status             string
	TaskID             string
	Progress           float32
	Tokenization       Tokenization
	TargetTokenization Tokenization
	Algorithm          string
	TargetAlgorithm    string
	MigratedTenants    int64
	TotalTenants       int64
}

// ListPropertyIndexes returns the current inverted-index state reported by the responding node.
func (c *ConfigClient) ListPropertyIndexes(ctx context.Context) ([]PropertyIndexes, error) {
	var resp api.IndexStatusResponse
	req := &api.ListPropertyIndexesRequest{RequestDefaults: c.defaults}
	if err := c.transport.Do(ctx, req, &resp); err != nil {
		return nil, fmt.Errorf("list property indexes: %w", err)
	}
	properties := make([]PropertyIndexes, len(resp.Properties))
	for i, property := range resp.Properties {
		indexes := make([]PropertyIndexStatus, len(property.Indexes))
		for j, index := range property.Indexes {
			indexes[j] = PropertyIndexStatus{
				Type: PropertyIndexType(index.Type), Status: string(index.Status),
				TaskID: index.TaskId, Progress: index.Progress,
				Tokenization: Tokenization(index.Tokenization), TargetTokenization: Tokenization(index.TargetTokenization),
				Algorithm: string(index.Algorithm), TargetAlgorithm: string(index.TargetAlgorithm),
				MigratedTenants: index.MigratedTenants, TotalTenants: index.TotalTenants,
			}
		}
		properties[i] = PropertyIndexes{
			Name: property.Name, DataType: property.DataType, Description: property.Description, Indexes: indexes,
		}
	}
	return properties, nil
}

// UpsertPropertyIndexOptions describes the desired configuration. Leave Tokenization and
// Algorithm empty to use the current or default settings where the server allows it.
type UpsertPropertyIndexOptions struct {
	PropertyName string
	IndexType    PropertyIndexType
	Tokenization Tokenization
	Algorithm    string
}

// UpsertPropertyIndex ensures an inverted index exists with the requested configuration.
// A migration is asynchronous; the returned status may be NO_OP if none is needed.
func (c *ConfigClient) UpsertPropertyIndex(ctx context.Context, options UpsertPropertyIndexOptions) (PropertyIndexUpdate, error) {
	req := &api.UpsertPropertyIndexRequest{
		PropertyIndexTarget: c.propertyIndexTarget(options.PropertyName, options.IndexType),
		Config: api.IndexUpsertConfig{
			Tokenization: string(options.Tokenization),
			Algorithm:    options.Algorithm,
		},
	}
	result, err := c.updatePropertyIndex(ctx, req)
	if err != nil {
		return PropertyIndexUpdate{}, fmt.Errorf("upsert property index: %w", err)
	}
	return result, nil
}

// RebuildPropertyIndexOptions optionally scopes a rebuild to specific tenants.
// An empty Tenants slice rebuilds the index for all tenants.
type RebuildPropertyIndexOptions struct {
	PropertyName string
	IndexType    PropertyIndexType
	Tenants      []string
}

// RebuildPropertyIndex starts an asynchronous rebuild with the current configuration.
func (c *ConfigClient) RebuildPropertyIndex(ctx context.Context, options RebuildPropertyIndexOptions) (PropertyIndexUpdate, error) {
	req := &api.RebuildPropertyIndexRequest{
		PropertyIndexTarget: c.propertyIndexTarget(options.PropertyName, options.IndexType),
		Tenants:             options.Tenants,
	}
	result, err := c.updatePropertyIndex(ctx, req)
	if err != nil {
		return PropertyIndexUpdate{}, fmt.Errorf("rebuild property index: %w", err)
	}
	return result, nil
}

// CancelPropertyReindex asks the server to stop the active task for the index.
// If there is no active task, the returned status is NO_OP.
func (c *ConfigClient) CancelPropertyReindex(ctx context.Context, propertyName string, indexType PropertyIndexType) (PropertyIndexUpdate, error) {
	req := &api.CancelPropertyReindexRequest{PropertyIndexTarget: c.propertyIndexTarget(propertyName, indexType)}
	result, err := c.updatePropertyIndex(ctx, req)
	if err != nil {
		return PropertyIndexUpdate{}, fmt.Errorf("cancel property reindex: %w", err)
	}
	return result, nil
}

func (c *ConfigClient) propertyIndexTarget(propertyName string, indexType PropertyIndexType) api.PropertyIndexTarget {
	return api.PropertyIndexTarget{
		RequestDefaults: c.defaults, PropertyName: propertyName, IndexType: api.PropertyIndexType(indexType),
	}
}

func (c *ConfigClient) updatePropertyIndex(ctx context.Context, req any) (PropertyIndexUpdate, error) {
	var resp api.IndexUpdateResponse
	if err := c.transport.Do(ctx, req, &resp); err != nil {
		return PropertyIndexUpdate{}, err
	}
	return PropertyIndexUpdate{Status: resp.Status, TaskID: resp.TaskId}, nil
}
