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
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

type Post struct {
	Title    string
	Slug     string
	Date     time.Time
	Tags     []string
	Category string
	Content  string
	Summary  string
	FilePath string
}

var mdProcessor goldmark.Markdown

func InitMarkdown() {
	mdProcessor = goldmark.New(
		goldmark.WithExtensions(
			meta.Meta,
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(),
		),
	)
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

	if title, ok := metaData["title"].(string); ok {
		post.Title = title
	} else {
		post.Title = filepath.Base(path)
	}

	if dateStr, ok := metaData["date"].(string); ok {
		t, _ := time.Parse("2006-01-02", dateStr)
		post.Date = t
	}

	if tags, ok := metaData["tags"].([]interface{}); ok {
		for _, t := range tags {
			if ts, ok := t.(string); ok {
				post.Tags = append(post.Tags, ts)
			}
		}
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
	
	content := fmt.Sprintf("---\ntitle: \"%s\"\ndate: %s\ntags: []\n---\n\nStart writing here...", 
		title, time.Now().Format("2006-01-02"))
	
	err := os.WriteFile(filePath, []byte(content), 0644)
	if err != nil {
		return "", err
	}

	return filePath, nil
}

func DeletePostFile(path string) error {
	return os.Remove(path)
}
