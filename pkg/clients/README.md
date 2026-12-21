# pkg/clients

Common infrastructure clients for Texau V3 Workflows services.

## Version

Current: v0.1.0

## Packages

This package consolidates all infrastructure clients used across the Texau V3 services:

- **RabbitMQ Client** - Message queue client with auto-reconnection
- **Redis Cache Client** - Cache client with graceful degradation
- **LRU Cache** - In-memory LRU cache (thread-safe)
- **PostgreSQL ORM Client** - Database client with GORM (postgresorm)
- **PostgreSQL Raw Client** - Database client with database/sql (postgres)
- **AWS SSM Client** - Parameter Store client with caching
- **AWS S3 Client** - Object storage client
- **PostHog Client** - Analytics and event tracking client
- **Config** - Shared configuration structures

## Local setup

The services use the modules in this checkout. From the repository root, run the tests with Go 1.26 or later.

```sh
go -C pkg/clients test ./...
```

## Usage

### Configuration from Environment Variables

The config package provides helpers to load configuration from environment variables:

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/config"

// Load PostgreSQL config from environment
pgConfig := config.LoadPostgresConfigFromEnv()
// Uses: DB_HOST, DB_PORT, DB_USER, DB_PASSWORD, DB_NAME, DB_SSL_MODE, etc.

// Load Redis config from environment
redisConfig := config.LoadRedisConfigFromEnv()
// Uses: REDIS_HOST, REDIS_PORT, REDIS_PASSWORD, REDIS_DB, etc.

// Load RabbitMQ config from environment
rabbitConfig := config.LoadRabbitMQConfigFromEnv()
// Uses: RABBITMQ_URL, RABBITMQ_QUEUE, etc.

// Load AWS S3 config from environment
s3Config := config.LoadS3ConfigFromEnv()
// Uses: AWS_REGION, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_S3_BUCKET

// Load AWS SSM config from environment
ssmConfig := config.LoadSSMConfigFromEnv()
// Uses: AWS_REGION, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, SSM_CACHE_TTL

// Load PostHog config from environment
posthogConfig := config.LoadPostHogConfigFromEnv()
// Uses: POSTHOG_API_KEY, POSTHOG_HOST, POSTHOG_DISABLED

// Or use the helper functions directly
dbHost := config.GetEnv("DB_HOST", "localhost")
dbPort := config.GetEnvInt("DB_PORT", 5432)
enableCache := config.GetEnvBool("ENABLE_CACHE", true)
timeout := config.GetEnvDuration("REQUEST_TIMEOUT", 30*time.Second)
```

**Environment Variable Constants:**
```go
config.EnvDBHost              // "DB_HOST"
config.EnvDBPort              // "DB_PORT"
config.EnvDBUser              // "DB_USER"
config.EnvDBPassword          // "DB_PASSWORD"
config.EnvRedisHost           // "REDIS_HOST"
config.EnvRabbitMQURL         // "RABBITMQ_URL"
config.EnvAWSRegion           // "AWS_REGION"
config.EnvPostHogAPIKey       // "POSTHOG_API_KEY"
config.EnvPostHogHost         // "POSTHOG_HOST"
config.EnvPostHogDisabled     // "POSTHOG_DISABLED"
// ... and more (see config/env.go)
```

### Logger

All clients require a logger from the `pkg/observability` package:

```go
import "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"

// Create a new logger with structured logging support (uses logrus)
log := logging.NewLogger()

// Simple logging
log.Info(ctx, "Server started")
log.Errorf(ctx, "Failed to connect: %v", err)

// Structured logging with fields
log.WithFields(ctx, map[string]interface{}{
    "user_id": 123,
    "action": "login",
}).Info("User action")

// Error logging with context and stack trace
log.WithError(ctx, err).Error("Operation failed")
```

See [pkg/observability](../observability/README.md) for more details on logging capabilities.

### RabbitMQ Client

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/rabbitmq"

config := &rabbitmq.Config{
    URL:            os.Getenv("RABBITMQ_URL"),
    Queue:          "my-queue",
    Durable:        true,
    AutoReconnect:  true,
}

client, err := rabbitmq.NewClient(config, logger)
if err != nil {
    log.Fatal(err)
}
defer client.Close()

// Publish message
err = client.Publish(ctx, []byte(`{"message": "hello"}`))
```

