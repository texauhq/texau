# Backend Service Architecture

## Overview

The backend service uses **Gin framework** for HTTP APIs with a clean layered architecture following the repository pattern.

## Technology Stack

- **HTTP Framework**: Gin (github.com/gin-gonic/gin)
- **Dependency Injection**: Uber FX
- **Database**: PostgreSQL (via GORM)
- **Cache**: Two-level caching (LRU + Redis)
- **Message Queue**: RabbitMQ
- **Storage**: AWS S3
- **Authentication**: JWT (golang-jwt/jwt/v5)

---

## Request Flow

```
Client Request
    ↓
1. Gin Router (router/router.go)
    ↓
2. Middleware Chain (in order):
    ├── Recovery Middleware (panic recovery)
    ├── Request ID Middleware (X-Request-ID)
    ├── Logging Middleware (request/response logging)
    ├── CORS Middleware (CORS headers)
    ├── API Gateway Middleware (API key validation - optional)
    └── Auth Middleware (JWT validation - protected routes only)
    ↓
3. Handler (handlers/*.go)
    ├── Step 1: Bind JSON (c.ShouldBindJSON)
    ├── Step 2: Custom Validation (validator)
    └── Step 3: Call Service Layer
    ↓
4. Validation Layer (validation/*.go)
    ├── Business rule validation
    ├── Data format validation
    └── Returns detailed error messages
    ↓
5. Service Layer (services/*.go)
    ├── Business logic
    ├── Calls repository (data access)
    ├── Calls cache (if needed)
    ├── Calls storage (S3, if needed)
    ├── Publishes events (producer)
    └── Returns result
    ↓
6. Data Layer (data/postgres.go)
    ├── Repository pattern
    ├── Database queries
    └── Returns models
    ↓
Response flows back: Data → Service → Handler → Client
```

---

## Directory Structure

```
services/backend/
├── main.go                        # Entry point with FX DI
├── .env.example
├── Dockerfile
├── Makefile
├── go.mod & go.sum
│
├── clients/                       # Infrastructure clients
│   ├── config.go                  # Configuration loader
│   ├── logger.go                  # Structured logging (logrus)
│   ├── postgres.go                # PostgreSQL client (GORM)
│   ├── redis.go                   # Redis client
│   ├── rabbitmq.go                # RabbitMQ client
│   └── s3.go                      # AWS S3 client
│
├── entities/                      # Domain models & DTOs
│   ├── config.go                  # App configuration struct
│   ├── models/                    # Database models
│   │   ├── user.go
│   │   └── organization.go
│   ├── requests/                  # Request DTOs
│   │   └── user_request.go
│   └── responses/                 # Response DTOs
│       ├── user_response.go
│       └── common.go
│
├── validation/                    # Validation layer
│   ├── interfaces.go              # Single Validator interface
│   └── validator.go               # Single validator implementation
│
├── data/                          # Repository pattern (Postgres)
│   ├── interfaces.go              # Single RepositoryManager interface
│   └── postgres.go                # Single postgres implementation
│
├── cache/                         # Two-level caching
│   ├── interfaces.go              # Cache manager interface
│   ├── lru.go                     # L1 LRU cache
│   └── manager.go                 # L1 + L2 cache manager
│
├── storage/                       # File storage (S3)
│   ├── interfaces.go              # Storage interface
│   └── s3.go                      # S3 implementation
│
├── services/                      # Business logic
│   ├── interfaces.go              # Single Service interface
│   └── services.go                # Single service implementation
│
├── handlers/                      # HTTP controllers (Gin)
│   ├── interfaces.go              # Single Handler interface
│   └── handlers.go                # Single handler implementation
│
├── middleware/                    # HTTP middleware (Gin)
│   ├── recovery.go                # Panic recovery
│   ├── logging.go                 # Request logging
│   ├── cors.go                    # CORS headers
│   ├── request_id.go              # Request ID generation
│   ├── auth.go                    # JWT validation
│   └── api_gateway.go             # API key validation
│
├── router/                        # Route definitions (Gin)
│   └── router.go                  # All routes + middleware
│
├── producer/                      # Event publishing
│   └── event_producer.go          # RabbitMQ producer
│
└── internal/                      # Internal utilities
    ├── server.go                  # HTTP server setup
    └── lifecycle.go               # Graceful shutdown
```

---

## Architecture Pattern: Single Interface Per Layer

This service follows a **single interface pattern** where each layer has:

- **1 interface file** (`interfaces.go`) - Defines ONE interface with all methods
- **1 implementation file** - Contains ONE struct implementing all interface methods

### Benefits

- **Simplicity**: Easy to understand and navigate
- **Single Responsibility**: Each layer has one clear purpose
- **Easy Testing**: Mock one interface per layer
- **File-based Organization**: Can split into multiple files later if needed

### Layer Structure

```
data/
├── interfaces.go        → RepositoryManager interface
└── postgres.go         → postgresRepositoryManager implementation

validation/
├── interfaces.go        → Validator interface
└── validator.go        → validator implementation

services/
├── interfaces.go        → Service interface
└── services.go         → service implementation

handlers/
├── interfaces.go        → Handler interface
└── handlers.go         → handler implementation
```

---

## How to Add a New API Endpoint

### Example: Add "Create User" endpoint

#### Step 1: Add method to Validator interface

```go
// validation/interfaces.go
type Validator interface {
    ValidateExampleRequest(input string) error
    ValidateCreateUser(req *requests.CreateUserRequest) error  // ← Add this
}
```

#### Step 2: Implement validation logic

```go
// validation/validator.go
func (v *validator) ValidateCreateUser(req *requests.CreateUserRequest) error {
    if strings.TrimSpace(req.Email) == "" {
        return fmt.Errorf("email is required")
    }
    if len(req.Password) < 8 {
        return fmt.Errorf("password must be at least 8 characters")
    }
    return nil
}
```

