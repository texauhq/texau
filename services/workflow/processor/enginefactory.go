package workflow

import (
	"fmt"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/datasource"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/derived"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/output"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/static"
	"github.com/texauhq/texau-v3-workflows/services/workflow/provider_cache"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
)

// EngineFactory creates the appropriate engine for a given node type
type EngineFactory struct {
	staticEngine     engines.ColumnEngine
	datasourceEngine engines.ColumnEngine
	processorEngine  engines.ColumnEngine
	derivedEngine    engines.ColumnEngine
	outputEngine     engines.ColumnEngine
	composioExecutor *processor.ComposioExecutor
	logger           *clients.Logger
}

// NewEngineFactory creates a new engine factory with all engines initialized
func NewEngineFactory(
	dataManager data.Manager,
	cacheManager redis.CacheManager,
	redisClient clients.RedisClient,
	secretsManagerClient secretsmanager.Client,
	logger *clients.Logger,
	config *entities.Config,
	gbClient growthbook.Client,
	rateLimiter ratelimit.ProviderRateLimiter,
	enrichmentCacheManager *provider_cache.EnrichmentCacheManager, // Can be nil when not enabled
	composioExecutor *processor.ComposioExecutor, // Can be nil when COMPOSIO_API_KEY is unset (AG4)
	rabbitMQ *clients.RabbitMQClient, // Used by Write-to-Table output mode to dispatch auto_trigger runs
	dripScheduler ratelimit.DripScheduler, // Used for non-blocking workflow:drip_resume rate-limit deferral
) *EngineFactory {
	outEngine := output.NewEngine(dataManager, cacheManager, redisClient, secretsManagerClient, logger, config, rateLimiter)
	if rabbitMQ != nil {
		outEngine.SetEventPublisher(rabbitMQ)
	}
	if dripScheduler != nil {
		outEngine.SetDripScheduler(dripScheduler)
	}
	dsEngine := datasource.NewEngineWithConfig(dataManager, cacheManager, redisClient, secretsManagerClient, logger, rateLimiter, config)
	if dripScheduler != nil {
		dsEngine.SetDripScheduler(dripScheduler)
	}
	procEngine := processor.NewEngine(dataManager, cacheManager, redisClient, secretsManagerClient, logger, config, gbClient, rateLimiter, enrichmentCacheManager, composioExecutor)
	if dripScheduler != nil {
		procEngine.SetDripScheduler(dripScheduler)
	}
	return &EngineFactory{
		staticEngine:     static.NewEngine(dataManager, cacheManager, logger),
		datasourceEngine: dsEngine,
		processorEngine:  procEngine,
		derivedEngine:    derived.NewEngine(dataManager, cacheManager, logger),
		outputEngine:     outEngine,
		composioExecutor: composioExecutor,
		logger:           logger,
	}
}

// ComposioExecutor returns the shared ComposioExecutor (nil when Composio is disabled).
func (f *EngineFactory) ComposioExecutor() *processor.ComposioExecutor {
	if f == nil {
		return nil
	}
	return f.composioExecutor
}

// ProcessorEngine returns the processor engine (used for the Composio rate limit gate).
func (f *EngineFactory) ProcessorEngine() *processor.Engine {
	if f == nil {
		return nil
	}
	e, _ := f.processorEngine.(*processor.Engine)
	return e
}

// GetEngine returns the appropriate engine for a node type
func (f *EngineFactory) GetEngine(nodeType string) (engines.ColumnEngine, error) {
	switch nodeType {
	case "static":
		return f.staticEngine, nil
	case "datasource":
		return f.datasourceEngine, nil
	case "processor":
		return f.processorEngine, nil
	case "derived":
		return f.derivedEngine, nil
	case "out":
		return f.outputEngine, nil
	default:
		return nil, fmt.Errorf("unknown node type: %s", nodeType)
	}
}

// ValidateNode validates a node configuration
func (f *EngineFactory) ValidateNode(nodeType string, node *entities.Node) error {
	engine, err := f.GetEngine(nodeType)
	if err != nil {
		return err
	}
	return engine.Validate(node)
}
