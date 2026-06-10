package modules

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	crawler "github.com/CodingFervor/ecommerce-data-platform/internal/crawler"
	"github.com/CodingFervor/ecommerce-data-platform/internal/database"
)

// buildURL constructs a search URL from base, path template, keyword and page.
func buildURL(baseURL, pathTemplate, keyword string, page int) string {
	encoded := url.QueryEscape(keyword)
	p := strings.ReplaceAll(pathTemplate, "{{keyword}}", encoded)
	p = strings.ReplaceAll(p, "{{page}}", fmt.Sprintf("%d", page))
	if strings.HasPrefix(baseURL, "http") {
		return baseURL + "/" + p
	}
	return "https://" + baseURL + "/" + p
}

// genericListParse fetches a URL and parses it using the platform-specific parser.
func genericListParse(ctx context.Context, p *ModuleParams, targetURL, platform, moduleID string) ([]*crawler.ParsedProduct, error) {
	engine := NewEngine(nil, 0, 10)
	req := &crawler.Request{
		URL:    targetURL,
		Method: "GET",
		Meta:   map[string]interface{}{"module": moduleID},
	}
	resp, err := engine.Fetch(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", targetURL, err)
	}

	parser := crawler.GetParser(platform)
	products, _, parseErr := parser.ParseList(resp.Body)
	if parseErr != nil {
		return nil, fmt.Errorf("parse %s: %w", targetURL, parseErr)
	}

	// Enrich with platform info
	for _, prod := range products {
		if prod.Platform == "" {
			prod.Platform = platform
		}
	}
	return products, nil
}

// saveProductFromModule saves a parsed product to the database.
func saveProductFromModule(p *ModuleParams, prod *crawler.ParsedProduct) (bool, error) {
	if database.DB == nil {
		return false, fmt.Errorf("database not connected")
	}
	images, _ := json.Marshal(prod.Images)
	attrs, _ := json.Marshal(prod.Attributes)
	tags, _ := json.Marshal(prod.Tags)

	var productID int64
	err := database.DB.QueryRow(`INSERT INTO products (tenant_id, task_id, source_id, platform, platform_id,
		title, subtitle, brand, category, url, main_image, images,
		description, price, original_price, currency, sales, rating, review_count,
		seller_name, seller_id, seller_url, shop_name, location, stock,
		attributes, tags, first_seen_at, last_seen_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,NOW(),NOW())
		ON CONFLICT (tenant_id, platform, platform_id) DO UPDATE SET
		title=EXCLUDED.title, price=EXCLUDED.price, original_price=EXCLUDED.original_price,
		sales=EXCLUDED.sales, rating=EXCLUDED.rating, review_count=EXCLUDED.review_count,
		last_seen_at=NOW(), updated_at=NOW()
		RETURNING id`,
		p.TenantID, p.TaskID, p.SourceID, prod.Platform, prod.PlatformID,
		prod.Title, prod.Subtitle, prod.Brand, prod.Category, prod.URL, prod.MainImage, images,
		prod.Description, prod.Price, prod.OriginalPrice, prod.Currency, prod.Sales, prod.Rating, prod.ReviewCount,
		prod.SellerName, prod.SellerID, prod.SellerURL, prod.ShopName, prod.Location, prod.Stock,
		attrs, tags,
	).Scan(&productID)
	if err != nil {
		// Ignore duplicate errors
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "conflict") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// GetDB returns the database connection.
func GetDB() *sql.DB { return database.DB }

// ModuleList returns a summary of all registered modules for API responses.
func ModuleList() []map[string]string {
	all := All()
	list := make([]map[string]string, 0, len(all))
	for _, m := range all {
		list = append(list, map[string]string{
			"id":          m.ID(),
			"name":        m.Name(),
			"category":    m.Category(),
			"description": m.Description(),
		})
	}
	return list
}
