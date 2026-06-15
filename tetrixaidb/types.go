package tetrixaidb

import "encoding/json"

// Config holds the settings for connecting to a TetrixAIDb daemon.
type Config struct {
	// Endpoint is the daemon address: "tcp://host:port", "tls://host:port", or "unix:///path/to/socket".
	// The "tls://" scheme enables TLS automatically without requiring explicit TLSConfig.
	Endpoint string

	// Username for AUTH handshake.
	Username string

	// Password for AUTH handshake.
	Password string

	// MaxConnections is the connection pool size. Default 4.
	MaxConnections int

	// TimeoutMs is the per-request timeout in milliseconds. 0 = no timeout.
	TimeoutMs int

	// MaxFrameSize is the maximum accepted frame size in bytes. Default 1 MiB.
	MaxFrameSize uint32

	// TLS configures TLS encryption for the connection. When nil and the endpoint
	// scheme is "tls://", TLS is enabled with default settings.
	TLS *TLSConfig

	// Retry configures automatic retry with exponential backoff for transient errors.
	// When nil, retries are disabled.
	Retry *RetryConfig

	// HealthCheckIntervalMs enables background connection health checking.
	// When > 0, a background goroutine periodically pings idle connections
	// with HEALTH and discards unhealthy ones. Default 0 (disabled).
	// On-checkout validation is always enabled regardless of this setting.
	HealthCheckIntervalMs int
}

// TLSConfig controls TLS encryption for daemon connections.
type TLSConfig struct {
	// CertFile is the path to a PEM-encoded CA certificate for server verification.
	// When empty, the system root CAs are used.
	CertFile string

	// InsecureSkipVerify disables server certificate verification (dev/testing only).
	InsecureSkipVerify bool
}

// RetryConfig controls automatic retry behavior for transient errors.
type RetryConfig struct {
	// MaxRetries is the maximum number of retry attempts. Default 3.
	MaxRetries int

	// BaseDelayMs is the base delay before the first retry in milliseconds. Default 500.
	BaseDelayMs int

	// MaxDelayMs is the maximum delay between retries in milliseconds. Default 30000.
	MaxDelayMs int
}

func (r *RetryConfig) applyDefaults() {
	if r.MaxRetries <= 0 {
		r.MaxRetries = 3
	}
	if r.BaseDelayMs <= 0 {
		r.BaseDelayMs = 500
	}
	if r.MaxDelayMs <= 0 {
		r.MaxDelayMs = 30000
	}
}

func (c *Config) applyDefaults() {
	if c.MaxConnections <= 0 {
		c.MaxConnections = 4
	}
	if c.MaxFrameSize == 0 {
		c.MaxFrameSize = defaultMaxMsgSize
	}
	if c.Retry != nil {
		c.Retry.applyDefaults()
	}
}

// =====================================================================
// Core entity types
// =====================================================================

// RelationRef is a typed edge from one entity to another.
type RelationRef struct {
	Type     string `json:"type"`
	TargetID string `json:"targetId"`
}

