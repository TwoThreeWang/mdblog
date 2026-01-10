package pkg

import (
	"bytes"
	"fmt"
	"html"
	"sort"
	"strings"
	"text/template"
	"time"
)

const rssTemplate = `<?xml version="1.0" encoding="UTF-8" ?>
<rss version="2.0">
<channel>
  <title>{{.SiteTitle}}</title>
  <link>{{.BaseURL}}</link>
  <description>{{.SiteDesc}}</description>
  <lastBuildDate>{{.LastBuildDate}}</lastBuildDate>
  <generator>mdblog</generator>
  {{range .Items}}
  <item>
    <title>{{.Title}}</title>
    <link>{{.Link}}</link>
    <description><![CDATA[{{.Description}}]]></description>
    <pubDate>{{.PubDate}}</pubDate>
    <guid>{{.Link}}</guid>
  </item>
  {{end}}
</channel>
</rss>`

const sitemapTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url>
    <loc>{{.BaseURL}}</loc>
    <changefreq>daily</changefreq>
    <priority>1.0</priority>
  </url>
  {{range .Items}}
  <url>
    <loc>{{.Link}}</loc>
    <lastmod>{{.LastMod}}</lastmod>
    <changefreq>weekly</changefreq>
    <priority>0.8</priority>
  </url>
  {{end}}
</urlset>`

const sitemapIndexTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  {{range .}}
  <sitemap>
    <loc>{{.}}</loc>
  </sitemap>
  {{end}}
</sitemapindex>`

type RSSData struct {
	SiteTitle     string
	BaseURL       string
	SiteDesc      string
	LastBuildDate string
	Items         []RSSItem
}

type RSSItem struct {
	Title       string
	Link        string
	Description string
	PubDate     string
}

type SitemapData struct {
	BaseURL string
	Items   []SitemapItem
}

type SitemapItem struct {
	Link    string
	LastMod string
}

func GenerateRSS(posts []*Post, baseURL string) (string, error) {
	baseURL = strings.TrimSuffix(baseURL, "/")

	data := RSSData{
		SiteTitle:     html.EscapeString(AppConfig.Site.Title),
		BaseURL:       baseURL,
		SiteDesc:      html.EscapeString(AppConfig.Site.Description),
		LastBuildDate: time.Now().Format(time.RFC1123Z),
	}

	// 复制并按时间倒序排列文章
	sortedPosts := make([]*Post, len(posts))
	copy(sortedPosts, posts)
	sort.Slice(sortedPosts, func(i, j int) bool {
		return sortedPosts[i].Date.After(sortedPosts[j].Date)
	})

	// 只取前 20 篇
	limit := 20
	if len(sortedPosts) < limit {
		limit = len(sortedPosts)
	}
	recentPosts := sortedPosts[:limit]

	for _, p := range recentPosts {
		link := fmt.Sprintf("%s/%s/%s.html", baseURL, p.Category, p.Slug)
		// Try to use summary first, then truncated content
		desc := p.Summary
		if desc == "" {
			if len(p.Content) > 200 {
				desc = p.Content[:200] + "..."
			} else {
				desc = p.Content
			}
		}

		data.Items = append(data.Items, RSSItem{
			Title:       html.EscapeString(p.Title),
			Link:        link,
			Description: desc, // 描述已经由 CDATA 包装，不需要转义
			PubDate:     p.Date.Format(time.RFC1123Z),
		})
	}

	t, err := template.New("rss").Parse(rssTemplate)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func GenerateSitemap(posts []*Post, baseURL string) (map[string]string, error) {
	baseURL = strings.TrimSuffix(baseURL, "/")
	results := make(map[string]string)

	// 按分类分组文章
	categoryPosts := make(map[string][]*Post)
	for _, p := range posts {
		categoryPosts[p.Category] = append(categoryPosts[p.Category], p)
	}

	indexLinks := []string{}

	// 为每个分类生成单独的 sitemap
	for cat, catPosts := range categoryPosts {
		// 复制并按日期倒序排列
		sortedPosts := make([]*Post, len(catPosts))
		copy(sortedPosts, catPosts)
		sort.Slice(sortedPosts, func(i, j int) bool {
			return sortedPosts[i].Date.After(sortedPosts[j].Date)
		})

		data := SitemapData{
			BaseURL: baseURL,
		}

		for _, p := range sortedPosts {
			link := fmt.Sprintf("%s/%s/%s.html", baseURL, p.Category, p.Slug)
			data.Items = append(data.Items, SitemapItem{
				Link:    link,
				LastMod: p.Date.Format("2006-01-02"),
			})
		}

		t, err := template.New("sitemap-" + cat).Parse(sitemapTemplate)
		if err != nil {
			return nil, err
		}

		var buf bytes.Buffer
		if err := t.Execute(&buf, data); err != nil {
			return nil, err
		}

		fileName := fmt.Sprintf("sitemap-%s.xml", cat)
		results[fileName] = buf.String()
		indexLinks = append(indexLinks, fmt.Sprintf("%s/%s", baseURL, fileName))
	}

	// 为其他页面（首页、搜索、静态页面等）生成单独的 sitemap
	pagesData := SitemapData{
		BaseURL: baseURL,
	}
	nowStr := time.Now().Format("2006-01-02")

	// 首页和通用页面
	pagesData.Items = append(pagesData.Items, SitemapItem{Link: baseURL + "/", LastMod: nowStr})
	pagesData.Items = append(pagesData.Items, SitemapItem{Link: baseURL + "/categories", LastMod: nowStr})
	pagesData.Items = append(pagesData.Items, SitemapItem{Link: baseURL + "/search", LastMod: nowStr})

	// 静态页面
	pages, _ := ListPages()
	for _, p := range pages {
		pagesData.Items = append(pagesData.Items, SitemapItem{
			Link:    fmt.Sprintf("%s/p/%s", baseURL, p.Slug),
			LastMod: p.Date.Format("2006-01-02"),
		})
	}

	tPages, err := template.New("sitemap-pages").Parse(sitemapTemplate)
	if err == nil {
		var buf bytes.Buffer
		if err := tPages.Execute(&buf, pagesData); err == nil {
			results["sitemap-pages.xml"] = buf.String()
			indexLinks = append(indexLinks, fmt.Sprintf("%s/sitemap-pages.xml", baseURL))
		}
	}

	// 对索引链接排序，保证输出稳定
	sort.Strings(indexLinks)

	// 生成主索引 sitemap.xml
	t, err := template.New("sitemap-index").Parse(sitemapIndexTemplate)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, indexLinks); err != nil {
		return nil, err
	}
	results["sitemap.xml"] = buf.String()

	return results, nil
}
