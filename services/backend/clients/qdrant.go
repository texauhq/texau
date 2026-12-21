package clients

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/qdrant/go-client/qdrant"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// QdrantClient represents a Qdrant vector database client interface
type QdrantClient interface {
	UpsertPoint(ctx context.Context, point *QdrantPoint) error
	DeletePoint(ctx context.Context, pointID string, collection string) error
	Close() error
}

// EmbeddingDimension is the vector size for OpenAI text-embedding-3-small.
const EmbeddingDimension = 1536

// QdrantPoint represents a point to be inserted into Qdrant
type QdrantPoint struct {
	ID         string                 // Point ID (typically action.ID)
	Collection string                 // Target collection; defaults to the legacy collection when empty
	Vector     []float32              // Embedding vector (EmbeddingDimension for text-embedding-3-small)
	Payload    map[string]interface{} // Metadata payload
}

// qdrantClient wraps the Qdrant gRPC client
type qdrantClient struct {
	client            *qdrant.Client
	defaultCollection string
	logger            *Logger
}

// NewQdrant creates a new Qdrant client.
// An empty URL is disabled on purpose: no dial, no collection init.
func NewQdrant(cfg *entities.Config, logger *Logger) (QdrantClient, error) {
	if strings.TrimSpace(cfg.QdrantURL) == "" {
		logger.Info(context.Background(), "Qdrant disabled (QDRANT_URL empty)")
		return &noOpQdrantClient{logger: logger}, nil
	}

	// Parse URL to get host and port
	host, portStr, err := parseQdrantURL(cfg.QdrantURL)
	if err != nil {
		logger.WithError(context.Background(), err).Warn("Invalid Qdrant URL, embeddings will be disabled")
		return &noOpQdrantClient{logger: logger}, nil
	}

	// Convert port to int
	port, err := strconv.Atoi(portStr)
	if err != nil {
		logger.WithError(context.Background(), err).Warn("Invalid Qdrant port, embeddings will be disabled")
		return &noOpQdrantClient{logger: logger}, nil
	}

	// Qdrant gRPC port is typically HTTP port + 1 (e.g., 6333 -> 6334)
	if port == 6333 {
		port = 6334
	}

	logger.Infof(context.Background(), "Connecting to Qdrant at %s:%d", host, port)

	// Create Qdrant client
	qdrantCfg := &qdrant.Config{
		Host: host,
		Port: port,
	}
	if cfg.QdrantAPIKey != "" {
		qdrantCfg.APIKey = cfg.QdrantAPIKey
		qdrantCfg.UseTLS = true
	}
	client, err := qdrant.NewClient(qdrantCfg)
	if err != nil {
		logger.WithError(context.Background(), err).Warn("Failed to create Qdrant client, embeddings will be disabled")
		return &noOpQdrantClient{logger: logger}, nil
	}

	qc := &qdrantClient{
		client:            client,
		defaultCollection: cfg.QdrantCollection,
		logger:            logger,
	}

	collections := uniqueNonEmptyStrings(
		cfg.QdrantCollection,
		cfg.QdrantProcessorCollection,
		cfg.QdrantDatasourceCollection,
		cfg.QdrantCRMInCollection,
		cfg.QdrantCRMOutCollection,
	)

	for _, collection := range collections {
		if err := qc.initializeCollection(context.Background(), collection); err != nil {
			logger.WithError(context.Background(), err).Warn("Failed to initialize Qdrant collection, embeddings will be disabled")
			_ = client.Close()
			return &noOpQdrantClient{logger: logger}, nil
		}
	}

	logger.Infof(context.Background(), "Qdrant client initialized successfully - collections: %v", collections)

	return qc, nil
}

// initializeCollection creates the collection if it doesn't exist
func (q *qdrantClient) initializeCollection(ctx context.Context, collection string) error {
	if collection == "" {
		return fmt.Errorf("collection cannot be empty")
	}

	// Check if collection exists
	exists, err := q.client.CollectionExists(ctx, collection)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}

	if exists {
		q.logger.Infof(ctx, "Qdrant collection '%s' already exists", collection)
		return nil
	}

	// Create collection with proper schema
	q.logger.Infof(ctx, "Creating Qdrant collection '%s'", collection)

	vectorsConfig := &qdrant.VectorParams{
		Size:     EmbeddingDimension,
		Distance: qdrant.Distance_Cosine,
	}

	err = q.client.CreateCollection(ctx, &qdrant.CreateCollection{
		CollectionName: collection,
		VectorsConfig: &qdrant.VectorsConfig{
			Config: &qdrant.VectorsConfig_Params{
				Params: vectorsConfig,
			},
		},
	})

	if err != nil {
		return fmt.Errorf("failed to create collection: %w", err)
	}

	q.logger.Infof(ctx, "Qdrant collection '%s' created successfully", collection)
	return nil
}