### Redis Cache Client

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/rediscache"

config := &config.RedisConfig{
    Host:     "localhost",
    Port:     "6379",
    Password: "",
    DB:       0,
}

client, err := rediscache.NewClient(config, logger)
if err != nil {
    log.Fatal(err)
}
defer client.Close()

// Set and get
client.Set(ctx, "key", "value", 10*time.Minute)
val, _ := client.Get(ctx, "key")
```

### PostgreSQL Clients

We provide two PostgreSQL clients for different use cases:

#### Option 1: GORM Client (Recommended for most cases)

Use this for CRUD operations, relationships, and ORM features:

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/postgresorm"
import "github.com/texauhq/texau-v3-workflows/pkg/clients/config"

cfg := &config.PostgresConfig{
    Host:         "localhost",
    Port:         "5432",
    User:         "postgres",
    Password:     "password",
    Database:     "mydb",
    SSLMode:      "disable",
    MaxOpenConns: 25,
    MaxIdleConns: 25,
    Environment:  "development", // enables GORM query logging
}

db, err := postgresorm.NewClient(cfg, logger)
if err != nil {
    log.Fatal(err)
}

// Use GORM for ORM operations
var users []User
db.Find(&users)
db.Create(&user)
db.Where("id = ?", id).First(&user)
db.Model(&user).Updates(updates)
```

#### Option 2: Raw SQL Client (High Performance)

Use this for high-throughput operations, PostgreSQL arrays, or custom tracing:

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/postgres"
import "github.com/texauhq/texau-v3-workflows/pkg/clients/config"

cfg := &config.PostgresConfig{
    Host:            "localhost",
    Port:            "5432",
    User:            "postgres",
    Password:        "password",
    Database:        "mydb",
    SSLMode:         "disable",
    MaxOpenConns:    25,
    MaxIdleConns:    25,
    ConnMaxLifetime: 3600,  // seconds
    ConnMaxIdleTime: 600,   // seconds
}

client, err := postgres.NewClient(cfg, logger)
if err != nil {
    log.Fatal(err)
}

// Use raw SQL with database/sql
rows, err := client.QueryContext(ctx, "SELECT * FROM users WHERE id = $1", userID)
result, err := client.ExecContext(ctx, "UPDATE users SET name = $1 WHERE id = $2", name, id)

// Access underlying sql.DB for advanced operations
db := client.DB()

// PostgreSQL arrays with lib/pq
import "github.com/lib/pq"
_, err = client.ExecContext(ctx,
    "INSERT INTO jobs (id, tags) VALUES ($1, $2)",
    jobID,
    pq.Array([]string{"tag1", "tag2"}),
)
```

**When to use which:**

| Feature | GORM (postgresorm) | Raw SQL (postgres) |
|---------|-------------------|-------------------|
| CRUD operations | ✅ Best choice | ⚠️ Verbose |
| Relationships | ✅ Built-in | ❌ Manual joins |
| Migrations | ✅ Auto-migrate | ❌ Manual |
| Type safety | ✅ Compile-time | ⚠️ Runtime |
| Performance | Good | ✅ Maximum |
| PostgreSQL arrays | ⚠️ Supported | ✅ Native pq.Array |
| Custom tracing | ⚠️ Limited | ✅ Full control |
| Code volume | Low | High |

**Recommendation**: Use `postgresorm` for backend/workflow services (CRUD), use `postgres` for webhook/job queue services (high throughput).

### AWS SSM Client

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/aws/ssm"

config := &ssm.Config{
    Region:          "us-east-1",
    AccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
    SecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
}

client, err := ssm.NewClient(config, logger, redisClient)
if err != nil {
    log.Fatal(err)
}

// Get parameter
value, err := client.GetParameter(ctx, "/myapp/config/api-key")

// Get CRM credentials
creds, err := client.GetCrmCredentials(ctx, "/workspace-123/hubspot")
```

