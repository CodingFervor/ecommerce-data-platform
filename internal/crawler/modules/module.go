package modules

import (
	"context"
	"database/sql"

	crawler "github.com/CodingFervor/ecommerce-data-platform/internal/crawler"
)

// Module defines a scraping module for a specific platform or data type.
type Module interface {
	// ID returns the unique module identifier (e.g. "taobao", "amazon_price_compare").
	ID() string
	// Name returns the display name.
	Name() string
	// Category returns the module category: "platform_cn", "platform_global", "scraper".
	Category() string
	// Description returns a short description.
	Description() string
	// Execute runs the module with the given parameters.
	Execute(ctx context.Context, params *ModuleParams) (*ModuleResult, error)
}

// ModuleParams holds parameters for a module execution.
type ModuleParams struct {
	TaskID     int64
	TenantID   int64
	SourceID   int64
	Keywords   []string
	URLs       []string
	CategoryID string
	MaxPages   int
	MaxItems   int
	Extra      map[string]interface{} // module-specific params
}

// ModuleResult holds the result of a module execution.
type ModuleResult struct {
	ItemsFound int
	ItemsSaved int
	Pages      int
	Errors     []string
	Warnings   []string
	Data       map[string]interface{} // module-specific results
}

// Registry holds all registered modules.
type Registry struct {
	modules map[string]Module
}

var defaultRegistry = &Registry{modules: make(map[string]Module)}

// Register adds a module to the global registry.
func Register(m Module) { defaultRegistry.Register(m) }

// Get returns a module by ID.
func Get(id string) (Module, bool) { return defaultRegistry.Get(id) }

// All returns all registered modules.
func All() map[string]Module { return defaultRegistry.All() }

func (r *Registry) Register(m Module) { r.modules[m.ID()] = m }
func (r *Registry) Get(id string) (Module, bool) { m, ok := r.modules[id]; return m, ok }
func (r *Registry) All() map[string]Module { return r.modules }

// NewEngine creates a crawler engine for module use with anti-detection enabled.
func NewEngine(db *sql.DB, proxyGroupID int64, rateLimit int) *crawler.Engine {
	cfg := crawler.DefaultAntiDetectConfig()
	if rateLimit > 0 {
		cfg.RequestsPerHour = rateLimit * 60 // convert RPM to RPH
	}
	opts := []crawler.Option{
		crawler.WithRetries(3),
		crawler.WithDelay(2e9, 6e9), // 2-6 seconds
		crawler.WithAntiDetect(cfg),
	}
	return crawler.NewEngine(opts...)
}

func init() {
	// Auto-register all 30 modules
	registerChinaPlatforms()
	registerGlobalPlatforms()
	registerScrapers()
}
