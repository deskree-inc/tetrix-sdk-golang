package tetrixaidb

import (
	"context"
	"encoding/json"
)

// Index creates or indexes an entity.
func (c *Client) Index(ctx context.Context, req *IndexRequest) (*IndexResponse, error) {
	raw, err := c.request(ctx, "INDEX", req)
	if err != nil {
		return nil, err
	}
	var resp IndexResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode INDEX response: "+err.Error(), false)
	}
	return &resp, nil
}

// IndexBatch indexes multiple entities in a single request.
func (c *Client) IndexBatch(ctx context.Context, req *IndexBatchRequest) (*IndexBatchResponse, error) {
	raw, err := c.request(ctx, "INDEX_BATCH", req)
	if err != nil {
		return nil, err
	}
	var resp IndexBatchResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode INDEX_BATCH response: "+err.Error(), false)
	}
	return &resp, nil
}

// Get retrieves an entity by ID.
func (c *Client) Get(ctx context.Context, req *GetRequest) (*GetResponse, error) {
	raw, err := c.request(ctx, "GET", req)
	if err != nil {
		return nil, err
	}
	var resp GetResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode GET response: "+err.Error(), false)
	}
	return &resp, nil
}

// Update modifies an existing entity.
func (c *Client) Update(ctx context.Context, req *UpdateRequest) (*UpdateResponse, error) {
	raw, err := c.request(ctx, "UPDATE", req)
	if err != nil {
		return nil, err
	}
	var resp UpdateResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode UPDATE response: "+err.Error(), false)
	}
	return &resp, nil
}

// Delete removes an entity.
func (c *Client) Delete(ctx context.Context, req *DeleteRequest) (*DeleteResponse, error) {
	raw, err := c.request(ctx, "DELETE", req)
	if err != nil {
		return nil, err
	}
	var resp DeleteResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode DELETE response: "+err.Error(), false)
	}
	return &resp, nil
}

// DeleteBatch removes multiple entities in a single request.
func (c *Client) DeleteBatch(ctx context.Context, req *DeleteBatchRequest) (*DeleteBatchResponse, error) {
	raw, err := c.request(ctx, "DELETE_BATCH", req)
	if err != nil {
		return nil, err
	}
	var resp DeleteBatchResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode DELETE_BATCH response: "+err.Error(), false)
	}
	return &resp, nil
}

// ListEntities retrieves entities matching the given filters with pagination.
func (c *Client) ListEntities(ctx context.Context, req *ListEntitiesRequest) (*ListEntitiesResponse, error) {
	if req == nil {
		req = &ListEntitiesRequest{}
	}
	raw, err := c.request(ctx, "LIST_ENTITIES", req)
	if err != nil {
		return nil, err
	}
	var resp ListEntitiesResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_ENTITIES response: "+err.Error(), false)
	}
	return &resp, nil
}

// GetSubgraph returns all nodes and edges reachable from the given entity IDs within N hops.
func (c *Client) GetSubgraph(ctx context.Context, req *GetSubgraphRequest) (*GetSubgraphResponse, error) {
	raw, err := c.request(ctx, "GET_SUBGRAPH", req)
	if err != nil {
		return nil, err
	}
	var resp GetSubgraphResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode GET_SUBGRAPH response: "+err.Error(), false)
	}
	return &resp, nil
}

// EnqueueAnnotations enqueues annotation jobs for existing code entities (by ID).
// Use this to (re-)generate annotations without re-indexing. Max EnqueueAnnotationsMaxIDs per call.
func (c *Client) EnqueueAnnotations(ctx context.Context, req *EnqueueAnnotationsRequest) (*EnqueueAnnotationsResponse, error) {
	if req == nil {
		req = &EnqueueAnnotationsRequest{}
	}
	raw, err := c.request(ctx, "ENQUEUE_ANNOTATIONS", req)
	if err != nil {
		return nil, err
	}
	var resp EnqueueAnnotationsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode ENQUEUE_ANNOTATIONS response: "+err.Error(), false)
	}
	return &resp, nil
}

// ListEntityEvents retrieves the event history for an entity.
func (c *Client) ListEntityEvents(ctx context.Context, req *ListEntityEventsRequest) (*ListEntityEventsResponse, error) {
	raw, err := c.request(ctx, "LIST_ENTITY_EVENTS", req)
	if err != nil {
		return nil, err
	}
	var resp ListEntityEventsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_ENTITY_EVENTS response: "+err.Error(), false)
	}
	return &resp, nil
}

// SemanticSearch searches for entities by meaning.
func (c *Client) SemanticSearch(ctx context.Context, req *SemanticSearchRequest) (*SemanticSearchResponse, error) {
	raw, err := c.request(ctx, "SEMANTIC_SEARCH", req)
	if err != nil {
		return nil, err
	}
	var resp SemanticSearchResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode SEMANTIC_SEARCH response: "+err.Error(), false)
	}
	return &resp, nil
}

// EmbedBatch generates embedding vectors for multiple texts via the daemon's embedding provider.
func (c *Client) EmbedBatch(ctx context.Context, req *EmbedBatchRequest) (*EmbedBatchResponse, error) {
	raw, err := c.request(ctx, "EMBED_BATCH", req)
	if err != nil {
		return nil, err
	}
	var resp EmbedBatchResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode EMBED_BATCH response: "+err.Error(), false)
	}
	return &resp, nil
}

// GetEmbedding retrieves the stored embedding vector for an entity.
func (c *Client) GetEmbedding(ctx context.Context, id string) (*GetEmbeddingResponse, error) {
	raw, err := c.request(ctx, "GET_EMBEDDING", &GetEmbeddingRequest{ID: id})
	if err != nil {
		return nil, err
	}
	var resp GetEmbeddingResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode GET_EMBEDDING response: "+err.Error(), false)
	}
	return &resp, nil
}

// Health checks the daemon and backend status.
func (c *Client) Health(ctx context.Context) (*HealthResponse, error) {
	raw, err := c.request(ctx, "HEALTH", struct{}{})
	if err != nil {
		return nil, err
	}
	var resp HealthResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode HEALTH response: "+err.Error(), false)
	}
	return &resp, nil
}

// Metrics retrieves daemon metrics.
func (c *Client) Metrics(ctx context.Context, req *MetricsRequest) (*MetricsResponse, error) {
	raw, err := c.request(ctx, "METRICS", req)
	if err != nil {
		return nil, err
	}
	var resp MetricsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode METRICS response: "+err.Error(), false)
	}
	return &resp, nil
}