### LRU Cache

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/lru"

// Create cache with capacity of 1000 items
cache := lru.NewCache(1000)

// Set value
cache.Set("key", "value")

// Get value
if value, found := cache.Get("key"); found {
    fmt.Println(value)
}

// Delete
cache.Delete("key")

// Clear all
cache.Clear()
```

### PostHog Client

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"

config := &config.PostHogConfig{
    APIKey:   os.Getenv("POSTHOG_API_KEY"),
    Host:     "https://app.posthog.com", // Optional: defaults to PostHog cloud
    Disabled: false, // Set to true to disable tracking (useful for dev/test)
}

client, err := posthog.NewClient(config, logger)
if err != nil {
    log.Fatal(err)
}
defer client.Close()

// Capture an event
client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: "user-123",
    Event:      "workflow_executed",
    Properties: map[string]interface{}{
        "workflow_id": "wf-456",
        "status":      "success",
        "duration_ms": 1234,
    },
})

// Identify a user with properties
client.Identify(ctx, posthog.IdentifyEvent{
    DistinctID: "user-123",
    Properties: map[string]interface{}{
        "email":    "user@example.com",
        "plan":     "enterprise",
        "created":  "2024-01-01",
    },
})

// Create an alias (link anonymous ID to user ID)
client.Alias(ctx, posthog.AliasEvent{
    DistinctID: "user-123",
    Alias:      "anonymous-xyz",
})

// Using helper functions
event := posthog.NewCaptureEvent("user-123", "button_clicked", map[string]interface{}{
    "button": "submit",
})
client.Capture(ctx, event)
```

## Features

### RabbitMQ
- ✅ Auto-reconnection with exponential backoff
- ✅ Thread-safe operations
- ✅ Multiple publish modes (queue, exchange)
- ✅ Consumer with auto-reconnect
- ✅ Health checks

### Redis Cache
- ✅ Graceful degradation (noop client on failure)
- ✅ Connection pooling
- ✅ Configurable timeouts
- ✅ Raw client access for advanced operations

### LRU Cache
- ✅ Thread-safe operations
- ✅ Configurable capacity
- ✅ Automatic eviction of least recently used items
- ✅ Simple key-value interface

### PostgreSQL ORM (postgresorm)
- ✅ GORM integration
- ✅ CRUD operations with models
- ✅ Relationships and associations
- ✅ Connection pooling (configurable)
- ✅ Environment-based logging
- ✅ SSL support
- ✅ Auto-migrations support

### PostgreSQL Raw (postgres)
- ✅ database/sql with lib/pq driver
- ✅ High-performance operations
- ✅ PostgreSQL array support (pq.Array)
- ✅ Transaction support
- ✅ Connection pool tuning (lifetime, idle time)
- ✅ Schema initialization from SQL files
- ✅ SSL support
- ✅ Structured logging integration

### AWS SSM
- ✅ Redis caching layer (10-minute TTL)
- ✅ CRM credential management
- ✅ Graceful degradation (noop client)
- ✅ Support for SecureString parameters

### PostHog
- ✅ Event tracking (Capture, Identify, Alias)
- ✅ Graceful degradation (noop client when disabled or API key missing)
- ✅ Environment-based disabling (useful for dev/test)
- ✅ Batching support (30-second intervals)
- ✅ Custom PostHog host configuration
- ✅ Thread-safe operations
- ✅ Helper functions for common operations

## Testing with Mocks

All clients include mock implementations for easy unit testing without external dependencies.

### RabbitMQ Mock

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/rabbitmq"

func TestMyService(t *testing.T) {
    // Create mock client
    mockMQ := rabbitmq.NewMockClient()

    // Use in your service
    service := NewMyService(mockMQ)
    service.PublishEvent(ctx, []byte("test"))

    // Assert published messages
    messages := mockMQ.GetPublishedMessages()
    assert.Equal(t, 1, len(messages))
    assert.Equal(t, []byte("test"), messages[0].Body)

    // Simulate errors
    mockMQ.SetPublishError(errors.New("connection failed"))
}
```

### Redis Mock

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/rediscache"

func TestMyService(t *testing.T) {
    // Create mock client
    mockRedis := rediscache.NewMockClient()

    // Set and get values
    mockRedis.Set(ctx, "key", "value", 10*time.Minute)
    val, _ := mockRedis.Get(ctx, "key")
    assert.Equal(t, "value", val)

    // Check what was cached
    assert.True(t, mockRedis.HasKey("key"))

    // Simulate errors
    mockRedis.SetGetError(errors.New("connection failed"))
}
```

