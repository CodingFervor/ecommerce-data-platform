package crawler

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/CodingFervor/ecommerce-data-platform/internal/model"
	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

// ═══════════════════════════════════════════
//  Task Scheduler with Worker Pool
// ═══════════════════════════════════════════

type Scheduler struct {
	db       *sql.DB
	engine   *Engine
	workers  int
	running  bool
	mu       sync.Mutex
	cancelFn context.CancelFunc
	tasks    map[int64]context.CancelFunc // taskID -> cancel func
}

// NewScheduler creates a task scheduler with anti-detection enabled.
func NewScheduler(db *sql.DB, workers int) *Scheduler {
	if workers <= 0 {
		workers = 5
	}
	return &Scheduler{
		db:      db,
		engine:  NewEngine(WithRetries(3), WithDelay(2*time.Second, 6*time.Second), WithAntiDetect(DefaultAntiDetectConfig())),
		workers: workers,
		tasks:   make(map[int64]context.CancelFunc),
	}
}

// Start begins the scheduler loop.
func (s *Scheduler) Start(ctx context.Context) {
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()

	logger.Info("scheduler started", "workers", s.workers)

	// Poll for due tasks every 10 seconds
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("scheduler stopped")
			return
		case <-ticker.C:
			s.pollTasks(ctx)
		}
	}
}

// Stop gracefully stops the scheduler.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = false
	for id, cancel := range s.tasks {
		cancel()
		delete(s.tasks, id)
		logger.Info("cancelled task", "task_id", id)
	}
}

