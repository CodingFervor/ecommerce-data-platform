-- E-Commerce Data Platform - Database Schema
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- ═══════════════════════════════════════════
--  租户 & 用户
-- ═══════════════════════════════════════════
CREATE TABLE tenants (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(200) NOT NULL,
    code VARCHAR(50) UNIQUE NOT NULL,
    plan VARCHAR(20) DEFAULT 'free',
    quota_tasks INT DEFAULT 100,
    quota_proxy INT DEFAULT 50,
    status VARCHAR(20) DEFAULT 'active',
    expires_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP + INTERVAL '365 days',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    username VARCHAR(50) NOT NULL,
    password VARCHAR(255) NOT NULL,
    name VARCHAR(100), email VARCHAR(100), phone VARCHAR(30),
    role VARCHAR(20) DEFAULT 'operator',
    status VARCHAR(20) DEFAULT 'active',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, username)
);

-- ═══════════════════════════════════════════
--  数据源 (电商平台渠道)
-- ═══════════════════════════════════════════
CREATE TABLE data_sources (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    name VARCHAR(200) NOT NULL,
    code VARCHAR(50) NOT NULL,
    platform VARCHAR(30) NOT NULL CHECK (platform IN ('taobao','tmall','jd','pdd','1688','douyin','kuaishou','xiaohongshu','suning','vip','amazon','ebay','aliexpress','shopee','lazada','walmart','etsy','shein','temu','custom')),
    type VARCHAR(20) NOT NULL CHECK (type IN ('api','web_scrape','rss','file_upload')),
    base_url TEXT,
    config JSONB,
    rate_limit INT DEFAULT 10,
    timeout INT DEFAULT 30,
    retry_count INT DEFAULT 3,
    status VARCHAR(20) DEFAULT 'active',
    last_sync_at TIMESTAMP,
    error_message TEXT,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, code)
);

