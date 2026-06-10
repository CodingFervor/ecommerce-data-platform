package modules

import "context"

func registerChinaPlatforms() {
	Register(&taobaoModule{})
	Register(&tmallModule{})
	Register(&jdModule{})
	Register(&pddModule{})
	Register(&alibaba1688Module{})
	Register(&douyinModule{})
	Register(&kuaishouModule{})
	Register(&xiaohongshuModule{})
	Register(&suningModule{})
	Register(&vipModule{})
}

// ═══ 淘宝 (taobao) ═══
type taobaoModule struct{}
func (m *taobaoModule) ID() string { return "taobao" }
func (m *taobaoModule) Name() string { return "淘宝" }
func (m *taobaoModule) Category() string { return "platform_cn" }
func (m *taobaoModule) Description() string { return "淘宝商品采集模块" }
func (m *taobaoModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("s.taobao.com", "search?q={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "taobao", "taobao")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 天猫 (tmall) ═══
type tmallModule struct{}
func (m *tmallModule) ID() string { return "tmall" }
func (m *tmallModule) Name() string { return "天猫" }
func (m *tmallModule) Category() string { return "platform_cn" }
func (m *tmallModule) Description() string { return "天猫商品采集模块" }
func (m *tmallModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("list.tmall.com", "search.htm?q={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "tmall", "tmall")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 京东 (jd) ═══
type jdModule struct{}
func (m *jdModule) ID() string { return "jd" }
func (m *jdModule) Name() string { return "京东" }
func (m *jdModule) Category() string { return "platform_cn" }
func (m *jdModule) Description() string { return "京东商品采集模块" }
func (m *jdModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("search.jd.com", "Search?keyword={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "jd", "jd")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 拼多多 (pdd) ═══
type pddModule struct{}
func (m *pddModule) ID() string { return "pdd" }
func (m *pddModule) Name() string { return "拼多多" }
func (m *pddModule) Category() string { return "platform_cn" }
func (m *pddModule) Description() string { return "拼多多商品采集模块" }
func (m *pddModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("mobile.yangkeduo.com", "proxy/api/search?q={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "pdd", "pdd")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 1688批发 (alibaba1688) ═══
type alibaba1688Module struct{}
func (m *alibaba1688Module) ID() string { return "alibaba1688" }
func (m *alibaba1688Module) Name() string { return "1688批发" }
func (m *alibaba1688Module) Category() string { return "platform_cn" }
func (m *alibaba1688Module) Description() string { return "1688批发商品采集模块" }
func (m *alibaba1688Module) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("s.1688.com", "selloffer/offer_search.htm?keywords={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "1688", "alibaba1688")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 抖音电商 (douyin) ═══
type douyinModule struct{}
func (m *douyinModule) ID() string { return "douyin" }
func (m *douyinModule) Name() string { return "抖音电商" }
func (m *douyinModule) Category() string { return "platform_cn" }
func (m *douyinModule) Description() string { return "抖音电商商品采集模块" }
func (m *douyinModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("fxg.jinritemai.com", "api/search?keyword={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "douyin", "douyin")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 快手电商 (kuaishou) ═══
type kuaishouModule struct{}
func (m *kuaishouModule) ID() string { return "kuaishou" }
func (m *kuaishouModule) Name() string { return "快手电商" }
func (m *kuaishouModule) Category() string { return "platform_cn" }
func (m *kuaishouModule) Description() string { return "快手电商商品采集模块" }
func (m *kuaishouModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("buyin.kuaishou.com", "api/search?keyword={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "kuaishou", "kuaishou")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 小红书 (xiaohongshu) ═══
type xiaohongshuModule struct{}
func (m *xiaohongshuModule) ID() string { return "xiaohongshu" }
func (m *xiaohongshuModule) Name() string { return "小红书" }
func (m *xiaohongshuModule) Category() string { return "platform_cn" }
func (m *xiaohongshuModule) Description() string { return "小红书商品采集模块" }
func (m *xiaohongshuModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("www.xiaohongshu.com", "search_result?keyword={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "xiaohongshu", "xiaohongshu")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 苏宁 (suning) ═══
type suningModule struct{}
func (m *suningModule) ID() string { return "suning" }
func (m *suningModule) Name() string { return "苏宁" }
func (m *suningModule) Category() string { return "platform_cn" }
func (m *suningModule) Description() string { return "苏宁商品采集模块" }
func (m *suningModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("search.suning.com", "{{keyword}}/&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "suning", "suning")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

// ═══ 唯品会 (vip) ═══
type vipModule struct{}
func (m *vipModule) ID() string { return "vip" }
func (m *vipModule) Name() string { return "唯品会" }
func (m *vipModule) Category() string { return "platform_cn" }
func (m *vipModule) Description() string { return "唯品会商品采集模块" }
func (m *vipModule) Execute(ctx context.Context, p *ModuleParams) (*ModuleResult, error) {
	result := &ModuleResult{}
	for _, kw := range p.Keywords {
		for page := 1; page <= p.MaxPages; page++ {
			url := buildURL("category.vip.com", "search?keyword={{keyword}}&page={{page}}", kw, page)
			products, err := genericListParse(ctx, p, url, "vip", "vip")
			if err != nil { result.Errors = append(result.Errors, err.Error()); continue }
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

