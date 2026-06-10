package crawler

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/CodingFervor/ecommerce-data-platform/internal/model"
)

// ParsedProduct holds extracted product data before storage.
type ParsedProduct struct {
	PlatformID    string
	Title         string
	Subtitle      string
	Brand         string
	Category      string
	CategoryPath  string
	URL           string
	MainImage     string
	Images        []string
	Description   string
	Price         float64
	OriginalPrice float64
	Currency      string
	Sales         int
	Rating        float64
	ReviewCount   int
	SellerName    string
	SellerID      string
	SellerURL     string
	ShopName      string
	Location      string
	Stock         int
	Attributes    map[string]string
	Tags          []string
}

// PlatformParser defines the interface for platform-specific parsing.
type PlatformParser interface {
	Platform() string
	ParseList(body []byte) ([]*ParsedProduct, string, error) // returns products + next page URL
	ParseDetail(body []byte) (*ParsedProduct, error)
	ParseReviews(body []byte) ([]*model.ProductReview, error)
}

// GetParser returns the parser for a given platform.
func GetParser(platform string) PlatformParser {
	switch strings.ToLower(platform) {
	case "jd":
		return &JDParser{}
	case "taobao", "tmall":
		return &TaobaoParser{}
	case "pdd":
		return &PDDParser{}
	case "amazon":
		return &AmazonParser{}
	case "shopee":
		return &ShopeeParser{}
	default:
		return &GenericParser{platformName: platform}
	}
}

// ═══════════════════════════════════════════
//  JD.com Parser
// ═══════════════════════════════════════════

type JDParser struct{}

func (p *JDParser) Platform() string { return "jd" }

func (p *JDParser) ParseList(body []byte) ([]*ParsedProduct, string, error) {
	html := string(body)
	var products []*ParsedProduct

	// Extract product items from JD search results
	itemRegex := regexp.MustCompile(`<li[^>]*data-sku="(\d+)"[^>]*>`)
	skuMatches := itemRegex.FindAllStringSubmatch(html, -1)

	titleRegex := regexp.MustCompile(`<em[^>]*class="[^"]*p-name[^"]*"[^>]*>([^<]+)`)
	priceRegex := regexp.MustCompile(`<i[^>]*class="[^"]*p-price[^"]*"[^>]*>[\s\S]*?<i>([^<]+)</i>`)
	imgRegex := regexp.MustCompile(`<img[^>]*width="220"[^>]*data-lazy-img="([^"]+)"`)

	titles := titleRegex.FindAllStringSubmatch(html, -1)
	prices := priceRegex.FindAllStringSubmatch(html, -1)
	imgs := imgRegex.FindAllStringSubmatch(html, -1)

	count := len(skuMatches)
	if count > len(titles) {
		count = len(titles)
	}

	for i := 0; i < count; i++ {
		skuID := skuMatches[i][1]
		price := parseFloat(prices, i)
		prod := &ParsedProduct{
			PlatformID: skuID,
			Title:      cleanHTML(titles[i][1]),
			Price:      price,
			Currency:   "CNY",
			URL:        "https://item.jd.com/" + skuID + ".html",
		}
		if i < len(imgs) {
			prod.MainImage = imgs[i][1]
			if !strings.HasPrefix(prod.MainImage, "http") {
				prod.MainImage = "https:" + prod.MainImage
			}
		}
		products = append(products, prod)
	}

	nextURL := ""
	if strings.Contains(html, `class="pn-next"`) {
		nextURL = "has_next_page"
	}

	return products, nextURL, nil
}

