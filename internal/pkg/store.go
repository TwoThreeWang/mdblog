package pkg

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/blevesearch/bleve/v2"
)

var (
	Posts     []*Post
	PostsMap  map[string]*Post
	Index     bleve.Index
	storeLock sync.RWMutex

	// ContentCache 缓存已解析的 HTML 内容
	// Key: FilePath, Value: string (HTML)
	contentCache sync.Map 
)

func InitStore() {
	PostsMap = make(map[string]*Post)
	LoadAllPosts()
	InitSearchIndex()
}

// LoadAllPosts 将 Markdown 元数据载入内存，但不一定解析全文
func LoadAllPosts() {
	storeLock.Lock()
	defer storeLock.Unlock()

	Posts = nil
	PostsMap = make(map[string]*Post)

	basePath := filepath.Join("content", "blog")
	err := filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		
		post, err := ParseMarkdownFile(path)
		if err != nil {
			return nil
		}
		Posts = append(Posts, post)
		// 使用 category/slug 作为唯一标识
		key := strings.ToLower(post.Category + "/" + post.Slug)
		PostsMap[key] = post
		return nil
	})

	if err != nil {
		log.Printf("Error walking content directory: %v", err)
	}
}

// GetCachedContent 获取渲染后的 HTML，如果不存在则解析并存入缓存
func GetCachedContent(post *Post) string {
	if val, ok := contentCache.Load(post.FilePath); ok {
		return val.(string)
	}

	// 缓存失效或不存在，执行解析
	log.Printf("Cache Miss: Rendering Markdown for %s", post.FilePath)
	freshPost, err := ParseMarkdownFile(post.FilePath)
	if err != nil {
		return "Error rendering content"
	}

	contentCache.Store(post.FilePath, freshPost.Content)
	return freshPost.Content
}

// InvalidateCache 当文件保存时调用
func InvalidateCache(filePath string) {
	contentCache.Delete(filePath)
	log.Printf("Cache Invalidated: %s", filePath)
}

func InitSearchIndex() {
	indexPath := AppConfig.Search.IndexPath
	if Index != nil { Index.Close() }
	os.RemoveAll(indexPath)

	mapping := bleve.NewIndexMapping()
	var err error
	Index, err = bleve.New(indexPath, mapping)
	if err != nil { log.Fatalf("Error creating index: %v", err) }

	for _, post := range Posts {
		Index.Index(post.Slug, post)
	}
}

func SearchPosts(query string) ([]*Post, error) {
	searchQuery := bleve.NewMatchQuery(query)
	searchRequest := bleve.NewSearchRequest(searchQuery)
	results, err := Index.Search(searchRequest)
	if err != nil { return nil, err }

		var foundPosts []*Post

		for _, hit := range results.Hits {

			// 注意：这里的 hit.ID 可能需要根据索引时的 key 调整

			// 简单处理：遍历 PostsMap 寻找匹配

			for _, post := range Posts {

				if post.Slug == hit.ID {

					foundPosts = append(foundPosts, post)

					break

				}

			}

		}

		return foundPosts, nil

	}

	