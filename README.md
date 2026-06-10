# E-Commerce Data Platform

## English | [中文](#中文)

A multi-channel e-commerce data scraping, monitoring, and analytics platform built with Go, Gin, PostgreSQL, and Redis.

### Supported Platforms
- **China**: Taobao, Tmall, JD.com, Pinduoduo, 1688, Douyin, Kuaishou
- **Global**: Amazon, Shopee, Lazada, eBay, Etsy
- **Custom**: Any platform via configurable selectors

### Core Features
- **Multi-channel Crawling**: scrape product listings, details, prices, reviews, sellers across 10+ platforms
- **Task Scheduler**: cron-based scheduling with priority queue, batch operations
- **Price Monitoring**: real-time price tracking with history charts, change alerts
- **Proxy Pool**: HTTP/HTTPS/SOCKS5 proxy rotation with health checking
- **Keyword Rank Tracker**: track keyword search rankings across platforms
- **Data Export**: CSV, Excel, JSON export and API push
- **Alert Engine**: price drop/rise, new product, stock-out, rank change, negative review alerts
- **Analytics Dashboard**: platform comparison, price trends, sales analytics, seller intelligence
- **Multi-tenant**: full data isolation with quota management
- **Anti-detection**: configurable rate limiting, proxy rotation, request fingerprinting

### Architecture
```
cmd/api/           → Entry point with graceful shutdown
internal/
  config/          → YAML config loader
  middleware/      → JWT auth, RBAC, CORS
  database/        → PostgreSQL connection pool
  cache/           → Redis client wrapper
  repository/      → Generic CRUD + pagination
  service/         → Business logic layer
  model/           → 20+ data models
pkg/
  jwt/             → Token generation & validation
  response/        → Unified JSON responses
  logger/          → Structured JSON logging (slog)
  hash/            → bcrypt password hashing
  pagination/      → Pagination utilities
```

### Tech Stack
- Go 1.22 + Gin + PostgreSQL 16 + Redis 7
- Multi-tenant, RBAC, JWT auth
- Docker Compose for local development

### Quick Start
```bash
docker-compose up -d
go run cmd/api/main.go
```

### API Overview

| Method | Path | Description |
|--------|------|-------------|
| POST | /api/v1/auth/login | Login |
| GET | /api/v1/sources | List data sources (platforms) |
| POST | /api/v1/sources | Add data source |
| POST | /api/v1/sources/:id/test | Test source connectivity |
| GET | /api/v1/tasks | List crawl tasks |
| POST | /api/v1/tasks | Create crawl task |
| POST | /api/v1/tasks/:id/start | Start a task |
| POST | /api/v1/tasks/:id/pause | Pause a task |
| GET | /api/v1/products | List collected products |
| GET | /api/v1/products/:id/price-history | Price history chart data |
| POST | /api/v1/products/search | Full-text search |
| GET | /api/v1/proxies/groups | List proxy groups |
| POST | /api/v1/proxies/groups/:id/proxies/batch | Batch add proxies |
| GET | /api/v1/keywords | List tracked keywords |
| GET | /api/v1/keywords/rankings | Rankings overview |
| POST | /api/v1/exports | Create data export |
| GET | /api/v1/alerts/rules | List alert rules |
| GET | /api/v1/dashboard | Analytics dashboard |

---

<a id="中文"></a>
# 电商数据采集平台

基于 Go + Gin + PostgreSQL + Redis 构建的多渠道电商数据采集、监控与分析平台。

### 支持平台
- **国内**: 淘宝、天猫、京东、拼多多、1688、抖音、快手
- **跨境**: Amazon、Shopee、Lazada、eBay、Etsy
- **自定义**: 通过可配置选择器支持任意平台

### 核心功能
- **多渠道采集**: 跨 10+ 平台采集商品列表、详情、价格、评论、店铺数据
- **任务调度**: 基于 Cron 的定时调度，支持优先级队列和批量操作
- **价格监控**: 实时价格追踪、历史曲线、涨跌告警
- **代理池**: HTTP/HTTPS/SOCKS5 代理轮换 + 健康检测
- **关键词排名**: 跨平台关键词搜索排名追踪
- **数据导出**: CSV/Excel/JSON 导出 + API 推送
- **告警引擎**: 降价/涨价/新商品/缺货/排名变动/差评告警
- **分析仪表板**: 平台对比、价格趋势、销量分析、卖家情报
- **多租户**: 完整数据隔离 + 配额管理
- **反检测**: 可配置限速、代理轮换、请求指纹

### 技术栈
- Go 1.22 + Gin + PostgreSQL 16 + Redis 7
- 多租户、RBAC、JWT 认证
- Docker Compose 本地开发

### 快速开始
```bash
docker-compose up -d
go run cmd/api/main.go
```
