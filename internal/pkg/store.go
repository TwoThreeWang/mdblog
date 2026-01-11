package pkg

import (
	"log"
	"os"
	"path/filepath"
	"sort"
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
	if Index != nil {
		Index.Close()
	}
	os.RemoveAll(indexPath)

	mapping := bleve.NewIndexMapping()
	var err error
	Index, err = bleve.New(indexPath, mapping)
	if err != nil {
		log.Fatalf("Error creating index: %v", err)
	}

	for _, post := range Posts {
		key := strings.ToLower(post.Category + "/" + post.Slug)
		Index.Index(key, post)
	}
}

// ReloadSinglePost 只重新加载单篇文章，更新 Posts 和 PostsMap
func ReloadSinglePost(filePath string) error {
	storeLock.Lock()
	defer storeLock.Unlock()

	post, err := ParseMarkdownFile(filePath)
	if err != nil {
		return err
	}

	key := strings.ToLower(post.Category + "/" + post.Slug)

	// 查找并更新现有文章
	found := false
	for i, p := range Posts {
		if p.FilePath == filePath {
			Posts[i] = post
			found = true
			break
		}
	}

	// 如果未找到（新文章），追加到列表
	if !found {
		Posts = append(Posts, post)
	}

	// 更新 Map
	PostsMap[key] = post

	log.Printf("Reloaded single post: %s", filePath)
	return nil
}

// UpdateSearchIndexForPost 只更新单篇文章的搜索索引
func UpdateSearchIndexForPost(post *Post) {
	if Index == nil {
		return
	}
	key := strings.ToLower(post.Category + "/" + post.Slug)
	Index.Index(key, post)
	log.Printf("Updated search index for: %s", key)
}

func SearchPosts(query string) ([]*Post, error) {
	searchQuery := bleve.NewMatchQuery(query)
	searchRequest := bleve.NewSearchRequest(searchQuery)
	results, err := Index.Search(searchRequest)
	if err != nil {
		return nil, err
	}

	var foundPosts []*Post

	for _, hit := range results.Hits {
		if post, ok := PostsMap[hit.ID]; ok {
			foundPosts = append(foundPosts, post)
		}
	}

	return foundPosts, nil

}

// GetRelatedPosts 基于标签相似度获取相关文章
// 优先返回标签重叠最多的文章，不足时用同分类最新文章补充
func GetRelatedPosts(currentPost *Post, limit int) []*Post {
	type postScore struct {
		post  *Post
		score int
	}

	var scores []postScore

	// 计算每篇文章与当前文章的标签交集数
	for _, post := range Posts {
		// 排除自身
		if post.Slug == currentPost.Slug && post.Category == currentPost.Category {
			continue
		}

		score := 0
		for _, tag := range currentPost.Tags {
			for _, otherTag := range post.Tags {
				if tag == otherTag {
					score++
					break // 每个标签只计一次
				}
			}
		}

		// 同分类加分
		if post.Category == currentPost.Category {
			score += 1
		}

		if score > 0 {
			scores = append(scores, postScore{post: post, score: score})
		}
	}

	// 按分数降序排序，分数相同按时间降序
	sort.Slice(scores, func(i, j int) bool {
		if scores[i].score != scores[j].score {
			return scores[i].score > scores[j].score
		}
		return scores[i].post.Date.After(scores[j].post.Date)
	})

	// 收集结果
	var result []*Post
	seen := make(map[string]bool)

	for _, ps := range scores {
		key := ps.post.Category + "/" + ps.post.Slug
		if !seen[key] {
			result = append(result, ps.post)
			seen[key] = true
		}
		if len(result) >= limit {
			break
		}
	}

	// 如果结果不足，用同分类最新文章补充
	if len(result) < limit {
		var sameCatPosts []*Post
		for _, post := range Posts {
			if post.Category == currentPost.Category &&
				!(post.Slug == currentPost.Slug) {
				key := post.Category + "/" + post.Slug
				if !seen[key] {
					sameCatPosts = append(sameCatPosts, post)
				}
			}
		}
		// 按时间降序
		sort.Slice(sameCatPosts, func(i, j int) bool {
			return sameCatPosts[i].Date.After(sameCatPosts[j].Date)
		})
		for _, post := range sameCatPosts {
			key := post.Category + "/" + post.Slug
			if !seen[key] {
				result = append(result, post)
				seen[key] = true
			}
			if len(result) >= limit {
				break
			}
		}
	}

	// 仍不足则用最新文章补充
	if len(result) < limit {
		allPosts := make([]*Post, len(Posts))
		copy(allPosts, Posts)
		sort.Slice(allPosts, func(i, j int) bool {
			return allPosts[i].Date.After(allPosts[j].Date)
		})
		for _, post := range allPosts {
			if post.Slug == currentPost.Slug && post.Category == currentPost.Category {
				continue
			}
			key := post.Category + "/" + post.Slug
			if !seen[key] {
				result = append(result, post)
				seen[key] = true
			}
			if len(result) >= limit {
				break
			}
		}
	}

	return result
}
