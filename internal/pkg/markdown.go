package pkg

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	meta "github.com/yuin/goldmark-meta"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

type Post struct {
	Title       string
	Slug        string
	Date        time.Time
	Tags        []string
	Category    string
	Content     string
	Summary     string
	FilePath    string
	CoverImage  string
	WordCount   int
	ReadingTime int
	Keywords    []string
	Description string
}

var mdProcessor goldmark.Markdown

func InitMarkdown() {
	mdProcessor = goldmark.New(
		goldmark.WithExtensions(
			meta.Meta,
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(),
			renderer.WithNodeRenderers(
				util.Prioritized(NewCustomRenderer(), 100),
			),
		),
	)
}

type CustomRenderer struct {
	html.Config
}

func NewCustomRenderer() renderer.NodeRenderer {
	return &CustomRenderer{
		Config: html.NewConfig(),
	}
}

func (r *CustomRenderer) Render(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	switch n := node.(type) {
	case *ast.Link:
		if entering {
			_, _ = w.WriteString("<a href=\"")
			_, _ = w.Write(util.EscapeHTML(n.Destination))
			_, _ = w.WriteString("\"")
			if n.Title != nil {
				_, _ = w.WriteString(" title=\"")
				_, _ = w.Write(util.EscapeHTML(n.Title))
				_, _ = w.WriteString("\"")
			}
			// 注入自定义属性
			_, _ = w.WriteString(" target=\"_blank\" rel=\"noopener nofollow\">")
		} else {
			_, _ = w.WriteString("</a>")
		}
	case *ast.Image:
		if !entering {
			return ast.WalkContinue, nil
		}
		_, _ = w.WriteString("<img src=\"")
		_, _ = w.Write(util.EscapeHTML(n.Destination))
		_, _ = w.WriteString("\" alt=\"")
		r.renderTexts(w, source, n)
		_, _ = w.WriteString("\"")
		if n.Title != nil {
			_, _ = w.WriteString(" title=\"")
			_, _ = w.Write(util.EscapeHTML(n.Title))
			_, _ = w.WriteString("\"")
		}
		// 注入自定义属性
		_, _ = w.WriteString(" referrerpolicy=\"no-referrer\" onerror=\"this.src='/static/default_cover.svg';this.onerror=null;\">")
		return ast.WalkSkipChildren, nil
	}
	return ast.WalkContinue, nil
}

func (r *CustomRenderer) renderTexts(w util.BufWriter, source []byte, n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if c.Kind() == ast.KindText {
			t := c.(*ast.Text)
			_, _ = w.Write(util.EscapeHTML(t.Segment.Value(source)))
		} else {
			r.renderTexts(w, source, c)
		}
	}
}

func (r *CustomRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindLink, r.Render)
	reg.Register(ast.KindImage, r.Render)
}

func (r *CustomRenderer) AddOptions(...renderer.Option) {}