// Entity is the primary object stored in TetrixAIDb.
type Entity struct {
	ID        string         `json:"id,omitempty"`
	Type      string         `json:"type"`
	Owner     string         `json:"owner"`
	Name      string         `json:"name"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	Relations []RelationRef  `json:"relations,omitempty"`
	Version   string         `json:"version,omitempty"`
}

// EntityContent holds the textual and raw payload associated with an entity.
type EntityContent struct {
	Text     string `json:"text,omitempty"`
	Raw      string `json:"raw,omitempty"`
	Encoding string `json:"encoding,omitempty"`
}

// WriteConsistency controls whether writes wait for all backends.
type WriteConsistency string

const (
	ConsistencyStrong   WriteConsistency = "strong"
	ConsistencyEventual WriteConsistency = "eventual"
)

// DeleteMode controls soft vs hard deletion.
type DeleteMode string

const (
	DeleteSoft DeleteMode = "soft"
	DeleteHard DeleteMode = "hard"
)

// =====================================================================
// INDEX
// =====================================================================

type IndexRequest struct {
	Entity           Entity           `json:"entity"`
	Content          EntityContent    `json:"content"`
	Embedding        []float32        `json:"embedding,omitempty"`
	CategoryIDs      []string         `json:"categoryIds,omitempty"`
	WriteConsistency WriteConsistency `json:"writeConsistency,omitempty"`
}

type IndexResponse struct {
	ID               string           `json:"id"`
	Version          string           `json:"version"`
	CreatedAt        string           `json:"createdAt"`
	WriteConsistency WriteConsistency `json:"writeConsistency"`
}

// =====================================================================
// INDEX_BATCH
// =====================================================================

type IndexBatchItem struct {
	Entity      Entity        `json:"entity"`
	Content     EntityContent `json:"content"`
	Embedding   []float32     `json:"embedding,omitempty"`
	CategoryIDs []string      `json:"categoryIds,omitempty"`
}

type IndexBatchOptions struct {
	MaxBatchSize     int              `json:"maxBatchSize,omitempty"`
	MaxPayloadBytes  int              `json:"maxPayloadBytes,omitempty"`
	WriteConsistency WriteConsistency `json:"writeConsistency,omitempty"`
	ContinueOnError  bool             `json:"continueOnError,omitempty"`
}

type IndexBatchRequest struct {
	Items   []IndexBatchItem  `json:"items"`
	Options IndexBatchOptions `json:"options,omitempty"`
}

type IndexBatchResultItem struct {
	ID      string         `json:"id"`
	Version string         `json:"version"`
	Status  string         `json:"status"`
	Error   *protocolError `json:"error,omitempty"`
}

type IndexBatchResponse struct {
	Results     []IndexBatchResultItem `json:"results"`
	FailedCount int                    `json:"failedCount"`
	TotalCount  int                    `json:"totalCount"`
}

// =====================================================================
// GET
// =====================================================================

type GetRequest struct {
	ID               string `json:"id"`
	IncludeContent   bool   `json:"includeContent,omitempty"`
	IncludeRelations bool   `json:"includeRelations,omitempty"`
}

type GetResponse struct {
	Entity  Entity         `json:"entity"`
	Content *EntityContent `json:"content,omitempty"`
}

// =====================================================================
// UPDATE
// =====================================================================

type UpdatePatch struct {
	Name      string         `json:"name,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	Relations []RelationRef  `json:"relations,omitempty"`
}

type ContentPatch struct {
	Text     *string `json:"text,omitempty"`
	Raw      *string `json:"raw,omitempty"`
	Encoding *string `json:"encoding,omitempty"`
}

type UpdateRequest struct {
	ID               string           `json:"id"`
	ExpectedVersion  string           `json:"expectedVersion,omitempty"`
	Patch            *UpdatePatch     `json:"patch,omitempty"`
	ContentPatch     *ContentPatch    `json:"contentPatch,omitempty"`
	WriteConsistency WriteConsistency `json:"writeConsistency,omitempty"`
}

type UpdateResponse struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	UpdatedAt string `json:"updatedAt"`
}

// =====================================================================
// DELETE
// =====================================================================

type DeleteRequest struct {
	ID              string     `json:"id"`
	ExpectedVersion string     `json:"expectedVersion,omitempty"`
	DeleteMode      DeleteMode `json:"deleteMode,omitempty"`
}

type DeleteResponse struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	DeletedAt string `json:"deletedAt"`
}

// =====================================================================
// DELETE_BATCH
// =====================================================================

type DeleteBatchRequest struct {
	IDs             []string   `json:"ids"`
	DeleteMode      DeleteMode `json:"deleteMode,omitempty"`
	ContinueOnError bool       `json:"continueOnError,omitempty"`
}

type DeleteBatchResultItem struct {
	ID     string         `json:"id"`
	Status string         `json:"status"`
	Error  *protocolError `json:"error,omitempty"`
}

type DeleteBatchResponse struct {
	Results     []DeleteBatchResultItem `json:"results"`
	FailedCount int                     `json:"failedCount"`
	TotalCount  int                     `json:"totalCount"`
}

// =====================================================================
// LIST_ENTITIES
// =====================================================================

type ListEntitiesRequest struct {
	Filters SearchFilters `json:"filters,omitempty"`
	Limit   int           `json:"limit,omitempty"`
	Offset  int           `json:"offset,omitempty"`
}

type ListEntitiesItem struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name"`
	Metadata map[string]any `json:"metadata,omitempty"`
	Version  string         `json:"version,omitempty"`
}

type ListEntitiesResponse struct {
	Items  []ListEntitiesItem `json:"items"`
	Total  int                `json:"total"`
	Offset int                `json:"offset"`
}

// =====================================================================
// GET_SUBGRAPH
// =====================================================================

type GetSubgraphRequest struct {
	EntityIDs            []string `json:"entityIds"`
	Hops                 int      `json:"hops,omitempty"`
	ExcludeRelationTypes []string `json:"excludeRelationTypes,omitempty"`
}

