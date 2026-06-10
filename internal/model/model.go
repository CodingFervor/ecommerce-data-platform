package model

import "time"

// ═══════════════════════════════════════════
//  用户 & 租户
// ═══════════════════════════════════════════

type User struct {
	ID        int64     `json:"id" db:"id"`
	TenantID  int64     `json:"tenant_id" db:"tenant_id"`
	Username  string    `json:"username" db:"username"`
	Password  string    `json:"-" db:"password"`
	Name      string    `json:"name" db:"name"`
	Email     string    `json:"email" db:"email"`
	Phone     string    `json:"phone" db:"phone"`
	Role      string    `json:"role" db:"role"` // admin, operator, viewer
	Status    string    `json:"status" db:"status"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type Tenant struct {
	ID          int64     `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Code        string    `json:"code" db:"code"`
	Plan        string    `json:"plan" db:"plan"` // free, standard, premium, enterprise
	QuotaTasks  int       `json:"quota_tasks" db:"quota_tasks"`
	QuotaProxy  int       `json:"quota_proxy" db:"quota_proxy"`
	Status      string    `json:"status" db:"status"`
	ExpiresAt   time.Time `json:"expires_at" db:"expires_at"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

// ═══════════════════════════════════════════
//  数据源 (电商平台渠道)
// ═══════════════════════════════════════════

type DataSource struct {
	ID            int64     `json:"id" db:"id"`
	TenantID      int64     `json:"tenant_id" db:"tenant_id"`
	Name          string    `json:"name" db:"name"`
	Code          string    `json:"code" db:"code"`
	Platform      string    `json:"platform" db:"platform"` // taobao, tmall, jd, pdd, douyin, amazon, shopee, lazada, custom
	Type          string    `json:"type" db:"type"`         // api, web_scrape, rss, file_upload
	BaseURL       string    `json:"base_url" db:"base_url"`
	Config        string    `json:"-" db:"config"` // JSON: headers, cookies, tokens, selectors
	RateLimit     int       `json:"rate_limit" db:"rate_limit"`
	Timeout       int       `json:"timeout" db:"timeout"` // seconds
	RetryCount    int       `json:"retry_count" db:"retry_count"`
	Status        string    `json:"status" db:"status"` // active, paused, error
	LastSyncAt    *time.Time `json:"last_sync_at" db:"last_sync_at"`
	ErrorMessage  string    `json:"error_message" db:"error_message"`
	CreatedBy     int64     `json:"created_by" db:"created_by"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time `json:"updated_at" db:"updated_at"`
}

// ═══════════════════════════════════════════
//  采集任务
// ═══════════════════════════════════════════

type CrawlTask struct {
	ID            int64      `json:"id" db:"id"`
	TenantID      int64      `json:"tenant_id" db:"tenant_id"`
	SourceID      int64      `json:"source_id" db:"source_id"`
	Name          string     `json:"name" db:"name"`
	Type          string     `json:"type" db:"type"` // product_list, product_detail, price_monitor, review, seller, keyword_rank, category
	Keywords      string     `json:"keywords" db:"keywords"` // JSON array
	CategoryID    string     `json:"category_id" db:"category_id"`
	URLs          string     `json:"urls" db:"urls"` // JSON array
	Selectors     string     `json:"selectors" db:"selectors"` // JSON: CSS/XPath selectors
	Filters       string     `json:"filters" db:"filters"` // JSON: price range, location, etc.
	Priority      int        `json:"priority" db:"priority"` // 1-10
	Schedule      string     `json:"schedule" db:"schedule"` // cron expression or "once", "hourly", "daily"
	ProxyGroupID  *int64     `json:"proxy_group_id" db:"proxy_group_id"`
	MaxPages      int        `json:"max_pages" db:"max_pages"`
	MaxItems      int        `json:"max_items" db:"max_items"`
	Status        string     `json:"status" db:"status"` // pending, running, paused, completed, failed, cancelled
	Progress      int        `json:"progress" db:"progress"` // 0-100
	ItemsFound    int        `json:"items_found" db:"items_found"`
	ItemsSaved    int        `json:"items_saved" db:"items_saved"`
	ErrorMessage  string     `json:"error_message" db:"error_message"`
	StartedAt     *time.Time `json:"started_at" db:"started_at"`
	FinishedAt    *time.Time `json:"finished_at" db:"finished_at"`
	NextRunAt     *time.Time `json:"next_run_at" db:"next_run_at"`
	CreatedBy     int64      `json:"created_by" db:"created_by"`
	CreatedAt     time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at" db:"updated_at"`
}

