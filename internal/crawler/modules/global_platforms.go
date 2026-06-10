package modules

import "context"

func registerGlobalPlatforms() {
	Register(&amazon_usModule{})
	Register(&amazon_jpModule{})
	Register(&ebayModule{})
	Register(&aliexpressModule{})
	Register(&shopeeModule{})
	Register(&lazadaModule{})
	Register(&walmartModule{})
	Register(&etsyModule{})
	Register(&sheinModule{})
	Register(&temuModule{})
}

// ═══ Amazon US (amazon_us) ═══
type amazon_usModule struct{}
func (m *amazon_usModule) ID() string { return "amazon_us" }
func (m *amazon_usModule) Name() string { return "Amazon US" }
func (m *amazon_usModule) Category() string { return "platform_global" }
func (m *amazon_usModule) Description() string { return "Amazon US商品采集模块" }
func (m *amazon_usModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.amazon.com", "s?k={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "amazon", "amazon_us")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ Amazon日本 (amazon_jp) ═══
type amazon_jpModule struct{}
func (m *amazon_jpModule) ID() string { return "amazon_jp" }
func (m *amazon_jpModule) Name() string { return "Amazon日本" }
func (m *amazon_jpModule) Category() string { return "platform_global" }
func (m *amazon_jpModule) Description() string { return "Amazon日本商品采集模块" }
func (m *amazon_jpModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.amazon.co.jp", "s?k={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "amazon", "amazon_jp")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "JPY" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ eBay (ebay) ═══
type ebayModule struct{}
func (m *ebayModule) ID() string { return "ebay" }
func (m *ebayModule) Name() string { return "eBay" }
func (m *ebayModule) Category() string { return "platform_global" }
func (m *ebayModule) Description() string { return "eBay商品采集模块" }
func (m *ebayModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.ebay.com", "sch/i.html?_nkw={{keyword}}&_pgn={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "ebay", "ebay")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ 速卖通 (aliexpress) ═══
type aliexpressModule struct{}
func (m *aliexpressModule) ID() string { return "aliexpress" }
func (m *aliexpressModule) Name() string { return "速卖通" }
func (m *aliexpressModule) Category() string { return "platform_global" }
func (m *aliexpressModule) Description() string { return "速卖通商品采集模块" }
func (m *aliexpressModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.aliexpress.com", "w/wholesale-search.html?SearchText={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "aliexpress", "aliexpress")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ Shopee (shopee) ═══
type shopeeModule struct{}
func (m *shopeeModule) ID() string { return "shopee" }
func (m *shopeeModule) Name() string { return "Shopee" }
func (m *shopeeModule) Category() string { return "platform_global" }
func (m *shopeeModule) Description() string { return "Shopee商品采集模块" }
func (m *shopeeModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://shopee.com", "search?keyword={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "shopee", "shopee")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "CNY" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ Lazada (lazada) ═══
type lazadaModule struct{}
func (m *lazadaModule) ID() string { return "lazada" }
func (m *lazadaModule) Name() string { return "Lazada" }
func (m *lazadaModule) Category() string { return "platform_global" }
func (m *lazadaModule) Description() string { return "Lazada商品采集模块" }
func (m *lazadaModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.lazada.com", "catalog/?q={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "lazada", "lazada")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ Walmart (walmart) ═══
type walmartModule struct{}
func (m *walmartModule) ID() string { return "walmart" }
func (m *walmartModule) Name() string { return "Walmart" }
func (m *walmartModule) Category() string { return "platform_global" }
func (m *walmartModule) Description() string { return "Walmart商品采集模块" }
func (m *walmartModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.walmart.com", "search?q={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "walmart", "walmart")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ Etsy (etsy) ═══
type etsyModule struct{}
func (m *etsyModule) ID() string { return "etsy" }
func (m *etsyModule) Name() string { return "Etsy" }
func (m *etsyModule) Category() string { return "platform_global" }
func (m *etsyModule) Description() string { return "Etsy商品采集模块" }
func (m *etsyModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.etsy.com", "search?q={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "etsy", "etsy")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ SHEIN (shein) ═══
type sheinModule struct{}
func (m *sheinModule) ID() string { return "shein" }
func (m *sheinModule) Name() string { return "SHEIN" }
func (m *sheinModule) Category() string { return "platform_global" }
func (m *sheinModule) Description() string { return "SHEIN商品采集模块" }
func (m *sheinModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.shein.com", "pdsearch/{{keyword}}/?page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "shein", "shein")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

// ═══ Temu (temu) ═══
type temuModule struct{}
func (m *temuModule) ID() string { return "temu" }
func (m *temuModule) Name() string { return "Temu" }
func (m *temuModule) Category() string { return "platform_global" }
func (m *temuModule) Description() string { return "Temu商品采集模块" }
func (m *temuModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("https://www.temu.com", "search_result.html?search_key={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "temu", "temu")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
			// Set currency for all products
			for _, prod := range products { prod.Currency = "USD" }
			result.ItemsFound += len(products)
			for _, prod := range products {
				saved, _ := saveProductFromModule(p, prod)
				if saved { result.ItemsSaved++ }
			}
			result.Pages++
			if len(products) == 0 { break }
		}
	}
	return result, nil
}