func (p *JDParser) ParseDetail(body []byte) (*ParsedProduct, error) {
	html := string(body)
	prod := &ParsedProduct{Platform: "jd", Currency: "CNY"}

	// Title
	if m := regexp.MustCompile(`<div[^>]*class="[^"]*sku-name[^"]*"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.Title = cleanHTML(m[1])
	}
	// Price
	if m := regexp.MustCompile(`<span[^>]*class="[^"]*price[^"]*"[^>]*>[\s\S]*?<i>([^<]+)</i>`).FindStringSubmatch(html); len(m) > 1 {
		prod.Price = parsePrice(m[1])
	}
	// Brand
	if m := regexp.MustCompile(`<li[^>]*data-brand="([^"]+)"`).FindStringSubmatch(html); len(m) > 1 {
		prod.Brand = m[1]
	}
	// Shop
	if m := regexp.MustCompile(`<a[^>]*class="[^"]*shopName[^"]*"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.ShopName = cleanHTML(m[1])
	}
	// Images
	imgRegex := regexp.MustCompile(`<img[^>]*id="[^"]*spec-img[^"]*"[^>]*src="([^"]+)"`)
	if m := imgRegex.FindStringSubmatch(html); len(m) > 1 {
		prod.MainImage = m[1]
		if !strings.HasPrefix(prod.MainImage, "http") {
			prod.MainImage = "https:" + prod.MainImage
		}
	}

	return prod, nil
}

func (p *JDParser) ParseReviews(body []byte) ([]*model.ProductReview, error) {
	// JD reviews are loaded via API, parse JSON
	var result struct {
		Comments []struct {
			Content   string `json:"content"`
			Nickname  string `json:"nickname"`
			Score     int    `json:"score"`
			Created   string `json:"created"`
		} `json:"comments"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		// Fallback: try HTML parsing
		return nil, nil
	}
	var reviews []*model.ProductReview
	for _, c := range result.Comments {
		sentiment := "neutral"
		if c.Score >= 4 {
			sentiment = "positive"
		} else if c.Score <= 2 {
			sentiment = "negative"
		}
		reviews = append(reviews, &model.ProductReview{
			Author:    c.Nickname,
			Rating:    float64(c.Score),
			Content:   c.Content,
			Sentiment: sentiment,
		})
	}
	return reviews, nil
}

// ═══════════════════════════════════════════
//  Taobao / Tmall Parser
// ═══════════════════════════════════════════

type TaobaoParser struct{}

func (p *TaobaoParser) Platform() string { return "taobao" }

func (p *TaobaoParser) ParseList(body []byte) ([]*ParsedProduct, string, error) {
	html := string(body)
	var products []*ParsedProduct

	// Try JSON first (Taobao search returns JSON in some cases)
	var jsonResult struct {
		Auctions []struct {
			RawTitle  string  `json:"raw_title"`
			ViewPrice string  `json:"view_price"`
			Nick      string  `json:"nick"`
			PicURL    string  `json:"pic_url"`
			DetailURL string  `json:"detail_url"`
			CommentURL string `json:"comment_url"`
			PriceWap  string  `json:"priceWap"`
			ItemID    string  `json:"nid"`
			ShopName  string  `json:"shop_name"`
		} `json:"auctions"`
	}
	if err := extractJSON(html, &jsonResult); err == nil && len(jsonResult.Auctions) > 0 {
		for _, a := range jsonResult.Auctions {
			prod := &ParsedProduct{
				PlatformID: a.ItemID,
				Title:      a.RawTitle,
				Price:      parsePrice(a.ViewPrice),
				Currency:   "CNY",
				SellerName: a.Nick,
				ShopName:   a.ShopName,
				URL:        a.DetailURL,
			}
			if a.PicURL != "" {
				prod.MainImage = a.PicURL
				if !strings.HasPrefix(prod.MainImage, "http") {
					prod.MainImage = "https:" + prod.MainImage
				}
			}
			products = append(products, prod)
		}
		return products, "", nil
	}

	// Fallback: HTML parsing
	itemRegex := regexp.MustCompile(`data-nid="(\d+)"`)
	titleRegex := regexp.MustCompile(`class="[^"]*title[^"]*"[^>]*>([^<]+)`)
	priceRegex := regexp.MustCompile(`class="[^"]*price[^"]*"[^>]*>([^<]+)`)

	skus := itemRegex.FindAllStringSubmatch(html, -1)
	titles := titleRegex.FindAllStringSubmatch(html, -1)
	prices := priceRegex.FindAllStringSubmatch(html, -1)

	count := len(skus)
	for i := 0; i < count && i < len(titles); i++ {
		prod := &ParsedProduct{
			PlatformID: skus[i][1],
			Title:      cleanHTML(titles[i][1]),
			Price:      parseFloat(prices, i),
			Currency:   "CNY",
			URL:        "https://item.taobao.com/item.htm?id=" + skus[i][1],
		}
		products = append(products, prod)
	}

	return products, "", nil
}

func (p *TaobaoParser) ParseDetail(body []byte) (*ParsedProduct, error) {
	html := string(body)
	prod := &ParsedProduct{Platform: "taobao", Currency: "CNY"}

	// Title
	if m := regexp.MustCompile(`<title[^>]*>([^<]+)</title>`).FindStringSubmatch(html); len(m) > 1 {
		prod.Title = cleanHTML(m[1])
	}
	// Try to extract JSON data
	var itemData struct {
		Item struct {
			Title   string  `json:"title"`
			Price   string  `json:"price"`
			PicURL  string  `json:"pic_url"`
			Nick    string  `json:"nick"`
			Desc    string  `json:"desc"`
		} `json:"item"`
	}
	if err := extractJSON(html, &itemData); err == nil {
		if itemData.Item.Title != "" {
			prod.Title = itemData.Item.Title
		}
		prod.Price = parsePrice(itemData.Item.Price)
		prod.MainImage = itemData.Item.PicURL
		prod.SellerName = itemData.Item.Nick
	}

	return prod, nil
}

func (p *TaobaoParser) ParseReviews(body []byte) ([]*model.ProductReview, error) {
	var result struct {
		Data struct {
			FeedList []struct {
				Content  string `json:"content"`
				UserName string `json:"userName"`
			} `json:"feedList"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, nil
	}
	var reviews []*model.ProductReview
	for _, f := range result.Data.FeedList {
		reviews = append(reviews, &model.ProductReview{
			Author:  f.UserName,
			Content: f.Content,
		})
	}
	return reviews, nil
}