type TaskLog struct {
	ID        int64     `json:"id" db:"id"`
	TaskID    int64     `json:"task_id" db:"task_id"`
	Level     string    `json:"level" db:"level"` // info, warn, error
	Message   string    `json:"message" db:"message"`
	Data      string    `json:"data" db:"data"` // JSON
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// ═══════════════════════════════════════════
//  采集结果 (商品数据)
// ═══════════════════════════════════════════

type Product struct {
	ID            int64     `json:"id" db:"id"`
	TenantID      int64     `json:"tenant_id" db:"tenant_id"`
	TaskID        int64     `json:"task_id" db:"task_id"`
	SourceID      int64     `json:"source_id" db:"source_id"`
	Platform      string    `json:"platform" db:"platform"`
	PlatformID    string    `json:"platform_id" db:"platform_id"` // 商品在平台的原始ID
	Title         string    `json:"title" db:"title"`
	Subtitle      string    `json:"subtitle" db:"subtitle"`
	Brand         string    `json:"brand" db:"brand"`
	Category      string    `json:"category" db:"category"`
	CategoryPath  string    `json:"category_path" db:"category_path"`
	URL           string    `json:"url" db:"url"`
	MobileURL     string    `json:"mobile_url" db:"mobile_url"`
	MainImage     string    `json:"main_image" db:"main_image"`
	Images        string    `json:"images" db:"images"` // JSON array
	Description   string    `json:"description" db:"description"`
	Price         float64   `json:"price" db:"price"`
	OriginalPrice float64   `json:"original_price" db:"original_price"`
	Currency      string    `json:"currency" db:"currency"`
	Sales         int       `json:"sales" db:"sales"`
	Rating        float64   `json:"rating" db:"rating"`
	ReviewCount   int       `json:"review_count" db:"review_count"`
	SellerName    string    `json:"seller_name" db:"seller_name"`
	SellerID      string    `json:"seller_id" db:"seller_id"`
	SellerURL     string    `json:"seller_url" db:"seller_url"`
	ShopName      string    `json:"shop_name" db:"shop_name"`
	Location      string    `json:"location" db:"location"`
	Stock         int       `json:"stock" db:"stock"`
	SKUs          string    `json:"skus" db:"skus"` // JSON: 规格/SKU列表
	Attributes    string    `json:"attributes" db:"attributes"` // JSON: 商品属性
	Tags          string    `json:"tags" db:"tags"` // JSON array
	Status        string    `json:"status" db:"status"` // active, delisted, deleted
	FirstSeenAt   time.Time `json:"first_seen_at" db:"first_seen_at"`
	LastSeenAt    time.Time `json:"last_seen_at" db:"last_seen_at"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time `json:"updated_at" db:"updated_at"`
}

type PriceHistory struct {
	ID        int64     `json:"id" db:"id"`
	ProductID int64     `json:"product_id" db:"product_id"`
	Price     float64   `json:"price" db:"price"`
	OldPrice  float64   `json:"old_price" db:"old_price"`
	Change    float64   `json:"change" db:"change"` // 涨跌金额
	ChangePct float64   `json:"change_pct" db:"change_pct"` // 涨跌百分比
	Currency  string    `json:"currency" db:"currency"`
	RecordedAt time.Time `json:"recorded_at" db:"recorded_at"`
}

type ProductReview struct {
	ID         int64     `json:"id" db:"id"`
	ProductID  int64     `json:"product_id" db:"product_id"`
	PlatformID string    `json:"platform_id" db:"platform_id"`
	Author     string    `json:"author" db:"author"`
	Rating     float64   `json:"rating" db:"rating"`
	Content    string    `json:"content" db:"content"`
	Images     string    `json:"images" db:"images"` // JSON
	SkuName    string    `json:"sku_name" db:"sku_name"`
	IsPositive bool      `json:"is_positive" db:"is_positive"`
	Sentiment  string    `json:"sentiment" db:"sentiment"` // positive, neutral, negative
	ReviewAt   time.Time `json:"review_at" db:"review_at"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

// ═══════════════════════════════════════════
//  代理管理
// ═══════════════════════════════════════════

type ProxyGroup struct {
	ID          int64     `json:"id" db:"id"`
	TenantID    int64     `json:"tenant_id" db:"tenant_id"`
	Name        string    `json:"name" db:"name"`
	Type        string    `json:"type" db:"type"` // http, https, socks5
	RotateMode  string    `json:"rotate_mode" db:"rotate_mode"` // round_robin, random, least_conn
	Enabled     bool      `json:"enabled" db:"enabled"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

type Proxy struct {
	ID         int64      `json:"id" db:"id"`
	GroupID    int64      `json:"group_id" db:"group_id"`
	Host       string     `json:"host" db:"host"`
	Port       int        `json:"port" db:"port"`
	Username   string     `json:"username" db:"username"`
	Password   string     `json:"-" db:"password"`
	Type       string     `json:"type" db:"type"` // http, https, socks5
	Region     string     `json:"region" db:"region"`
	ISP        string     `json:"isp" db:"isp"`
	Speed      int        `json:"speed" db:"speed"` // ms
	SuccessRate float64   `json:"success_rate" db:"success_rate"`
	FailCount  int        `json:"fail_count" db:"fail_count"`
	TotalCount int        `json:"total_count" db:"total_count"`
	Status     string     `json:"status" db:"status"` // active, disabled, checking
	LastCheckAt *time.Time `json:"last_check_at" db:"last_check_at"`
	LastUsedAt  *time.Time `json:"last_used_at" db:"last_used_at"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

// ═══════════════════════════════════════════
//  关键词监控 & 排名
// ═══════════════════════════════════════════

type Keyword struct {
	ID          int64     `json:"id" db:"id"`
	TenantID    int64     `json:"tenant_id" db:"tenant_id"`
	SourceID    int64     `json:"source_id" db:"source_id"`
	Keyword     string    `json:"keyword" db:"keyword"`
	Platform    string    `json:"platform" db:"platform"`
	Category    string    `json:"category" db:"category"`
	SearchVolume int      `json:"search_volume" db:"search_volume"`
	Competition  float64  `json:"competition" db:"competition"`
	Status      string    `json:"status" db:"status"`
	CreatedBy   int64     `json:"created_by" db:"created_by"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

type KeywordRank struct {
	ID          int64     `json:"id" db:"id"`
	KeywordID   int64     `json:"keyword_id" db:"keyword_id"`
	ProductID   int64     `json:"product_id" db:"product_id"`
	Platform    string    `json:"platform" db:"platform"`
	Position    int       `json:"position" db:"position"` // 排名位置
	Page        int       `json:"page" db:"page"`
	RecordedAt  time.Time `json:"recorded_at" db:"recorded_at"`
}

// ═══════════════════════════════════════════
//  数据导出
// ═══════════════════════════════════════════

type ExportJob struct {
	ID          int64      `json:"id" db:"id"`
	TenantID    int64      `json:"tenant_id" db:"tenant_id"`
	UserID      int64      `json:"user_id" db:"user_id"`
	Name        string     `json:"name" db:"name"`
	Type        string     `json:"type" db:"type"` // csv, excel, json, api_push
	Query       string     `json:"query" db:"query"` // JSON: 查询条件
	Fields      string     `json:"fields" db:"fields"` // JSON: 导出字段列表
	TotalRows   int        `json:"total_rows" db:"total_rows"`
	FileURL     string     `json:"file_url" db:"file_url"`
	FileSize    int64      `json:"file_size" db:"file_size"`
	Status      string     `json:"status" db:"status"` // pending, processing, completed, failed
	ErrorMessage string    `json:"error_message" db:"error_message"`
	StartedAt   *time.Time `json:"started_at" db:"started_at"`
	FinishedAt  *time.Time `json:"finished_at" db:"finished_at"`
	ExpiresAt   *time.Time `json:"expires_at" db:"expires_at"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

// ═══════════════════════════════════════════
//  告警规则
// ═══════════════════════════════════════════

type AlertRule struct {
	ID          int64     `json:"id" db:"id"`
	TenantID    int64     `json:"tenant_id" db:"tenant_id"`
	Name        string    `json:"name" db:"name"`
	Type        string    `json:"type" db:"type"` // price_drop, price_up, new_product, stock_out, rank_change, review_negative
	Condition   string    `json:"condition" db:"condition"` // JSON: 触发条件
	Channels    string    `json:"channels" db:"channels"` // JSON: 告警渠道 email/webhook/wechat
	Enabled     bool      `json:"enabled" db:"enabled"`
	CreatedBy   int64     `json:"created_by" db:"created_by"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

type AlertEvent struct {
	ID         int64      `json:"id" db:"id"`
	TenantID   int64      `json:"tenant_id" db:"tenant_id"`
	RuleID     int64      `json:"rule_id" db:"rule_id"`
	RuleName   string     `json:"rule_name" db:"rule_name"`
	Type       string     `json:"type" db:"type"`
	ProductID  *int64     `json:"product_id" db:"product_id"`
	Title      string     `json:"title" db:"title"`
	Message    string     `json:"message" db:"message"`
	Severity   string     `json:"severity" db:"severity"` // info, warning, critical
	Status     string     `json:"status" db:"status"` // firing, acknowledged, resolved
	AckBy      *int64     `json:"ack_by" db:"ack_by"`
	AckAt      *time.Time `json:"ack_at" db:"ack_at"`
	FiredAt    time.Time  `json:"fired_at" db:"fired_at"`
	ResolvedAt *time.Time `json:"resolved_at" db:"resolved_at"`
}