type SubgraphNode struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type SubgraphEdge struct {
	Source       string `json:"source"`
	Target       string `json:"target"`
	RelationType string `json:"relationType"`
}

type GetSubgraphResponse struct {
	Nodes []SubgraphNode `json:"nodes"`
	Edges []SubgraphEdge `json:"edges"`
}

// =====================================================================
// ENQUEUE_ANNOTATIONS
// =====================================================================

// EnqueueAnnotationsMaxIDs is the maximum number of entity IDs per request.
const EnqueueAnnotationsMaxIDs = 500

type EnqueueAnnotationsRequest struct {
	EntityIDs []string `json:"entityIds"`
}

type EnqueueAnnotationsResponse struct {
	Enqueued int `json:"enqueued"`
	Skipped  int `json:"skipped"`
	NotFound int `json:"notFound"`
}

// =====================================================================
// SEMANTIC_SEARCH
// =====================================================================

type SearchFilters struct {
	Type           []string       `json:"type,omitempty"`
	ExcludeType    []string       `json:"excludeType,omitempty"`
	Category       []string       `json:"category,omitempty"`
	CategoryDirect bool           `json:"categoryDirect,omitempty"`
	NoCategory     bool           `json:"noCategory,omitempty"`
	Owner          []string       `json:"owner,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
}

type SearchOptions struct {
	TopK                  int  `json:"topK,omitempty"`
	Offset                int  `json:"offset,omitempty"`
	ExpandGraph           bool `json:"expandGraph,omitempty"`
	GraphHops             int  `json:"graphHops,omitempty"`
	IncludeContentPreview bool `json:"includeContentPreview,omitempty"`
	IncludeRelations      bool `json:"includeRelations,omitempty"`
	UseKeyword            bool `json:"useKeyword,omitempty"`
}

type SemanticSearchRequest struct {
	Text    string        `json:"text"`
	Filters SearchFilters `json:"filters,omitempty"`
	Options SearchOptions `json:"options,omitempty"`
}

type RelatedEntity struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	RelationType string `json:"relationType"`
	Distance     int    `json:"distance"`
}

type SearchResultItem struct {
	Entity          Entity          `json:"entity"`
	Score           float64         `json:"score"`
	Source          string          `json:"source"`
	ContentPreview  string          `json:"contentPreview,omitempty"`
	RelatedEntities []RelatedEntity `json:"relatedEntities,omitempty"`
}

type SemanticSearchResponse struct {
	Items      []SearchResultItem `json:"items"`
	Total      int                `json:"total"`
	NextOffset int                `json:"nextOffset,omitempty"`
}

// =====================================================================
// HEALTH
// =====================================================================

type BackendStatus string

const (
	BackendUp   BackendStatus = "up"
	BackendDown BackendStatus = "down"
)

type HealthResponse struct {
	Status        string                   `json:"status"`
	UptimeSeconds int64                    `json:"uptimeSeconds"`
	BackendStatus map[string]BackendStatus `json:"backendStatus"`
}

// =====================================================================
// METRICS
// =====================================================================

type MetricsRequest struct {
	Scope    string `json:"scope"`
	TenantID string `json:"tenantId,omitempty"`
}

type MetricsData struct {
	RequestsPerSecond float64 `json:"requestsPerSecond"`
	ErrorRate         float64 `json:"errorRate"`
	LatencyMsP50      float64 `json:"latencyMsP50"`
	LatencyMsP95      float64 `json:"latencyMsP95"`
	LatencyMsP99      float64 `json:"latencyMsP99"`
}

type MetricsResponse struct {
	Timestamp string      `json:"timestamp"`
	Metrics   MetricsData `json:"metrics"`
}

// =====================================================================
// IAM — Organizations
// =====================================================================

type Organization struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type ListOrgsResponse struct {
	Orgs  []Organization `json:"orgs"`
	Total int            `json:"total"`
}

// =====================================================================
// IAM — Users
// =====================================================================

type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	OrgID        string `json:"orgId"`
	Role         string `json:"role"`
	PlatformRole string `json:"platformRole,omitempty"`
	CreatedAt    string `json:"createdAt,omitempty"`
}

type ListUsersResponse struct {
	Users []User `json:"users"`
	Total int    `json:"total"`
}

// =====================================================================
// IAM — Teams
// =====================================================================

type Team struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OrgID     string `json:"orgId"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type ListTeamsResponse struct {
	Teams []Team `json:"teams"`
	Total int    `json:"total"`
}

// =====================================================================
// IAM — Team Members
// =====================================================================

type TeamMember struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type ListTeamMembersResponse struct {
	TeamID  string       `json:"teamId"`
	Members []TeamMember `json:"members"`
	Total   int          `json:"total"`
}

// =====================================================================
// IAM — Entity Permissions
// =====================================================================

type Permission struct {
	GranteeType string `json:"granteeType"`
	GranteeID   string `json:"granteeId"`
	Permission  string `json:"permission"`
	GrantedBy   string `json:"grantedBy,omitempty"`
}

type ListPermissionsResponse struct {
	EntityID    string       `json:"entityId"`
	Permissions []Permission `json:"permissions"`
	Total       int          `json:"total"`
}

// =====================================================================
// Categories
// =====================================================================

type Category struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	OrgID       string     `json:"orgId"`
	ParentID    string     `json:"parentId,omitempty"`
	Children    []Category `json:"children,omitempty"`
	CreatedAt   string     `json:"createdAt,omitempty"`
	UpdatedAt   string     `json:"updatedAt,omitempty"`
}

type CreateCategoryRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	ParentID    string `json:"parentId,omitempty"`
}

type GetCategoryResponse struct {
	Category Category `json:"category"`
}

type ListCategoriesRequest struct {
	ParentID string `json:"parentId,omitempty"`
	Tree     bool   `json:"tree,omitempty"`
}

type ListCategoriesResponse struct {
	Categories []Category `json:"categories"`
	Total      int        `json:"total"`
}

type ListEntityCategoriesResponse struct {
	EntityID   string     `json:"entityId"`
	Categories []Category `json:"categories"`
	Total      int        `json:"total"`
}

type UpdateCategoryRequest struct {
	CategoryID  string `json:"categoryId"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	ParentID    string `json:"parentId,omitempty"`
	ClearParent bool   `json:"clearParent,omitempty"`
}

// =====================================================================
// Entity Events
// =====================================================================

type ListEntityEventsRequest struct {
	EntityID   string   `json:"entityId"`
	EventTypes []string `json:"eventTypes,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	Offset     int      `json:"offset,omitempty"`
}

type EntityEvent struct {
	ID          string                 `json:"id"`
	EntityID    string                 `json:"entityId"`
	EventType   string                 `json:"eventType"`
	SnapshotKey string                 `json:"snapshotKey,omitempty"`
	ActorID     string                 `json:"actorId"`
	Operation   string                 `json:"operation"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt   string                 `json:"createdAt"`
}

type ListEntityEventsResponse struct {
	Events []EntityEvent `json:"events"`
	Total  int           `json:"total"`
}

// =====================================================================
// EMBED_BATCH
// =====================================================================

const EmbedBatchMaxTexts = 2048

type EmbedBatchRequest struct {
	Texts []string `json:"texts"`
}

type EmbedBatchResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
	Dimensions int         `json:"dimensions"`
	Model      string      `json:"model,omitempty"`
	Cached     int         `json:"cached"`
}

// =====================================================================
// GET_EMBEDDING
// =====================================================================

type GetEmbeddingRequest struct {
	ID string `json:"id"`
}

type GetEmbeddingResponse struct {
	ID         string    `json:"id"`
	Embedding  []float32 `json:"embedding,omitempty"`
	Dimensions int       `json:"dimensions"`
}

// =====================================================================
// Internal envelope types (not exported)
// =====================================================================

type authRequest struct {
	ProtocolVersion string `json:"protocolVersion"`
	Op              string `json:"op"`
	Username        string `json:"username"`
	Password        string `json:"password"`
}

type authResponse struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Status          string         `json:"status"`
	Error           *protocolError `json:"error,omitempty"`
}

type requestEnvelope struct {
	ProtocolVersion string `json:"protocolVersion"`
	RequestID       string `json:"requestId"`
	Op              string `json:"op"`
	IdempotencyKey  string `json:"idempotencyKey,omitempty"`
	Payload         any    `json:"payload"`
}

type responseEnvelope struct {
	ProtocolVersion string          `json:"protocolVersion"`
	RequestID       string          `json:"requestId"`
	Op              string          `json:"op"`
	Status          string          `json:"status"`
	Payload         json.RawMessage `json:"payload,omitempty"`
	Error           *protocolError  `json:"error,omitempty"`
}
