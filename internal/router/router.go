package router

import (
	"fmt"
	"mdblog/internal/pkg"
	"mdblog/internal/theme"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func SetupRouter() *gin.Engine {
	r := gin.Default()

	// Static files
	r.Static("/static", filepath.Join("themes", pkg.AppConfig.Theme, "static"))
	r.Static("/admin-static", "admin/static")

	r.GET("/robots.txt", func(c *gin.Context) {
		robots := fmt.Sprintf("User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml", pkg.AppConfig.Site.BaseURL)
		c.String(http.StatusOK, robots)
	})

	// Frontend routes - 首页（第一页）
	r.GET("/", func(c *gin.Context) {
		renderHomePage(c, 1)
	})

	// 首页分页 /page/:num/
	r.GET("/page/:num", func(c *gin.Context) {
		numStr := c.Param("num")
		page, err := strconv.Atoi(numStr)
		if err != nil || page < 1 {
			// 非数字或无效页码，返回 404
			theme.Render(c, "404.html", gin.H{})
			return
		}
		renderHomePage(c, page)
	})

	// 分类列表页
	r.GET("/categories", func(c *gin.Context) {
		cats, _ := pkg.ListCategories()
		sort.Slice(cats, func(i, j int) bool {
			return cats[i].Name < cats[j].Name
		})
		theme.Render(c, "categories.html", gin.H{
			"Categories": cats,
		})
	})

	// 分类文章列表页（第一页）
	r.GET("/categories/:name", func(c *gin.Context) {
		renderCategoryPage(c, c.Param("name"), 1)
	})

	// 分类文章列表分页 /categories/:name/page/:num
	r.GET("/categories/:name/page/:num", func(c *gin.Context) {
		page, _ := strconv.Atoi(c.Param("num"))
		if page < 1 {
			page = 1
		}
		renderCategoryPage(c, c.Param("name"), page)
	})

	// 保留旧路由兼容
	r.GET("/category/:name", func(c *gin.Context) {
		c.Redirect(301, "/categories/"+c.Param("name"))
	})

	// 1. Pages logic: /p/:slug (静态页面，使用 /p/ 避免与分页路由 /page/:num 冲突)
	r.GET("/p/:slug", func(c *gin.Context) {
		slug := c.Param("slug")

		pages, _ := pkg.ListPages()
		var foundPage *pkg.Page
		for _, p := range pages {
			if p.Slug == slug {
				foundPage = &p
				break
			}
		}

		if foundPage == nil {
			theme.Render(c, "404.html", gin.H{})
			return
		}

		post, err := pkg.ParseMarkdownFile(foundPage.FilePath)
		if err != nil {
			theme.Render(c, "404.html", gin.H{})
			return
		}
		theme.Render(c, "page.html", gin.H{
			"Post":    post,
			"Content": post.Content,
		})
	})

	// 2. Articles logic: /:category/:slug.html -> /:category/*path
	r.GET("/search", func(c *gin.Context) {
		query := c.Query("q")
		foundPosts, _ := pkg.SearchPosts(query)
		theme.Render(c, "search.html", gin.H{
			"Posts": foundPosts,
			"Query": query,
		})
	})

	// 标签搜索路由 /tags/:keyword
	r.GET("/tags/:keyword", func(c *gin.Context) {
		keyword := c.Param("keyword")
		var foundPosts []*pkg.Post
		for _, p := range pkg.Posts {
			for _, tag := range p.Tags {
				if strings.EqualFold(tag, keyword) {
					foundPosts = append(foundPosts, p)
					break
				}
			}
		}
		// 按时间倒序排列
		sort.Slice(foundPosts, func(i, j int) bool {
			return foundPosts[i].Date.After(foundPosts[j].Date)
		})
		theme.Render(c, "search.html", gin.H{
			"Posts": foundPosts,
			"Query": keyword,
		})
	})

	// 2. Articles logic: /:category/:slug.html -> /:category/*path
	r.GET("/:category/*path", func(c *gin.Context) {
		category := c.Param("category")
		path := c.Param("path") // e.g. "/hello-world.html"

		// Clean the slug
		slug := strings.TrimPrefix(path, "/")
		slug = strings.TrimSuffix(slug, ".html")

		// 构造 key 并查询
		key := strings.ToLower(category + "/" + slug)
		post, ok := pkg.PostsMap[key]

		if !ok {
			// 增加调试信息
			fmt.Printf("[DEBUG] 404 access: RequestPath=%s, ParsedKey=%s\n", c.Request.URL.Path, key)
			theme.Render(c, "404.html", gin.H{})
			return
		}

		content := pkg.GetCachedContent(post)
		relatedPosts := pkg.GetRelatedPosts(post, 12)
		theme.Render(c, "post.html", gin.H{
			"Post":         post,
			"Content":      content,
			"RelatedPosts": relatedPosts,
		})
	})

	r.GET("/rss.xml", func(c *gin.Context) {
		rss, err := pkg.GenerateRSS(pkg.Posts, pkg.AppConfig.Site.BaseURL)
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		c.Header("Content-Type", "application/xml; charset=utf-8")
		c.String(http.StatusOK, rss)
	})

	// 动态 Sitemap 路由，支持主索引和分类子索引
	r.GET("/sitemap:suffix", func(c *gin.Context) {
		suffix := c.Param("suffix")
		// 只处理 .xml 结尾的请求，如 /sitemap.xml 或 /sitemap-tech.xml
		if !strings.HasSuffix(suffix, ".xml") {
			c.Status(http.StatusNotFound)
			return
		}

		fileName := "sitemap" + suffix
		sitemaps, err := pkg.GenerateSitemap(pkg.Posts, pkg.AppConfig.Site.BaseURL)
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}

		content, ok := sitemaps[fileName]
		if !ok {
			c.Status(http.StatusNotFound)
			return
		}

		c.Header("Content-Type", "application/xml; charset=utf-8")
		c.String(http.StatusOK, content)
	})

	// Admin routes
	admin := r.Group("/admin", gin.BasicAuth(gin.Accounts{
		pkg.AppConfig.AdminUsername: pkg.AppConfig.AdminPassword,
	}))

	admin.GET("/", func(c *gin.Context) {
		cats, _ := pkg.ListCategories()
		pages, _ := pkg.ListPages()

		// 排序 Pages
		sort.Slice(pages, func(i, j int) bool {
			return pages[i].Date.After(pages[j].Date)
		})

		// 复制并排序文章
		posts := make([]*pkg.Post, len(pkg.Posts))
		copy(posts, pkg.Posts)
		sort.Slice(posts, func(i, j int) bool {
			return posts[i].Date.After(posts[j].Date)
		})

		recentPosts := posts
		if len(recentPosts) > 5 {
			recentPosts = recentPosts[:5]
		}

		err := theme.AdminTemplates.ExecuteTemplate(c.Writer, "admin-index.html", gin.H{
			"RecentPosts": recentPosts,
			"Categories":  cats,
			"Pages":       pages,
			"PostCount":   len(pkg.Posts),
			"Tab":         "overview",
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
		}
	})

	// New Route: Manage Posts
	admin.GET("/posts", func(c *gin.Context) {
		cats, _ := pkg.ListCategories()

		// 复制并排序文章
		posts := make([]*pkg.Post, len(pkg.Posts))
		copy(posts, pkg.Posts)
		sort.Slice(posts, func(i, j int) bool {
			return posts[i].Date.After(posts[j].Date)
		})

		err := theme.AdminTemplates.ExecuteTemplate(c.Writer, "admin-posts.html", gin.H{
			"Posts":      posts,
			"Categories": cats,
			"Tab":        "posts",
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
		}
	})

	admin.GET("/categories", func(c *gin.Context) {
		cats, err := pkg.ListCategories()
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		err = theme.AdminTemplates.ExecuteTemplate(c.Writer, "admin-categories.html", gin.H{
			"Categories": cats,
			"Tab":        "categories",
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
		}
	})

	admin.POST("/categories/create", func(c *gin.Context) {
		name := c.PostForm("name")
		if err := pkg.CreateCategory(name); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	admin.POST("/categories/rename", func(c *gin.Context) {
		oldName := c.PostForm("old_name")
		newName := c.PostForm("new_name")
		if err := pkg.RenameCategory(oldName, newName); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		pkg.LoadAllPosts()
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	admin.POST("/categories/delete", func(c *gin.Context) {
		// ...
	})

	// Page Management
	admin.GET("/pages", func(c *gin.Context) {
		pages, _ := pkg.ListPages()

		// 排序 Pages
		sort.Slice(pages, func(i, j int) bool {
			return pages[i].Date.After(pages[j].Date)
		})

		err := theme.AdminTemplates.ExecuteTemplate(c.Writer, "admin-pages.html", gin.H{
			"Pages": pages,
			"Tab":   "pages",
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
		}
	})

	admin.POST("/pages/create", func(c *gin.Context) {
		title := c.PostForm("title")
		path, err := pkg.CreatePage(title)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "path": path})
	})

	admin.POST("/pages/delete", func(c *gin.Context) {
		slug := c.PostForm("slug")
		if err := pkg.DeletePage(slug); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	admin.POST("/create", func(c *gin.Context) {
		title := c.PostForm("title")
		category := c.PostForm("category")
		slug := c.PostForm("slug")
		path, err := pkg.CreatePostFile(category, title, slug)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		pkg.LoadAllPosts()
		pkg.InitSearchIndex()
		c.JSON(http.StatusOK, gin.H{"status": "ok", "path": path})
	})

	admin.POST("/delete", func(c *gin.Context) {
		path := c.PostForm("path")
		if err := pkg.DeletePostFile(path); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		pkg.LoadAllPosts()
		pkg.InitSearchIndex()

		// Support HTMX: Return empty content to remove the element from DOM
		if c.GetHeader("HX-Request") == "true" {
			c.Status(http.StatusOK)
			return
		}

		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	admin.GET("/edit", func(c *gin.Context) {
		path := c.Query("path")
		content, err := pkg.ReadPostFile(path)
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		err = theme.AdminTemplates.ExecuteTemplate(c.Writer, "admin-edit.html", gin.H{
			"Path":    path,
			"Content": content,
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
		}
	})

	admin.POST("/save", func(c *gin.Context) {
		path := c.PostForm("path")
		content := c.PostForm("content")
		err := pkg.SavePostFile(path, content)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		pkg.InvalidateCache(path)

		// 只重新加载被修改的文章，而不是全部
		if err := pkg.ReloadSinglePost(path); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		// 只更新该文章的搜索索引
		if post, ok := pkg.PostsMap[strings.ToLower(filepath.Base(filepath.Dir(path))+"/"+strings.TrimSuffix(filepath.Base(path), ".md"))]; ok {
			pkg.UpdateSearchIndexForPost(post)
		}

		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	admin.GET("/settings", func(c *gin.Context) {
		themes, _ := pkg.ListThemes()
		err := theme.AdminTemplates.ExecuteTemplate(c.Writer, "admin-settings.html", gin.H{
			"Config": pkg.AppConfig,
			"Themes": themes,
			"Tab":    "settings",
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
		}
	})

	admin.POST("/settings/update", func(c *gin.Context) {
		siteTitle := c.PostForm("site_title")
		siteDesc := c.PostForm("site_desc")
		baseURL := c.PostForm("base_url")
		themeName := c.PostForm("theme")
		postsPerPage, _ := strconv.Atoi(c.PostForm("posts_per_page"))

		if err := pkg.UpdateConfig(siteTitle, siteDesc, baseURL, themeName, postsPerPage); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		// Reload theme templates in case theme changed
		theme.InitPongo2()

		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	return r
}

// renderHomePage 渲染首页（带分页）
func renderHomePage(c *gin.Context, page int) {
	// 复制文章列表并按时间倒序排列
	posts := make([]*pkg.Post, len(pkg.Posts))
	copy(posts, pkg.Posts)
	sort.Slice(posts, func(i, j int) bool {
		return posts[i].Date.After(posts[j].Date)
	})

	postsPerPage := 10
	totalPosts := len(posts)
	totalPages := (totalPosts + postsPerPage - 1) / postsPerPage
	if totalPages < 1 {
		totalPages = 1
	}

	// 计算当前页的文章范围
	start := (page - 1) * postsPerPage
	end := start + postsPerPage
	if start >= totalPosts {
		start = 0
		end = postsPerPage
		page = 1
	}
	if end > totalPosts {
		end = totalPosts
	}
	pagePosts := posts[start:end]

	// 分页信息
	prevURL := "/"
	if page > 2 {
		prevURL = fmt.Sprintf("/page/%d", page-1)
	}
	pagination := gin.H{
		"CurrentPage": page,
		"TotalPages":  totalPages,
		"HasPrev":     page > 1,
		"HasNext":     page < totalPages,
		"PrevURL":     prevURL,
		"NextURL":     fmt.Sprintf("/page/%d", page+1),
	}

	theme.Render(c, "index.html", gin.H{
		"Posts":      pagePosts,
		"Pagination": pagination,
	})
}

// renderCategoryPage 渲染分类文章列表页（带分页）
func renderCategoryPage(c *gin.Context, name string, page int) {
	var posts []*pkg.Post
	for _, p := range pkg.Posts {
		if p.Category == name {
			posts = append(posts, p)
		}
	}
	sort.Slice(posts, func(i, j int) bool {
		return posts[i].Date.After(posts[j].Date)
	})

	postsPerPage := 10
	totalPosts := len(posts)
	totalPages := (totalPosts + postsPerPage - 1) / postsPerPage
	if totalPages < 1 {
		totalPages = 1
	}

	// 计算当前页的文章范围
	start := (page - 1) * postsPerPage
	end := start + postsPerPage
	if start >= totalPosts {
		start = 0
		end = postsPerPage
		page = 1
	}
	if end > totalPosts {
		end = totalPosts
	}
	pagePosts := posts[start:end]

	// 分页信息
	prevURL := fmt.Sprintf("/categories/%s", name)
	if page > 2 {
		prevURL = fmt.Sprintf("/categories/%s/page/%d", name, page-1)
	}
	pagination := gin.H{
		"CurrentPage": page,
		"TotalPages":  totalPages,
		"HasPrev":     page > 1,
		"HasNext":     page < totalPages,
		"PrevURL":     prevURL,
		"NextURL":     fmt.Sprintf("/categories/%s/page/%d", name, page+1),
	}

	theme.Render(c, "category.html", gin.H{
		"Category":   name,
		"Posts":      pagePosts,
		"Pagination": pagination,
	})
}