// ParseMarkdownMeta 只解析 frontmatter 元数据，不解析正文内容
// 用于启动时快速加载文章列表，Content 按需延迟加载
func ParseMarkdownMeta(path string) (*Post, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// 只解析 frontmatter，不渲染 Markdown
	var buf bytes.Buffer
	context := parser.NewContext()
	// 仍需调用 Convert 来解析 frontmatter，但我们丢弃渲染结果
	if err := mdProcessor.Convert(content, &buf, parser.WithContext(context)); err != nil {
		return nil, err
	}

	metaData := meta.Get(context)

	post := &Post{
		FilePath: path,
		Content:  "", // 内容延迟加载
	}

	// 从原始 Markdown 估算字数（比渲染 HTML 更快）
	// 简单统计非空白字符
	plainContent := string(content)
	// 移除 frontmatter
	if idx := strings.Index(plainContent, "---"); idx >= 0 {
		if endIdx := strings.Index(plainContent[idx+3:], "---"); endIdx >= 0 {
			plainContent = plainContent[idx+3+endIdx+3:]
		}
	}
	runes := []rune(strings.TrimSpace(plainContent))
	post.WordCount = len(runes)
	post.ReadingTime = post.WordCount / 400
	if post.ReadingTime < 1 {
		post.ReadingTime = 1
	}

	// 生成摘要：从原始 Markdown 提取（比渲染 HTML 更快）
	plainRunes := []rune(strings.TrimSpace(plainContent))
	if len(plainRunes) > 200 {
		post.Summary = string(plainRunes[:200]) + "..."
	} else {
		post.Summary = string(plainRunes)
	}

	// 解析标题
	if title, ok := metaData["title"].(string); ok {
		post.Title = title
	} else {
		post.Title = filepath.Base(path)
	}

	// 解析日期
	if dateStr, ok := metaData["date"].(string); ok {
		t, err := time.Parse("2006-01-02 15:04:05", dateStr)
		if err != nil {
			t, _ = time.Parse("2006-01-02", dateStr)
		}
		post.Date = t
	}

	// 解析标签
	if tags, ok := metaData["tags"].([]interface{}); ok {
		for _, t := range tags {
			if ts, ok := t.(string); ok {
				post.Tags = append(post.Tags, ts)
			}
		}
	}

	// 解析 Keywords
	if keywords, ok := metaData["keywords"].([]interface{}); ok {
		for _, k := range keywords {
			if ks, ok := k.(string); ok {
				post.Keywords = append(post.Keywords, ks)
			}
		}
	}

	// 解析 Description
	if desc, ok := metaData["description"].(string); ok {
		post.Description = desc
	}

	// Category 逻辑
	cleanPath := filepath.Clean(path)
	baseBlogPath := filepath.Join("content", "blog")
	relPath, err := filepath.Rel(baseBlogPath, cleanPath)
	if err == nil {
		dir := filepath.Dir(relPath)
		if dir == "." || dir == "" {
			post.Category = "uncategorized"
		} else {
			parts := strings.Split(filepath.ToSlash(dir), "/")
			if len(parts) > 0 {
				post.Category = parts[0]
			}
		}
	} else {
		post.Category = filepath.Base(filepath.Dir(cleanPath))
	}

	// Slug 逻辑
	if customSlug, ok := metaData["slug"].(string); ok && customSlug != "" {
		post.Slug = customSlug
	} else {
		post.Slug = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}

	return post, nil
}