// StartTask manually starts a specific task.
func (s *Scheduler) StartTask(taskID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.tasks[taskID]; exists {
		return fmt.Errorf("task %d is already running", taskID)
	}

	task, err := s.loadTask(taskID)
	if err != nil {
		return fmt.Errorf("load task: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.tasks[taskID] = cancel

	go s.executeTask(ctx, task)
	return nil
}

// CancelTask cancels a running task.
func (s *Scheduler) CancelTask(taskID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel, exists := s.tasks[taskID]; exists {
		cancel()
		delete(s.tasks, taskID)
		logger.Info("task cancelled", "task_id", taskID)
	}
}

// RunningTasks returns IDs of currently running tasks.
func (s *Scheduler) RunningTasks() []int64 {
	s.mu.Lock()
	s.mu.Unlock()
	var ids []int64
	for id := range s.tasks {
		ids = append(ids, id)
	}
	return ids
}

// Engine returns the crawler engine used by the scheduler.
func (s *Scheduler) Engine() *Engine {
	return s.engine
}

// ExecuteModule runs a module by ID with the given params (exposed for API use).
func (s *Scheduler) ExecuteModule(ctx context.Context, moduleID string, params interface{}) (interface{}, error) {
	return nil, fmt.Errorf("use modules.Get() directly")
}

// pollTasks checks for tasks that are due to run.
func (s *Scheduler) pollTasks(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}

	query := `SELECT id FROM crawl_tasks
	          WHERE status IN ('pending', 'running')
	          AND (next_run_at IS NULL OR next_run_at <= NOW())
	          ORDER BY priority DESC, id ASC LIMIT $1`
	rows, err := s.db.Query(query, s.workers)
	if err != nil {
		logger.Error("poll tasks failed", "error", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var taskID int64
		if err := rows.Scan(&taskID); err != nil {
			continue
		}
		if _, exists := s.tasks[taskID]; !exists {
			task, err := s.loadTask(taskID)
			if err != nil {
				continue
			}
			taskCtx, cancel := context.WithCancel(ctx)
			s.tasks[taskID] = cancel
			go s.executeTask(taskCtx, task)
		}
	}
}

// executeTask runs a single crawl task to completion.
func (s *Scheduler) executeTask(ctx context.Context, task *model.CrawlTask) {
	defer func() {
		s.mu.Lock()
		delete(s.tasks, task.ID)
		s.mu.Unlock()
	}()

	s.logTask(task.ID, "info", fmt.Sprintf("Starting task: %s (type=%s)", task.Name, task.Type))

	// Update status
	s.updateTaskStatus(task.ID, "running", 0)
	now := time.Now()
	s.db.Exec(`UPDATE crawl_tasks SET started_at = $1 WHERE id = $2`, now, task.ID)

	// Load source
	source, err := s.loadSource(task.SourceID)
	if err != nil {
		s.failTask(task.ID, fmt.Sprintf("source load error: %v", err))
		return
	}

	// Setup proxy if configured
	engine := s.engine
	if task.ProxyGroupID != nil && *task.ProxyGroupID > 0 {
		rotator, err := NewProxyRotator(s.db, *task.ProxyGroupID)
		if err != nil {
			s.logTask(task.ID, "warn", fmt.Sprintf("proxy setup failed: %v, using direct", err))
		} else {
			engine = NewEngine(
				WithRetries(source.RetryCount),
				WithDelay(time.Duration(source.RateLimit/2)*time.Second, time.Duration(source.RateLimit)*time.Second),
				WithProxy(rotator.Get),
			)
		}
	}

	// Get parser
	parser := GetParser(source.Platform)

	// Execute based on task type
	var itemsFound, itemsSaved int
	switch task.Type {
	case "product_list", "keyword_rank", "category":
		itemsFound, itemsSaved, err = s.crawlProductList(ctx, engine, parser, task, source)
	case "product_detail":
		itemsFound, itemsSaved, err = s.crawlProductDetails(ctx, engine, parser, task, source)
	case "price_monitor":
		itemsFound, itemsSaved, err = s.crawlPriceMonitor(ctx, engine, parser, task, source)
	case "review":
		itemsFound, itemsSaved, err = s.crawlReviews(ctx, engine, parser, task, source)
	default:
		itemsFound, itemsSaved, err = s.crawlProductList(ctx, engine, parser, task, source)
	}

	// Update final status
	if err != nil {
		s.failTask(task.ID, err.Error())
	} else {
		progress := 100
		s.db.Exec(`UPDATE crawl_tasks SET status='completed', progress=$1, items_found=$2, items_saved=$3,
		           finished_at=$4, next_run_at=$5 WHERE id=$6`,
			progress, itemsFound, itemsSaved, time.Now(), s.calcNextRun(task.Schedule), task.ID)
		s.logTask(task.ID, "info", fmt.Sprintf("Task completed: found=%d saved=%d", itemsFound, itemsSaved))
	}
}

// crawlProductList crawls product listings by keyword.
func (s *Scheduler) crawlProductList(ctx context.Context, engine *Engine, parser PlatformParser, task *model.CrawlTask, source *model.DataSource) (int, int, error) {
	var keywords []string
	json.Unmarshal([]byte(task.Keywords), &keywords)
	if len(keywords) == 0 {
		return 0, 0, fmt.Errorf("no keywords specified")
	}

	var totalFound, totalSaved int
	for _, kw := range keywords {
		if ctx.Err() != nil {
			return totalFound, totalSaved, ctx.Err()
		}

		for page := 1; page <= task.MaxPages; page++ {
			searchURL := BuildSearchURL(source.Platform, kw, page)
			req := &Request{
				URL:    searchURL,
				Method: "GET",
				Meta:   map[string]interface{}{"keyword": kw, "page": page},
			}

			resp, err := engine.Fetch(ctx, req)
			if err != nil {
				s.logTask(task.ID, "error", fmt.Sprintf("fetch page %d failed: %v", page, err))
				continue
			}

			products, nextURL, parseErr := parser.ParseList(resp.Body)
			if parseErr != nil {
				s.logTask(task.ID, "warn", fmt.Sprintf("parse page %d failed: %v", page, parseErr))
			}

			totalFound += len(products)
			for _, p := range products {
				p.Platform = source.Platform
				saved, err := s.saveProduct(task.TenantID, task.ID, source.ID, p)
				if err != nil {
					s.logTask(task.ID, "warn", fmt.Sprintf("save product failed: %v", err))
				} else if saved {
					totalSaved++
				}
			}

			// Update progress
			progress := page * 100 / task.MaxPages
			if progress > 95 {
				progress = 95
			}
			s.db.Exec(`UPDATE crawl_tasks SET progress=$1, items_found=$2, items_saved=$3 WHERE id=$4`,
				progress, totalFound, totalSaved, task.ID)

			if nextURL == "" || len(products) == 0 {
				break
			}
		}
	}
	return totalFound, totalSaved, nil
}

// crawlProductDetails crawls individual product detail pages.
func (s *Scheduler) crawlProductDetails(ctx context.Context, engine *Engine, parser PlatformParser, task *model.CrawlTask, source *model.DataSource) (int, int, error) {
	var urls []string
	json.Unmarshal([]byte(task.URLs), &urls)
	if len(urls) == 0 {
		return 0, 0, fmt.Errorf("no URLs specified")
	}

	var totalFound, totalSaved int
	for i, productURL := range urls {
		if ctx.Err() != nil {
			return totalFound, totalSaved, ctx.Err()
		}

		req := &Request{URL: productURL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil {
			s.logTask(task.ID, "error", fmt.Sprintf("fetch detail %s failed: %v", productURL, err))
			continue
		}

		product, parseErr := parser.ParseDetail(resp.Body)
		if parseErr != nil {
			s.logTask(task.ID, "warn", fmt.Sprintf("parse detail failed: %v", parseErr))
			continue
		}

		totalFound++
		product.URL = productURL
		product.Platform = source.Platform
		saved, err := s.saveProduct(task.TenantID, task.ID, source.ID, product)
		if err == nil && saved {
			totalSaved++
		}

		progress := (i + 1) * 100 / len(urls)
		s.db.Exec(`UPDATE crawl_tasks SET progress=$1, items_found=$2, items_saved=$3 WHERE id=$4`,
			progress, totalFound, totalSaved, task.ID)
	}
	return totalFound, totalSaved, nil
}

// crawlPriceMonitor re-crawls known products to track price changes.
func (s *Scheduler) crawlPriceMonitor(ctx context.Context, engine *Engine, parser PlatformParser, task *model.CrawlTask, source *model.DataSource) (int, int, error) {
	// Get products from the last crawl
	rows, err := s.db.Query(`SELECT id, url, price, platform_id FROM products
		WHERE tenant_id=$1 AND source_id=$2 AND status='active'
		ORDER BY last_seen_at DESC LIMIT $3`, task.TenantID, source.ID, task.MaxItems)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	type target struct {
		ID         int64
		URL        string
		OldPrice   float64
		PlatformID string
	}
	var targets []target
	for rows.Next() {
		var t target
		rows.Scan(&t.ID, &t.URL, &t.OldPrice, &t.PlatformID)
		targets = append(targets, t)
	}

	var totalFound, totalSaved int
	for i, t := range targets {
		if ctx.Err() != nil {
			return totalFound, totalSaved, ctx.Err()
		}

		req := &Request{URL: t.URL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil {
			continue
		}

		product, _ := parser.ParseDetail(resp.Body)
		if product == nil || product.Price == 0 {
			continue
		}

		totalFound++

		// Record price change
		if t.OldPrice > 0 && product.Price != t.OldPrice {
			change := product.Price - t.OldPrice
			changePct := change / t.OldPrice * 100
			s.db.Exec(`INSERT INTO price_history (product_id, price, old_price, change_amount, change_pct, currency)
				VALUES ($1, $2, $3, $4, $5, $6)`, t.ID, product.Price, t.OldPrice, change, changePct, product.Currency)

			s.logTask(task.ID, "info", fmt.Sprintf("Price change: product %d %.2f->%.2f (%.1f%%)", t.ID, t.OldPrice, product.Price, changePct))
			totalSaved++
		}

		// Update product price
		s.db.Exec(`UPDATE products SET price=$1, original_price=$2, last_seen_at=NOW(), updated_at=NOW() WHERE id=$3`,
			product.Price, product.OriginalPrice, t.ID)

		progress := (i + 1) * 100 / len(targets)
		s.db.Exec(`UPDATE crawl_tasks SET progress=$1, items_found=$2, items_saved=$3 WHERE id=$4`,
			progress, totalFound, totalSaved, task.ID)
	}
	return totalFound, totalSaved, nil
}

// crawlReviews crawls product reviews.
func (s *Scheduler) crawlReviews(ctx context.Context, engine *Engine, parser PlatformParser, task *model.CrawlTask, source *model.DataSource) (int, int, error) {
	var urls []string
	json.Unmarshal([]byte(task.URLs), &urls)
	if len(urls) == 0 {
		return 0, 0, fmt.Errorf("no URLs specified")
	}

	var totalFound, totalSaved int
	for _, reviewURL := range urls {
		if ctx.Err() != nil {
			return totalFound, totalSaved, ctx.Err()
		}

		req := &Request{URL: reviewURL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil {
			continue
		}

		reviews, _ := parser.ParseReviews(resp.Body)
		totalFound += len(reviews)
		for _, r := range reviews {
			// Save review to database
			_, err := s.db.Exec(`INSERT INTO product_reviews (product_id, author, rating, content, sentiment, is_positive, review_at)
				VALUES (0, $1, $2, $3, $4, $5, NOW())`, r.Author, r.Rating, r.Content, r.Sentiment, r.IsPositive)
			if err == nil {
				totalSaved++
			}
		}
	}
	return totalFound, totalSaved, nil
}

// ═══════════════════════════════════════════
//  Database helpers
// ═══════════════════════════════════════════

func (s *Scheduler) loadTask(id int64) (*model.CrawlTask, error) {
	t := &model.CrawlTask{}
	err := s.db.QueryRow(`SELECT id, tenant_id, source_id, name, type, keywords, category_id, urls,
		selectors, filters, priority, schedule, proxy_group_id, max_pages, max_items
		FROM crawl_tasks WHERE id=$1`, id).
		Scan(&t.ID, &t.TenantID, &t.SourceID, &t.Name, &t.Type, &t.Keywords, &t.CategoryID,
			&t.URLs, &t.Selectors, &t.Filters, &t.Priority, &t.Schedule, &t.ProxyGroupID,
			&t.MaxPages, &t.MaxItems)
	return t, err
}

func (s *Scheduler) loadSource(id int64) (*model.DataSource, error) {
	src := &model.DataSource{}
	err := s.db.QueryRow(`SELECT id, tenant_id, name, platform, type, base_url, config,
		rate_limit, timeout, retry_count FROM data_sources WHERE id=$1`, id).
		Scan(&src.ID, &src.TenantID, &src.Name, &src.Platform, &src.Type, &src.BaseURL,
			&src.Config, &src.RateLimit, &src.Timeout, &src.RetryCount)
	return src, err
}

func (s *Scheduler) updateTaskStatus(id int64, status string, progress int) {
	s.db.Exec(`UPDATE crawl_tasks SET status=$1, progress=$2, updated_at=NOW() WHERE id=$3`, status, progress, id)
}

func (s *Scheduler) failTask(id int64, errMsg string) {
	s.db.Exec(`UPDATE crawl_tasks SET status='failed', error_message=$1, finished_at=NOW() WHERE id=$2`, errMsg, id)
	s.logTask(id, "error", errMsg)
}

func (s *Scheduler) saveProduct(tenantID, taskID, sourceID int64, p *ParsedProduct) (bool, error) {
	images, _ := json.Marshal(p.Images)
	attrs, _ := json.Marshal(p.Attributes)
	tags, _ := json.Marshal(p.Tags)
	skus, _ := json.Marshal(nil)

	var productID int64
	err := s.db.QueryRow(`INSERT INTO products (tenant_id, task_id, source_id, platform, platform_id,
		title, subtitle, brand, category, category_path, url, main_image, images,
		description, price, original_price, currency, sales, rating, review_count,
		seller_name, seller_id, seller_url, shop_name, location, stock,
		skus, attributes, tags, first_seen_at, last_seen_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,NOW(),NOW())
		ON CONFLICT (tenant_id, platform, platform_id) DO UPDATE SET
		title=EXCLUDED.title, price=EXCLUDED.price, original_price=EXCLUDED.original_price,
		sales=EXCLUDED.sales, rating=EXCLUDED.rating, review_count=EXCLUDED.review_count,
		seller_name=EXCLUDED.seller_name, shop_name=EXCLUDED.shop_name,
		images=EXCLUDED.images, attributes=EXCLUDED.attributes,
		last_seen_at=NOW(), updated_at=NOW()
		RETURNING id`,
		tenantID, taskID, sourceID, p.Platform, p.PlatformID,
		p.Title, p.Subtitle, p.Brand, p.Category, p.CategoryPath, p.URL, p.MainImage, images,
		p.Description, p.Price, p.OriginalPrice, p.Currency, p.Sales, p.Rating, p.ReviewCount,
		p.SellerName, p.SellerID, p.SellerURL, p.ShopName, p.Location, p.Stock,
		skus, attrs, tags,
	).Scan(&productID)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Scheduler) calcNextRun(schedule string) *time.Time {
	if schedule == "" || schedule == "once" {
		return nil
	}
	var next time.Time
	switch schedule {
	case "hourly":
		next = time.Now().Add(1 * time.Hour)
	case "daily":
		next = time.Now().Add(24 * time.Hour)
	case "weekly":
		next = time.Now().Add(7 * 24 * time.Hour)
	case "monthly":
		next = time.Now().Add(30 * 24 * time.Hour)
	default:
		next = time.Now().Add(24 * time.Hour)
	}
	return &next
}

func (s *Scheduler) logTask(taskID int64, level, message string) {
	logger.Info(fmt.Sprintf("[task:%d] %s", taskID, message), "task_id", taskID, "level", level)
	if s.db != nil {
		s.db.Exec(`INSERT INTO task_logs (task_id, level, message) VALUES ($1, $2, $3)`, taskID, level, message)
	}
}