#### Step 3: Add method to Service interface

```go
// services/interfaces.go
type Service interface {
    GenerateToken(ctx context.Context, user *models.User) (string, error)
    ValidateToken(ctx context.Context, token string) (*models.User, error)
    CreateUser(ctx context.Context, req *requests.CreateUserRequest) (*models.User, error)  // ← Add this
}
```

#### Step 4: Implement service logic

```go
// services/services.go
func (s *service) CreateUser(ctx context.Context, req *requests.CreateUserRequest) (*models.User, error) {
    // Hash password
    hashedPassword, err := s.HashPassword(req.Password)
    if err != nil {
        return nil, err
    }

    // Create user in database
    user := &models.User{
        Email:    req.Email,
        Password: hashedPassword,
    }

    if err := s.repo.CreateUser(ctx, user); err != nil {
        return nil, err
    }

    return user, nil
}
```

#### Step 5: Add method to Handler interface

```go
// handlers/interfaces.go
type Handler interface {
    HealthCheck(ctx *gin.Context)
    GetExample(ctx *gin.Context)
    CreateUser(ctx *gin.Context)  // ← Add this
}
```

#### Step 6: Implement handler

```go
// handlers/handlers.go
func (h *handler) CreateUser(ctx *gin.Context) {
    var req requests.CreateUserRequest

    // Step 1: Bind JSON
    if err := ctx.ShouldBindJSON(&req); err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
        return
    }

    // Step 2: Validate
    if err := h.validator.ValidateCreateUser(&req); err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
        return
    }

    // Step 3: Call service
    user, err := h.service.CreateUser(ctx.Request.Context(), &req)
    if err != nil {
        h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create user")
        ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to create user"})
        return
    }

    // Step 4: Return response
    ctx.JSON(http.StatusCreated, gin.H{"data": user})
}
```

#### Step 7: Add route

```go
// router/router.go
func SetupRouter(...) *gin.Engine {
    // ...
    v1 := router.Group("/api/v1")
    {
        v1.GET("/example", handler.GetExample)
        v1.POST("/users", handler.CreateUser)  // ← Add this
    }
    return router
}
```

**Note**: No changes needed in `main.go` - all dependencies are already wired!

---

## Current API Routes

### Health Check (No Auth)

- `GET /health` - Health check with database status

### Example Endpoint (No Auth)

- `GET /api/v1/example?input=test` - Example endpoint demonstrating validation → service → response flow

### Adding More Routes

Follow the "How to Add a New API Endpoint" section above to add new endpoints.

---

## Key Differences: Backend vs Workflow Service

| Aspect               | Backend Service               | Workflow Service                      |
| -------------------- | ----------------------------- | ------------------------------------- |
| **HTTP Framework**   | Gin (full REST API)           | net/http (basic health check)         |
| **Main Purpose**     | API Gateway for all routes    | Message consumer + workflow execution |
| **main.go Location** | Root level                    | Root level                            |
| **Routing**          | Complex with middleware chain | Simple health endpoint                |
| **Validation**       | Dedicated validation layer    | N/A (no user input)                   |
| **Use Cases**        | User management, CRUD ops     | Background job processing             |

---

## Handler Flow Breakdown

### Example: POST /api/v1/users (Create User)

```go
func (h *UserHandler) CreateUser(c *gin.Context) {
    var req requests.CreateUserRequest

    // STEP 1: Bind JSON (Gin's built-in validation)
    if err := c.ShouldBindJSON(&req); err != nil {
        return responses.ErrorResponse{Code: "VALIDATION_ERROR"}
    }

    // STEP 2: Custom business validation
    if err := h.userValidator.ValidateCreateUser(&req); err != nil {
        return responses.ErrorResponse{Code: "VALIDATION_ERROR"}
    }

    // STEP 3: Call service layer (business logic)
    user, err := h.userService.CreateUser(c.Request.Context(), &req)
    if err != nil {
        return responses.ErrorResponse{Code: "CREATE_USER_ERROR"}
    }

    return responses.SuccessResponse{Data: user}
}
```

### Validation Layer Benefits

1. **Separation of Concerns**: Validation logic separated from handlers
2. **Reusability**: Validators can be reused across multiple handlers
3. **Testability**: Easy to unit test validation rules
4. **Clean Code**: Handlers remain thin and focused
5. **Business Rules**: Complex validation beyond struct tags

### Example Validations

```go
// Email validation
func validateEmail(email string) error {
    emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
    if !emailRegex.MatchString(email) {
        return fmt.Errorf("invalid email format")
    }
    return nil
}

// Password strength validation
func validatePassword(password string) error {
    if len(password) < 8 {
        return fmt.Errorf("password must be at least 8 characters")
    }
    hasLetter := regexp.MustCompile(`[a-zA-Z]`).MatchString(password)
    hasNumber := regexp.MustCompile(`[0-9]`).MatchString(password)
    if !hasLetter || !hasNumber {
        return fmt.Errorf("password must contain letters and numbers")
    }
    return nil
}
```

---

## Running the Service

```bash
# Development
make run

# With hot reload (requires air)
make dev

# Build
make build

# Run tests
make test

# Docker
make docker-build
make docker-run
```

---

## Environment Variables

See `.env.example` for all configuration options.

Key variables:

- `SERVER_PORT=8080` - HTTP server port
- `DB_HOST`, `DB_PORT`, `DB_NAME` - PostgreSQL config
- `REDIS_HOST`, `REDIS_PORT` - Redis config
- `RABBITMQ_URL` - RabbitMQ connection string
- `JWT_SECRET` - JWT signing secret
- `API_GATEWAY_ENABLED=false` - Enable/disable API gateway middleware