// UpsertPoint inserts or updates a point in Qdrant
func (q *qdrantClient) UpsertPoint(ctx context.Context, point *QdrantPoint) error {
	if point == nil {
		return fmt.Errorf("point cannot be nil")
	}

	if len(point.Vector) != EmbeddingDimension {
		return fmt.Errorf("invalid vector dimension: expected %d, got %d", EmbeddingDimension, len(point.Vector))
	}

	collection := q.defaultCollection
	if point.Collection != "" {
		collection = point.Collection
	}
	if collection == "" {
		return fmt.Errorf("collection cannot be empty")
	}

	sanitizedPayload := sanitizeQdrantPayload(point.Payload)

	qdrantPoint := &qdrant.PointStruct{
		Id: &qdrant.PointId{
			PointIdOptions: &qdrant.PointId_Uuid{
				Uuid: point.ID,
			},
		},
		Vectors: &qdrant.Vectors{
			VectorsOptions: &qdrant.Vectors_Vector{
				Vector: &qdrant.Vector{
					Data: point.Vector,
				},
			},
		},
		Payload: qdrant.NewValueMap(sanitizedPayload),
	}

	_, err := q.client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: collection,
		Points:         []*qdrant.PointStruct{qdrantPoint},
	})

	if err != nil {
		return fmt.Errorf("failed to upsert point: %w", err)
	}

	return nil
}

func uniqueNonEmptyStrings(values ...string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func sanitizeQdrantPayload(payload map[string]interface{}) map[string]interface{} {
	if payload == nil {
		return nil
	}

	sanitized := make(map[string]interface{}, len(payload))
	for key, value := range payload {
		sanitized[key] = sanitizeQdrantValue(value)
	}

	return sanitized
}

func sanitizeQdrantValue(value interface{}) interface{} {
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case time.Time:
		return v.UTC().Format(time.RFC3339Nano)
	case *time.Time:
		if v == nil {
			return nil
		}
		return v.UTC().Format(time.RFC3339Nano)
	case string:
		return v
	case bool:
		return v
	case float32:
		return float64(v)
	case float64:
		return v
	case int:
		return int64(v)
	case int8:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case uint:
		if uint64(v) > uint64(math.MaxInt64) {
			return strconv.FormatUint(uint64(v), 10)
		}
		return int64(v)
	case uint8:
		return int64(v)
	case uint16:
		return int64(v)
	case uint32:
		return int64(v)
	case uint64:
		if v > uint64(math.MaxInt64) {
			return strconv.FormatUint(v, 10)
		}
		return int64(v)
	}

	rv := reflect.ValueOf(value)
	for rv.IsValid() && (rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer) {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}

	if !rv.IsValid() {
		return nil
	}

	switch rv.Kind() {
	case reflect.String:
		return rv.String()
	case reflect.Bool:
		return rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rv.Uint()
		if u > uint64(math.MaxInt64) {
			return strconv.FormatUint(u, 10)
		}
		return int64(u)
	case reflect.Float32, reflect.Float64:
		return rv.Float()
	case reflect.Slice, reflect.Array:
		result := make([]interface{}, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			result[i] = sanitizeQdrantValue(rv.Index(i).Interface())
		}
		return result
	case reflect.Map:
		result := make(map[string]interface{}, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			key := fmt.Sprint(iter.Key().Interface())
			result[key] = sanitizeQdrantValue(iter.Value().Interface())
		}
		return result
	case reflect.Struct:
		if t, ok := rv.Interface().(time.Time); ok {
			return t.UTC().Format(time.RFC3339Nano)
		}
	}

	// Fall back to a string representation for unsupported types so payload
	// serialization never panics.
	return fmt.Sprint(rv.Interface())
}

// DeletePoint deletes a point from Qdrant
func (q *qdrantClient) DeletePoint(ctx context.Context, pointID string, collection string) error {
	if pointID == "" {
		return fmt.Errorf("point ID cannot be empty")
	}

	if collection == "" {
		collection = q.defaultCollection
	}
	if collection == "" {
		return fmt.Errorf("collection cannot be empty")
	}

	_, err := q.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: collection,
		Points: &qdrant.PointsSelector{
			PointsSelectorOneOf: &qdrant.PointsSelector_Points{
				Points: &qdrant.PointsIdsList{
					Ids: []*qdrant.PointId{
						{
							PointIdOptions: &qdrant.PointId_Uuid{
								Uuid: pointID,
							},
						},
					},
				},
			},
		},
	})

	if err != nil {
		return fmt.Errorf("failed to delete point: %w", err)
	}

	return nil
}

// Close closes the Qdrant client connection
func (q *qdrantClient) Close() error {
	if q.client != nil {
		return q.client.Close()
	}
	return nil
}

// parseQdrantURL parses a Qdrant URL and returns host and port
func parseQdrantURL(rawURL string) (host string, port string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", fmt.Errorf("failed to parse Qdrant URL %q: %w", rawURL, err)
	}

	host = u.Hostname()
	if host == "" {
		return "", "", fmt.Errorf("missing host in Qdrant URL %q", rawURL)
	}

	port = u.Port()
	if port == "" {
		port = "6333"
	}

	// Validate that host:port is well-formed
	if _, err := net.ResolveTCPAddr("tcp", net.JoinHostPort(host, port)); err != nil {
		return "", "", fmt.Errorf("invalid Qdrant address %s:%s: %w", host, port, err)
	}

	return host, port, nil
}

// noOpQdrantClient is a no-op implementation when Qdrant is unavailable
type noOpQdrantClient struct {
	logger *Logger
}

func (n *noOpQdrantClient) UpsertPoint(ctx context.Context, point *QdrantPoint) error {
	n.logger.Debug(ctx, "Qdrant unavailable, skipping embedding storage")
	return nil
}

func (n *noOpQdrantClient) DeletePoint(ctx context.Context, pointID string, collection string) error {
	n.logger.Debug(ctx, "Qdrant unavailable, skipping point deletion")
	return nil
}

func (n *noOpQdrantClient) Close() error {
	return nil
}