// ═══════════════════════════════════════════
//  PDD Parser
// ═══════════════════════════════════════════

type PDDParser struct{}

func (p *PDDParser) Platform() string { return "pdd" }

func (p *PDDParser) ParseList(body []byte) ([]*ParsedProduct, string, error) {
	var result struct {
		Items []struct {
			GoodsName     string  `json:"goods_name"`
			MinGroupPrice float64 `json:"min_group_price,string"`
			ThumbURL      string  `json:"thumb_url"`
			GoodsID       int64   `json:"goods_id"`
			MallName      string  `json:"mall_name"`
			SalesTip      string  `json:"sales_tip"`
			Cnt           int     `json:"cnt"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, "", err
	}
	var products []*ParsedProduct
	for _, item := range result.Items {
		products = append(products, &ParsedProduct{
			PlatformID:    fmt.Sprintf("%d", item.GoodsID),
			Title:         item.GoodsName,
			Price:         item.MinGroupPrice / 100, // PDD prices in fen
			Currency:      "CNY",
			MainImage:     item.ThumbURL,
			SellerName:    item.MallName,
			ShopName:      item.MallName,
			URL:           fmt.Sprintf("https://mobile.yangkeduo.com/goods.html?goods_id=%d", item.GoodsID),
		})
	}
	return products, "", nil
}

func (p *PDDParser) ParseDetail(body []byte) (*ParsedProduct, error) {
	var result struct {
		Goods struct {
			GoodsName     string  `json:"goods_name"`
			MinGroupPrice float64 `json:"min_group_price,string"`
			ThumbURL      string  `json:"thumb_url"`
			GoodsID       int64   `json:"goods_id"`
			MallName      string  `json:"mall_name"`
			Country       string  `json:"country"`
		} `json:"goods"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return &ParsedProduct{Platform: "pdd", Currency: "CNY"}, nil
	}
	return &ParsedProduct{
		Platform:      "pdd",
		PlatformID:    fmt.Sprintf("%d", result.Goods.GoodsID),
		Title:         result.Goods.GoodsName,
		Price:         result.Goods.MinGroupPrice / 100,
		Currency:      "CNY",
		MainImage:     result.Goods.ThumbURL,
		SellerName:    result.Goods.MallName,
		ShopName:      result.Goods.MallName,
		Location:      result.Goods.Country,
		URL:           fmt.Sprintf("https://mobile.yangkeduo.com/goods.html?goods_id=%d", result.Goods.GoodsID),
	}, nil
}

func (p *PDDParser) ParseReviews(body []byte) ([]*model.ProductReview, error) {
	var result struct {
		Data struct {
			List []struct {
				Content string `json:"content"`
				Name    string `name:"name"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, nil
	}
	var reviews []*model.ProductReview
	for _, r := range result.Data.List {
		reviews = append(reviews, &model.ProductReview{Author: r.Name, Content: r.Content})
	}
	return reviews, nil
}

// ═══════════════════════════════════════════
//  Amazon Parser
// ═══════════════════════════════════════════

type AmazonParser struct{}

func (p *AmazonParser) Platform() string { return "amazon" }

func (p *AmazonParser) ParseList(body []byte) ([]*ParsedProduct, string, error) {
	html := string(body)
	var products []*ParsedProduct

	asinRegex := regexp.MustCompile(`data-asin="([A-Z0-9]{10})"`)
	titleRegex := regexp.MustCompile(`<h2[^>]*class="[^"]*a-size-mini[^"]*"[^>]*>[\s\S]*?<span[^>]*>([^<]+)`)
	priceRegex := regexp.MustCompile(`<span[^>]*class="[^"]*a-price[^"]*"[^>]*>[\s\S]*?<span[^>]*class="[^"]*a-offscreen[^"]*"[^>]*>([^<]+)`)
	imgRegex := regexp.MustCompile(`<img[^>]*class="[^"]*s-image[^"]*"[^>]*src="([^"]+)"`)

	asins := asinRegex.FindAllStringSubmatch(html, -1)
	titles := titleRegex.FindAllStringSubmatch(html, -1)
	prices := priceRegex.FindAllStringSubmatch(html, -1)
	imgs := imgRegex.FindAllStringSubmatch(html, -1)

	seen := make(map[string]bool)
	for i, asin := range asins {
		a := asin[1]
		if seen[a] || a == "" {
			continue
		}
		seen[a] = true
		prod := &ParsedProduct{
			PlatformID: a,
			URL:        "https://www.amazon.com/dp/" + a,
			Currency:   "USD",
		}
		if i < len(titles) {
			prod.Title = cleanHTML(titles[i][1])
		}
		if i < len(prices) {
			prod.Price = parsePrice(prices[i][1])
		}
		if i < len(imgs) {
			prod.MainImage = imgs[i][1]
		}
		products = append(products, prod)
	}

	nextURL := ""
	if strings.Contains(html, `class="s-pagination-next"`) {
		nextURL = "has_next_page"
	}

	return products, nextURL, nil
}

func (p *AmazonParser) ParseDetail(body []byte) (*ParsedProduct, error) {
	html := string(body)
	prod := &ParsedProduct{Platform: "amazon", Currency: "USD"}

	if m := regexp.MustCompile(`<span[^>]*id="productTitle"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.Title = strings.TrimSpace(m[1])
	}
	if m := regexp.MustCompile(`<span[^>]*class="[^"]*a-price-whole[^"]*"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.Price = parsePrice(m[1])
	}
	if m := regexp.MustCompile(`<span[^>]*class="[^"]*a-price-a11y[^"]*"[^>]*>[\s\S]*?<span[^>]*class="[^"]*a-offscreen[^"]*"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.Price = parsePrice(m[1])
	}
	if m := regexp.MustCompile(`<a[^>]*id="bylineInfo"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.Brand = cleanHTML(m[1])
	}
	if m := regexp.MustCompile(`<img[^>]*id="landingImage"[^>]*src="([^"]+)"`).FindStringSubmatch(html); len(m) > 1 {
		prod.MainImage = m[1]
	}
	if m := regexp.MustCompile(`<span[^>]*id="acrCustomerReviewText"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.ReviewCount = parseCount(m[1])
	}
	if m := regexp.MustCompile(`<span[^>]*class="[^"]*a-icon-alt[^"]*"[^>]*>([^<]+)`).FindStringSubmatch(html); len(m) > 1 {
		prod.Rating = parseRating(m[1])
	}

	return prod, nil
}

func (p *AmazonParser) ParseReviews(body []byte) ([]*model.ProductReview, error) {
	html := string(body)
	var reviews []*model.ProductReview

	contentRegex := regexp.MustCompile(`<span[^>]*data-hook="review-body"[^>]*>[\s\S]*?<span>([^<]+)`)
	authorRegex := regexp.MustCompile(`<span[^>]*class="a-profile-name"[^>]*>([^<]+)`)
	ratingRegex := regexp.MustCompile(`<i[^>]*data-hook="review-star-rating"[^>]*>[\s\S]*?<span[^>]*>([^<]+)`)

	contents := contentRegex.FindAllStringSubmatch(html, -1)
	authors := authorRegex.FindAllStringSubmatch(html, -1)
	ratings := ratingRegex.FindAllStringSubmatch(html, -1)

	for i, c := range contents {
		r := &model.ProductReview{Content: cleanHTML(c[1])}
		if i < len(authors) {
			r.Author = cleanHTML(authors[i][1])
		}
		if i < len(ratings) {
			r.Rating = parseRating(ratings[i][1])
		}
		r.Sentiment = "neutral"
		if r.Rating >= 4 {
			r.Sentiment = "positive"
		} else if r.Rating <= 2 {
			r.Sentiment = "negative"
		}
		r.IsPositive = r.Rating >= 4
		reviews = append(reviews, r)
	}
	return reviews, nil
}

// ═══════════════════════════════════════════
//  Shopee Parser
// ═══════════════════════════════════════════

type ShopeeParser struct{}

func (p *ShopeeParser) Platform() string { return "shopee" }

func (p *ShopeeParser) ParseList(body []byte) ([]*ParsedProduct, string, error) {
	var result struct {
		Items struct {
			Items []struct {
				ItemBasic struct {
					Name     string  `json:"name"`
					Price    float64 `json:"price"`
					PriceMax float64 `json:"price_max"`
					ItemID   int64   `json:"itemid"`
					ShopID   int64   `json:"shopid"`
					Image    string  `json:"image"`
					Catid    int64   `json:"catid"`
				} `json:"item_basic"`
			} `json:"items"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, "", err
	}
	var products []*ParsedProduct
	for _, item := range result.Items.Items {
		b := item.ItemBasic
		prod := &ParsedProduct{
			PlatformID:    fmt.Sprintf("%d.%d", b.ShopID, b.ItemID),
			Title:         b.Name,
			Price:         b.Price / 100000,
			Currency:      "CNY",
			URL:           fmt.Sprintf("https://shopee.com/product/%d/%d", b.ShopID, b.ItemID),
		}
		if b.Image != "" {
			prod.MainImage = "https://cf.shopee.com.my/file/" + b.Image
		}
		products = append(products, prod)
	}
	return products, "", nil
}

func (p *ShopeeParser) ParseDetail(body []byte) (*ParsedProduct, error) {
	var result struct {
		Data struct {
			Name     string  `json:"name"`
			Price    float64 `json:"price"`
			Image    string  `json:"image"`
			ItemID   int64   `json:"itemid"`
			ShopID   int64   `json:"shopid"`
			ShopName string  `json:"shop_name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return &ParsedProduct{Platform: "shopee"}, nil
	}
	return &ParsedProduct{
		Platform:   "shopee",
		PlatformID: fmt.Sprintf("%d.%d", result.Data.ShopID, result.Data.ItemID),
		Title:      result.Data.Name,
		Price:      result.Data.Price / 100000,
		ShopName:   result.Data.ShopName,
		URL:        fmt.Sprintf("https://shopee.com/product/%d/%d", result.Data.ShopID, result.Data.ItemID),
	}, nil
}

func (p *ShopeeParser) ParseReviews(body []byte) ([]*model.ProductReview, error) {
	var result struct {
		Data struct {
			Items []struct {
				Author   string `json:"author_username"`
				Content  string `json:"comment"`
				Rating   int    `json:"rating_star"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, nil
	}
	var reviews []*model.ProductReview
	for _, r := range result.Data.Items {
		reviews = append(reviews, &model.ProductReview{
			Author:    r.Author,
			Content:   r.Content,
			Rating:    float64(r.Rating),
			Sentiment: sentimentFromRating(r.Rating),
			IsPositive: r.Rating >= 4,
		})
	}
	return reviews, nil
}

// ═══════════════════════════════════════════
//  Generic Parser (for custom platforms)
// ═══════════════════════════════════════════

type GenericParser struct {
	platformName string
}

func (p *GenericParser) Platform() string { return p.platformName }

func (p *GenericParser) ParseList(body []byte) ([]*ParsedProduct, string, error) {
	html := string(body)
	var products []*ParsedProduct

	// Generic link extraction for product-like URLs
	linkRegex := regexp.MustCompile(`href="([^"]*(?:item|product|detail|goods)[^"]*)"`)
	titleRegex := regexp.MustCompile(`<h[23][^>]*>([^<]+)</h[23]>`)
	priceRegex := regexp.MustCompile(`[¥$￥€£]\s*(\d+[\.,]\d{2})`)

	links := linkRegex.FindAllStringSubmatch(html, -1)
	titles := titleRegex.FindAllStringSubmatch(html, -1)
	prices := priceRegex.FindAllStringSubmatch(html, -1)

	for i, link := range links {
		prod := &ParsedProduct{
			Platform: p.platformName,
			URL:      link[1],
		}
		if i < len(titles) {
			prod.Title = cleanHTML(titles[i][1])
		}
		if i < len(prices) {
			prod.Price = parsePrice(prices[i][1])
		}
		products = append(products, prod)
	}

	return products, "", nil
}

func (p *GenericParser) ParseDetail(body []byte) (*ParsedProduct, error) {
	html := string(body)
	prod := &ParsedProduct{Platform: p.platformName}

	if m := regexp.MustCompile(`<title[^>]*>([^<]+)</title>`).FindStringSubmatch(html); len(m) > 1 {
		prod.Title = cleanHTML(m[1])
	}
	if m := regexp.MustCompile(`<meta[^>]*property="og:image"[^>]*content="([^"]+)"`).FindStringSubmatch(html); len(m) > 1 {
		prod.MainImage = m[1]
	}
	return prod, nil
}

func (p *GenericParser) ParseReviews(body []byte) ([]*model.ProductReview, error) {
	return nil, nil
}

// ═══════════════════════════════════════════
//  Helper functions
// ═══════════════════════════════════════════

// extractJSON tries to find JSON data embedded in HTML.
func extractJSON(html string, v interface{}) error {
	// Try <script> tags with JSON
	re := regexp.MustCompile(`(?s)<script[^>]*>\s*(\{[\s\S]*?\})\s*</script>`)
	matches := re.FindAllStringSubmatch(html, -1)
	for _, m := range matches {
		if err := json.Unmarshal([]byte(m[1]), v); err == nil {
			return nil
		}
	}
	// Try window.__INITIAL_DATA__ = {...}
	re2 := regexp.MustCompile(`(?s)(?:window\.\w+\s*=\s*)(\{[\s\S]*?\})\s*;`)
	if m := re2.FindStringSubmatch(html); len(m) > 1 {
		if err := json.Unmarshal([]byte(m[1]), v); err == nil {
			return nil
		}
	}
	return fmt.Errorf("no embedded JSON found")
}

func cleanHTML(s string) string {
	s = strings.TrimSpace(s)
	s = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&#39;", "'")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	return strings.TrimSpace(s)
}

func parsePrice(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "¥", "")
	s = strings.ReplaceAll(s, "$", "")
	s = strings.ReplaceAll(s, "￥", "")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSpace(s)
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func parseFloat(matches [][]string, idx int) float64 {
	if idx < len(matches) {
		return parsePrice(matches[idx][1])
	}
	return 0
}

func parseCount(s string) int {
	s = regexp.MustCompile(`\d+`).FindString(s)
	n, _ := strconv.Atoi(s)
	return n
}

func parseRating(s string) float64 {
	s = regexp.MustCompile(`[\d.]+`).FindString(s)
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func sentimentFromRating(rating int) string {
	if rating >= 4 {
		return "positive"
	} else if rating <= 2 {
		return "negative"
	}
	return "neutral"
}