-- ═══════════════════════════════════════════
--  采集任务
-- ═══════════════════════════════════════════
CREATE TABLE crawl_tasks (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    source_id BIGINT NOT NULL REFERENCES data_sources(id),
    name VARCHAR(200) NOT NULL,
    type VARCHAR(30) NOT NULL CHECK (type IN ('product_list','product_detail','price_monitor','review','seller','keyword_rank','category','shop','module')),
    keywords JSONB,
    category_id VARCHAR(100),
    urls JSONB,
    selectors JSONB,
    filters JSONB,
    priority INT DEFAULT 5 CHECK (priority BETWEEN 1 AND 10),
    schedule VARCHAR(100) DEFAULT 'once',
    proxy_group_id BIGINT,
    max_pages INT DEFAULT 100,
    max_items INT DEFAULT 10000,
    status VARCHAR(20) DEFAULT 'pending' CHECK (status IN ('pending','running','paused','completed','failed','cancelled')),
    progress INT DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    items_found INT DEFAULT 0,
    items_saved INT DEFAULT 0,
    error_message TEXT,
    started_at TIMESTAMP,
    finished_at TIMESTAMP,
    next_run_at TIMESTAMP,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_tasks_status ON crawl_tasks(status);
CREATE INDEX idx_tasks_tenant ON crawl_tasks(tenant_id);
CREATE INDEX idx_tasks_next_run ON crawl_tasks(next_run_at) WHERE status IN ('pending','running');

CREATE TABLE task_logs (
    id BIGSERIAL PRIMARY KEY,
    task_id BIGINT NOT NULL REFERENCES crawl_tasks(id) ON DELETE CASCADE,
    level VARCHAR(10) NOT NULL CHECK (level IN ('info','warn','error')),
    message TEXT NOT NULL,
    data JSONB,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_task_logs_task ON task_logs(task_id);
CREATE INDEX idx_task_logs_time ON task_logs(created_at);

-- ═══════════════════════════════════════════
--  商品数据
-- ═══════════════════════════════════════════
CREATE TABLE products (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    task_id BIGINT REFERENCES crawl_tasks(id),
    source_id BIGINT NOT NULL REFERENCES data_sources(id),
    platform VARCHAR(30) NOT NULL,
    platform_id VARCHAR(100) NOT NULL,
    title TEXT NOT NULL,
    subtitle TEXT,
    brand VARCHAR(200),
    category VARCHAR(200),
    category_path TEXT,
    url TEXT,
    mobile_url TEXT,
    main_image TEXT,
    images JSONB,
    description TEXT,
    price DECIMAL(12,2),
    original_price DECIMAL(12,2),
    currency VARCHAR(10) DEFAULT 'CNY',
    sales INT DEFAULT 0,
    rating DECIMAL(3,2),
    review_count INT DEFAULT 0,
    seller_name VARCHAR(200),
    seller_id VARCHAR(100),
    seller_url TEXT,
    shop_name VARCHAR(200),
    location VARCHAR(200),
    stock INT DEFAULT 0,
    skus JSONB,
    attributes JSONB,
    tags JSONB,
    status VARCHAR(20) DEFAULT 'active',
    first_seen_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, platform, platform_id)
);
CREATE INDEX idx_products_platform ON products(platform);
CREATE INDEX idx_products_seller ON products(seller_id);
CREATE INDEX idx_products_price ON products(price);
CREATE INDEX idx_products_sales ON products(sales DESC);
CREATE INDEX idx_products_last_seen ON products(last_seen_at);
CREATE INDEX idx_products_title_gin ON products USING gin(to_tsvector('simple', title));

CREATE TABLE price_history (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    price DECIMAL(12,2) NOT NULL,
    old_price DECIMAL(12,2),
    change_amount DECIMAL(12,2),
    change_pct DECIMAL(6,2),
    currency VARCHAR(10) DEFAULT 'CNY',
    recorded_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_price_history_product ON price_history(product_id);
CREATE INDEX idx_price_history_time ON price_history(recorded_at);

CREATE TABLE product_reviews (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    platform_id VARCHAR(100),
    author VARCHAR(200),
    rating DECIMAL(3,2),
    content TEXT,
    images JSONB,
    sku_name VARCHAR(200),
    is_positive BOOLEAN,
    sentiment VARCHAR(10) CHECK (sentiment IN ('positive','neutral','negative')),
    review_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_reviews_product ON product_reviews(product_id);

-- ═══════════════════════════════════════════
--  代理池
-- ═══════════════════════════════════════════
CREATE TABLE proxy_groups (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    name VARCHAR(200) NOT NULL,
    type VARCHAR(10) DEFAULT 'http' CHECK (type IN ('http','https','socks5')),
    rotate_mode VARCHAR(20) DEFAULT 'round_robin' CHECK (rotate_mode IN ('round_robin','random','least_conn')),
    enabled BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE proxies (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES proxy_groups(id) ON DELETE CASCADE,
    host VARCHAR(100) NOT NULL,
    port INT NOT NULL,
    username VARCHAR(100),
    password VARCHAR(200),
    type VARCHAR(10) DEFAULT 'http',
    region VARCHAR(50),
    isp VARCHAR(100),
    speed INT DEFAULT 0,
    success_rate DECIMAL(5,2) DEFAULT 100.00,
    fail_count INT DEFAULT 0,
    total_count INT DEFAULT 0,
    status VARCHAR(20) DEFAULT 'active' CHECK (status IN ('active','disabled','checking')),
    last_check_at TIMESTAMP,
    last_used_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(group_id, host, port)
);
CREATE INDEX idx_proxies_status ON proxies(status);

-- ═══════════════════════════════════════════
--  关键词 & 排名
-- ═══════════════════════════════════════════
CREATE TABLE keywords (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    source_id BIGINT REFERENCES data_sources(id),
    keyword VARCHAR(500) NOT NULL,
    platform VARCHAR(30),
    category VARCHAR(200),
    search_volume INT DEFAULT 0,
    competition DECIMAL(3,2) DEFAULT 0,
    status VARCHAR(20) DEFAULT 'active',
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_keywords_tenant ON keywords(tenant_id);

CREATE TABLE keyword_ranks (
    id BIGSERIAL PRIMARY KEY,
    keyword_id BIGINT NOT NULL REFERENCES keywords(id) ON DELETE CASCADE,
    product_id BIGINT REFERENCES products(id),
    platform VARCHAR(30),
    position INT NOT NULL,
    page INT,
    recorded_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_ranks_keyword ON keyword_ranks(keyword_id);
CREATE INDEX idx_ranks_time ON keyword_ranks(recorded_at);

-- ═══════════════════════════════════════════
--  数据导出
-- ═══════════════════════════════════════════
CREATE TABLE export_jobs (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    user_id BIGINT NOT NULL REFERENCES users(id),
    name VARCHAR(200) NOT NULL,
    type VARCHAR(10) NOT NULL CHECK (type IN ('csv','excel','json','api_push')),
    query JSONB,
    fields JSONB,
    total_rows INT DEFAULT 0,
    file_url TEXT,
    file_size BIGINT DEFAULT 0,
    status VARCHAR(20) DEFAULT 'pending' CHECK (status IN ('pending','processing','completed','failed')),
    error_message TEXT,
    started_at TIMESTAMP,
    finished_at TIMESTAMP,
    expires_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_exports_tenant ON export_jobs(tenant_id);

-- ═══════════════════════════════════════════
--  告警
-- ═══════════════════════════════════════════
CREATE TABLE alert_rules (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    name VARCHAR(200) NOT NULL,
    type VARCHAR(30) NOT NULL CHECK (type IN ('price_drop','price_up','new_product','stock_out','rank_change','review_negative')),
    condition JSONB NOT NULL,
    channels JSONB,
    enabled BOOLEAN DEFAULT TRUE,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE alert_events (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    rule_id BIGINT NOT NULL REFERENCES alert_rules(id),
    rule_name VARCHAR(200),
    type VARCHAR(30) NOT NULL,
    product_id BIGINT REFERENCES products(id),
    title VARCHAR(500) NOT NULL,
    message TEXT,
    severity VARCHAR(10) DEFAULT 'info' CHECK (severity IN ('info','warning','critical')),
    status VARCHAR(20) DEFAULT 'firing' CHECK (status IN ('firing','acknowledged','resolved')),
    ack_by BIGINT,
    ack_at TIMESTAMP,
    fired_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    resolved_at TIMESTAMP
);
CREATE INDEX idx_alert_events_status ON alert_events(status);
CREATE INDEX idx_alert_events_fired ON alert_events(fired_at);

-- ═══════════════════════════════════════════
--  模块执行记录
-- ═══════════════════════════════════════════
CREATE TABLE module_executions (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    module_id VARCHAR(50) NOT NULL,
    task_id BIGINT REFERENCES crawl_tasks(id),
    keywords JSONB,
    urls JSONB,
    max_pages INT DEFAULT 5,
    max_items INT DEFAULT 100,
    items_found INT DEFAULT 0,
    items_saved INT DEFAULT 0,
    pages INT DEFAULT 0,
    errors JSONB,
    warnings JSONB,
    result_data JSONB,
    duration_ms INT DEFAULT 0,
    status VARCHAR(20) DEFAULT 'running' CHECK (status IN ('running','completed','failed')),
    started_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    finished_at TIMESTAMP
);
CREATE INDEX idx_module_exec_module ON module_executions(module_id);
CREATE INDEX idx_module_exec_tenant ON module_executions(tenant_id);
CREATE INDEX idx_module_exec_time ON module_executions(started_at);

-- ═══════════════════════════════════════════
--  反检测配置 & 域名规则
-- ═══════════════════════════════════════════
CREATE TABLE antidetect_config (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    mode VARCHAR(20) DEFAULT 'normal' CHECK (mode IN ('stealth','normal','fast')),
    requests_per_hour INT DEFAULT 200,
    jitter_percent INT DEFAULT 30,
    max_session_age_minutes INT DEFAULT 30,
    max_session_requests INT DEFAULT 80,
    captcha_cooldown_minutes INT DEFAULT 5,
    enable_tls_fingerprint BOOLEAN DEFAULT TRUE,
    enable_http2 BOOLEAN DEFAULT TRUE,
    enable_session_rotation BOOLEAN DEFAULT TRUE,
    enable_behavior_sim BOOLEAN DEFAULT TRUE,
    enable_captcha_detect BOOLEAN DEFAULT TRUE,
    enable_referer_chain BOOLEAN DEFAULT TRUE,
    enable_cookie_seeding BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id)
);

CREATE TABLE antidetect_domain_rules (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    domain VARCHAR(200) NOT NULL,
    requests_per_hour INT DEFAULT 100,
    min_delay_ms INT DEFAULT 3000,
    max_delay_ms INT DEFAULT 10000,
    captcha_cooldown_ms INT DEFAULT 600000,
    max_requests_per_session INT DEFAULT 30,
    required_headers JSONB,
    forbidden_headers JSONB,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, domain)
);
CREATE INDEX idx_antidetect_rules_tenant ON antidetect_domain_rules(tenant_id);

CREATE TABLE antidetect_events (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    event_type VARCHAR(30) NOT NULL,
    domain VARCHAR(200),
    url TEXT,
    captcha_type VARCHAR(30),
    confidence DECIMAL(3,2),
    action_taken VARCHAR(30),
    profile_used VARCHAR(50),
    proxy_used VARCHAR(200),
    session_id VARCHAR(100),
    details JSONB,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_antidetect_events_type ON antidetect_events(event_type);
CREATE INDEX idx_antidetect_events_time ON antidetect_events(created_at);
CREATE INDEX idx_antidetect_events_tenant ON antidetect_events(tenant_id);