### PostgreSQL Raw Mock

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/postgres"

func TestMyRepository(t *testing.T) {
    // Create mock client
    mockDB := postgres.NewMockClient()

    // Set expected result
    mockDB.SetExecResult(postgres.NewMockResult(0, 1))

    // Use in your repository
    repo := NewMyRepository(mockDB)
    err := repo.CreateUser(ctx, user)

    // Assert queries executed
    queries := mockDB.GetExecutedQueries()
    assert.Equal(t, 1, len(queries))
    assert.Contains(t, queries[0].Query, "INSERT INTO")

    // Simulate errors
    mockDB.SetExecError(errors.New("constraint violation"))
}
```

### S3 Mock

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/aws/s3"

func TestMyService(t *testing.T) {
    // Create mock client
    mockS3 := s3.NewMockClient()

    // Upload and download
    mockS3.Upload(ctx, "test.txt", []byte("data"), "text/plain")
    data, _ := mockS3.Download(ctx, "test.txt")
    assert.Equal(t, []byte("data"), data)

    // Check what was uploaded
    uploads := mockS3.GetUploadedObjects()
    assert.Equal(t, 1, len(uploads))
    assert.Equal(t, "test.txt", uploads[0].Key)

    // Simulate errors
    mockS3.SetUploadError(errors.New("access denied"))
}
```

### SSM Mock

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/aws/ssm"

func TestMyService(t *testing.T) {
    // Create mock client
    mockSSM := ssm.NewMockClient()

    // Set parameters
    mockSSM.SetParameter("/myapp/api-key", "secret123")

    // Get parameters
    val, _ := mockSSM.GetParameter(ctx, "/myapp/api-key")
    assert.Equal(t, "secret123", val)

    // Check what was called
    calls := mockSSM.GetGetParameterCalls()
    assert.Equal(t, 1, len(calls))
    assert.Equal(t, "/myapp/api-key", calls[0])

    // Simulate errors
    mockSSM.SetGetParameterError(errors.New("parameter not found"))
}
```

### PostHog Mock

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"

func TestMyService(t *testing.T) {
    // Create mock client
    mockPostHog := posthog.NewMockClient()

    // Use in your service
    service := NewMyService(mockPostHog)
    service.TrackWorkflowExecution(ctx, "user-123", "wf-456")

    // Assert events were captured
    events := mockPostHog.GetCaptureEvents()
    assert.Equal(t, 1, len(events))
    assert.Equal(t, "user-123", events[0].DistinctID)
    assert.Equal(t, "workflow_executed", events[0].Event)

    // Check specific events
    assert.True(t, mockPostHog.HasCaptureEvent("user-123", "workflow_executed"))

    // Check identify events
    identifyEvents := mockPostHog.GetIdentifyEvents()
    assert.Equal(t, 1, len(identifyEvents))

    // Check call counts
    assert.Equal(t, 1, mockPostHog.GetCaptureCalls())
    assert.Equal(t, 1, mockPostHog.GetIdentifyCalls())

    // Simulate errors
    mockPostHog.SetCaptureError(errors.New("api error"))

    // Reset for next test
    mockPostHog.Reset()
}
```

### Mock Benefits

- ✅ **No External Dependencies**: Tests run without RabbitMQ, Redis, PostgreSQL, AWS services, or PostHog
- ✅ **Fast Execution**: In-memory operations, no network latency
- ✅ **Deterministic**: Predictable behavior for reliable tests
- ✅ **Error Simulation**: Test error handling paths
- ✅ **Assertion Helpers**: Built-in methods to verify interactions
- ✅ **Thread-Safe**: Concurrent test execution supported

## License

MIT
