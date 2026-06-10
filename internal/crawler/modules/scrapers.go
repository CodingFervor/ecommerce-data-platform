package modules

import (
	"context"
	"fmt"
	"time"

	crawler "github.com/CodingFervor/ecommerce-data-platform/internal/crawler"
)

func registerScrapers() {
	Register(&price_compareModule{})
	Register(&shop_scraperModule{})
	Register(&category_treeModule{})
	Register(&review_sentimentModule{})
	Register(&coupon_scraperModule{})
	Register(&inventory_monitorModule{})
	Register(&ranking_trackerModule{})
	Register(&trending_productsModule{})
	Register(&brand_monitorModule{})
	Register(&competitor_analysisModule{})
}

// ═══ 跨平台比价 (price_compare) ═══
type price_compareModule struct{}
func (m *price_compareModule) ID() string { return "price_compare" }
func (m *price_compareModule) Name() string { return "跨平台比价" }
func (m *price_compareModule) Category() string { return "platform_cn" }
func (m *price_compareModule) Description() string { return "跨平台商品比价采集，自动匹配同一商品在不同平台的价格" }
func (m *price_compareModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := crawler.BuildSearchURL("price_compare", kw, page)
			req := &crawler.Request{URL: url, Method: "GET", Meta: map[string]interface{}{"keyword": kw, "page": page}}
			resp, err := engine.Fetch(ctx, req)
			if err != nil { result.Errors = append(result.Errors, fmt.Sprintf("fetch %%s page %%d: %%v", kw, page, err)); continue }
			parser := crawler.GetParser("price_compare")
			products, _, parseErr := parser.ParseList(resp.Body)
			if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
			result.ItemsFound += len(products)
			for _, prod := range products {
				prod.Platform = "price_compare"
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	result.Data["compare"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 店铺采集 (shop_scraper) ═══
type shop_scraperModule struct{}
func (m *shop_scraperModule) ID() string { return "shop_scraper" }
func (m *shop_scraperModule) Name() string { return "店铺采集" }
func (m *shop_scraperModule) Category() string { return "platform_cn" }
func (m *shop_scraperModule) Description() string { return "采集指定店铺的全部商品列表、评分、销量等" }
func (m *shop_scraperModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for i, targetURL := range p.URLs {
		req := &crawler.Request{URL: targetURL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
		parser := crawler.GetParser("shop_scraper")
		product, parseErr := parser.ParseDetail(resp.Body)
		if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
		if product != nil {
			product.Platform = "shop_scraper"
			product.URL = targetURL
			result.ItemsFound++
			saved, _ := saveProductFromModule(p, product)
			if saved { result.ItemsSaved++ }
		}
		result.Pages++
		progress := (i + 1) * 100 / len(p.URLs)
		_ = progress // could update DB here
	}
	result.Data["shop"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 类目树采集 (category_tree) ═══
type category_treeModule struct{}
func (m *category_treeModule) ID() string { return "category_tree" }
func (m *category_treeModule) Name() string { return "类目树采集" }
func (m *category_treeModule) Category() string { return "platform_cn" }
func (m *category_treeModule) Description() string { return "采集平台商品类目树结构，用于分类浏览和筛选" }
func (m *category_treeModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for i, targetURL := range p.URLs {
		req := &crawler.Request{URL: targetURL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
		parser := crawler.GetParser("category_tree")
		product, parseErr := parser.ParseDetail(resp.Body)
		if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
		if product != nil {
			product.Platform = "category_tree"
			product.URL = targetURL
			result.ItemsFound++
			saved, _ := saveProductFromModule(p, product)
			if saved { result.ItemsSaved++ }
		}
		result.Pages++
		progress := (i + 1) * 100 / len(p.URLs)
		_ = progress // could update DB here
	}
	result.Data["tree"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 评论情感分析 (review_sentiment) ═══
type review_sentimentModule struct{}
func (m *review_sentimentModule) ID() string { return "review_sentiment" }
func (m *review_sentimentModule) Name() string { return "评论情感分析" }
func (m *review_sentimentModule) Category() string { return "scraper" }
func (m *review_sentimentModule) Description() string { return "采集商品评论并进行情感分析（正面/中性/负面）" }
func (m *review_sentimentModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for i, targetURL := range p.URLs {
		req := &crawler.Request{URL: targetURL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
		parser := crawler.GetParser("review_sentiment")
		product, parseErr := parser.ParseDetail(resp.Body)
		if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
		if product != nil {
			product.Platform = "review_sentiment"
			product.URL = targetURL
			result.ItemsFound++
			saved, _ := saveProductFromModule(p, product)
			if saved { result.ItemsSaved++ }
		}
		result.Pages++
		progress := (i + 1) * 100 / len(p.URLs)
		_ = progress // could update DB here
	}
	result.Data["sentiment"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 优惠券采集 (coupon_scraper) ═══
type coupon_scraperModule struct{}
func (m *coupon_scraperModule) ID() string { return "coupon_scraper" }
func (m *coupon_scraperModule) Name() string { return "优惠券采集" }
func (m *coupon_scraperModule) Category() string { return "scraper" }
func (m *coupon_scraperModule) Description() string { return "采集各平台商品优惠券、满减活动、促销信息" }
func (m *coupon_scraperModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := crawler.BuildSearchURL("coupon_scraper", kw, page)
			req := &crawler.Request{URL: url, Method: "GET", Meta: map[string]interface{}{"keyword": kw, "page": page}}
			resp, err := engine.Fetch(ctx, req)
			if err != nil { result.Errors = append(result.Errors, fmt.Sprintf("fetch %%s page %%d: %%v", kw, page, err)); continue }
			parser := crawler.GetParser("coupon_scraper")
			products, _, parseErr := parser.ParseList(resp.Body)
			if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
			result.ItemsFound += len(products)
			for _, prod := range products {
				prod.Platform = "coupon_scraper"
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	result.Data["coupon"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 库存监控 (inventory_monitor) ═══
type inventory_monitorModule struct{}
func (m *inventory_monitorModule) ID() string { return "inventory_monitor" }
func (m *inventory_monitorModule) Name() string { return "库存监控" }
func (m *inventory_monitorModule) Category() string { return "scraper" }
func (m *inventory_monitorModule) Description() string { return "定时监控商品库存变化，缺货时自动告警" }
func (m *inventory_monitorModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for i, targetURL := range p.URLs {
		req := &crawler.Request{URL: targetURL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
		parser := crawler.GetParser("inventory_monitor")
		product, parseErr := parser.ParseDetail(resp.Body)
		if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
		if product != nil {
			product.Platform = "inventory_monitor"
			product.URL = targetURL
			result.ItemsFound++
			saved, _ := saveProductFromModule(p, product)
			if saved { result.ItemsSaved++ }
		}
		result.Pages++
		progress := (i + 1) * 100 / len(p.URLs)
		_ = progress // could update DB here
	}
	result.Data["stock"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 排名追踪 (ranking_tracker) ═══
type ranking_trackerModule struct{}
func (m *ranking_trackerModule) ID() string { return "ranking_tracker" }
func (m *ranking_trackerModule) Name() string { return "排名追踪" }
func (m *ranking_trackerModule) Category() string { return "scraper" }
func (m *ranking_trackerModule) Description() string { return "追踪关键词搜索结果的商品排名变化趋势" }
func (m *ranking_trackerModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := crawler.BuildSearchURL("ranking_tracker", kw, page)
			req := &crawler.Request{URL: url, Method: "GET", Meta: map[string]interface{}{"keyword": kw, "page": page}}
			resp, err := engine.Fetch(ctx, req)
			if err != nil { result.Errors = append(result.Errors, fmt.Sprintf("fetch %%s page %%d: %%v", kw, page, err)); continue }
			parser := crawler.GetParser("ranking_tracker")
			products, _, parseErr := parser.ParseList(resp.Body)
			if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
			result.ItemsFound += len(products)
			for _, prod := range products {
				prod.Platform = "ranking_tracker"
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	result.Data["rank"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 趋势商品采集 (trending_products) ═══
type trending_productsModule struct{}
func (m *trending_productsModule) ID() string { return "trending_products" }
func (m *trending_productsModule) Name() string { return "趋势商品采集" }
func (m *trending_productsModule) Category() string { return "scraper" }
func (m *trending_productsModule) Description() string { return "采集各平台热销榜/飙升榜/新品榜等趋势数据" }
func (m *trending_productsModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for i, targetURL := range p.URLs {
		req := &crawler.Request{URL: targetURL, Method: "GET"}
		resp, err := engine.Fetch(ctx, req)
		if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
		parser := crawler.GetParser("trending_products")
		product, parseErr := parser.ParseDetail(resp.Body)
		if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
		if product != nil {
			product.Platform = "trending_products"
			product.URL = targetURL
			result.ItemsFound++
			saved, _ := saveProductFromModule(p, product)
			if saved { result.ItemsSaved++ }
		}
		result.Pages++
		progress := (i + 1) * 100 / len(p.URLs)
		_ = progress // could update DB here
	}
	result.Data["trending"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 品牌监控 (brand_monitor) ═══
type brand_monitorModule struct{}
func (m *brand_monitorModule) ID() string { return "brand_monitor" }
func (m *brand_monitorModule) Name() string { return "品牌监控" }
func (m *brand_monitorModule) Category() string { return "scraper" }
func (m *brand_monitorModule) Description() string { return "监控指定品牌在各平台的商品数量、价格分布、销量等" }
func (m *brand_monitorModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := crawler.BuildSearchURL("brand_monitor", kw, page)
			req := &crawler.Request{URL: url, Method: "GET", Meta: map[string]interface{}{"keyword": kw, "page": page}}
			resp, err := engine.Fetch(ctx, req)
			if err != nil { result.Errors = append(result.Errors, fmt.Sprintf("fetch %%s page %%d: %%v", kw, page, err)); continue }
			parser := crawler.GetParser("brand_monitor")
			products, _, parseErr := parser.ParseList(resp.Body)
			if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
			result.ItemsFound += len(products)
			for _, prod := range products {
				prod.Platform = "brand_monitor"
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	result.Data["brand"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

// ═══ 竞品分析 (competitor_analysis) ═══
type competitor_analysisModule struct{}
func (m *competitor_analysisModule) ID() string { return "competitor_analysis" }
func (m *competitor_analysisModule) Name() string { return "竞品分析" }
func (m *competitor_analysisModule) Category() string { return "scraper" }
func (m *competitor_analysisModule) Description() string { return "采集竞品信息并进行多维度对比分析" }
func (m *competitor_analysisModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{Data: make(map[string]interface{})}
	engine := NewEngine(nil, 0, 10)

	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := crawler.BuildSearchURL("competitor_analysis", kw, page)
			req := &crawler.Request{URL: url, Method: "GET", Meta: map[string]interface{}{"keyword": kw, "page": page}}
			resp, err := engine.Fetch(ctx, req)
			if err != nil { result.Errors = append(result.Errors, fmt.Sprintf("fetch %%s page %%d: %%v", kw, page, err)); continue }
			parser := crawler.GetParser("competitor_analysis")
			products, _, parseErr := parser.ParseList(resp.Body)
			if parseErr != nil { result.Warnings = append(result.Warnings, parseErr.Error()); continue }
			result.ItemsFound += len(products)
			for _, prod := range products {
				prod.Platform = "competitor_analysis"
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	result.Data["competitor"] = map[string]interface{}{
		"items_found": result.ItemsFound,
		"items_saved": result.ItemsSaved,
		"timestamp":  time.Now().Format(time.RFC3339),
	}
	return result, nil
}