func ParseMarkdownFile(path string) (*Post, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	context := parser.NewContext()
	if err := mdProcessor.Convert(content, &buf, parser.WithContext(context)); err != nil {
		return nil, err
	}

	metaData := meta.Get(context)

	post := &Post{
		Content:  buf.String(),
		FilePath: path,
	}

	// Extract First Image
	imgRe := regexp.MustCompile(`<img[^>]+src="([^">]+)"`)
	matches := imgRe.FindStringSubmatch(post.Content)
	if len(matches) > 1 {
		post.CoverImage = matches[1]
	}

	// Calculate WordCount and ReadingTime
	// Simple approximation: strip HTML tags roughly or just count content length
	// Ideally use a proper library but for now simple rune count of summary or partial content
	// Let's use the raw markdown content length if available, but we only have HTML buf.
	// We'll count runes of the HTML content as a rough proxy or try to read the file again (expensive).
	// Better: just count runes of the generated HTML content for now.
	runes := []rune(post.Content)
	post.WordCount = len(runes)
	post.ReadingTime = post.WordCount / 400 // Approx 400 words per minute
	if post.ReadingTime < 1 {
		post.ReadingTime = 1
	}

	// Generate Summary: strip HTML tags and take first 200 characters
	htmlTagRe := regexp.MustCompile(`<[^>]*>`)
	plainText := htmlTagRe.ReplaceAllString(post.Content, "")
	plainText = strings.TrimSpace(plainText)
	plainRunes := []rune(plainText)
	if len(plainRunes) > 200 {
		post.Summary = string(plainRunes[:200]) + "..."
	} else {
		post.Summary = string(plainRunes)
	}

	if title, ok := metaData["title"].(string); ok {
		post.Title = title
	} else {
		post.Title = filepath.Base(path)
	}

	if dateStr, ok := metaData["date"].(string); ok {
		// 尝试解析带时分秒的格式
		t, err := time.Parse("2006-01-02 15:04:05", dateStr)
		if err != nil {
			// 回退到仅日期格式
			t, _ = time.Parse("2006-01-02", dateStr)
		}
		post.Date = t
	}

	if tags, ok := metaData["tags"].([]interface{}); ok {
		for _, t := range tags {
			if ts, ok := t.(string); ok {
				post.Tags = append(post.Tags, ts)
			}
		}
	}

	if keywords, ok := metaData["keywords"].([]interface{}); ok {
		for _, k := range keywords {
			if ks, ok := k.(string); ok {
				post.Keywords = append(post.Keywords, ks)
			}
		}
	}

	if desc, ok := metaData["description"].(string); ok {
		post.Description = desc
	}

	// Category Logic: Calculate relative path from "content/blog"
	// Example: content/blog/tech/go.md -> "tech"
	// Example: content/blog/life.md -> "uncategorized"

	// Normalize path separators
	cleanPath := filepath.Clean(path)
	// Create base path for comparison
	baseBlogPath := filepath.Join("content", "blog")

	relPath, err := filepath.Rel(baseBlogPath, cleanPath)
	if err == nil {
		dir := filepath.Dir(relPath)
		if dir == "." || dir == "" {
			post.Category = "uncategorized"
		} else {
			// Extract the first level directory as category
			// e.g. "tech/backend" -> "tech"
			parts := strings.Split(filepath.ToSlash(dir), "/")
			if len(parts) > 0 {
				post.Category = parts[0]
			}
		}
	} else {
		// Fallback
		post.Category = filepath.Base(filepath.Dir(cleanPath))
	}

	// Slug priority: Frontmatter > Filename
	if customSlug, ok := metaData["slug"].(string); ok && customSlug != "" {
		post.Slug = customSlug
	} else {
		post.Slug = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}

	// 打印加载日志，方便排查 404
	fmt.Printf("[DEBUG] Loaded Post: Slug=%s, Category=%s, Path=%s\n", post.Slug, post.Category, path)

	return post, nil
}

func ReadPostFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

func SavePostFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0644)
}

func CreatePostFile(category, title, slug string) (string, error) {
	// Normalize slug: if empty, derive from title; keep only [a-z0-9-]
	if strings.TrimSpace(slug) == "" {
		slug = strings.ToLower(title)
		slug = strings.ReplaceAll(slug, " ", "-")
	}
	slug = strings.ToLower(slug)
	// remove non alphanumeric and dash
	re := regexp.MustCompile(`[^a-z0-9\-]+`)
	slug = re.ReplaceAllString(slug, "")
	// collapse multiple dashes
	slug = regexp.MustCompile(`-+`).ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		// fallback to timestamp-based slug for non-latin titles
		slug = time.Now().Format("20060102-150405")
	}

	fileName := slug + ".md"
	filePath := filepath.Join("content", "blog", category, fileName)

	// Check if already exists
	if _, err := os.Stat(filePath); err == nil {
		return "", errors.New("a post with this slug already exists in this category")
	}

	content := fmt.Sprintf(`---
title: %s
date: %s
tags:
  - 未分类
url: /%s/%s.html
---

Start writing here...`,
		title, time.Now().Format("2006-01-02 15:04:05"), category, slug)

	err := os.WriteFile(filePath, []byte(content), 0644)
	if err != nil {
		return "", err
	}

	return filePath, nil
}

func DeletePostFile(path string) error {
	return os.Remove(path)
}
