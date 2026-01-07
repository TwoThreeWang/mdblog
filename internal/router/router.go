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

	// Frontend routes
	r.GET("/", func(c *gin.Context) {
		theme.Render(c, "index.html", gin.H{
			"Posts": pkg.Posts,
		})
	})

	r.GET("/categories", func(c *gin.Context) {
		cats, _ := pkg.ListCategories()
		sort.Slice(cats, func(i, j int) bool {
			return cats[i].Name < cats[j].Name
		})
		theme.Render(c, "categories.html", gin.H{
			"Categories": cats,
		})
	})

	r.GET("/category/:name", func(c *gin.Context) {
		name := c.Param("name")
		var posts []*pkg.Post
		for _, p := range pkg.Posts {
			if p.Category == name {
				posts = append(posts, p)
			}
		}
		sort.Slice(posts, func(i, j int) bool {
			if posts[i].Date.Equal(posts[j].Date) {
				return posts[i].Title < posts[j].Title
			}
			return posts[i].Date.After(posts[j].Date)
		})

		theme.Render(c, "category.html", gin.H{
			"Category": name,
			"Posts":    posts,
		})
	})

	// 1. Pages logic: /page/:slug.html -> /page/*path
	r.GET("/page/*path", func(c *gin.Context) {
		path := c.Param("path") // e.g., "/about.html"

		// Clean the slug: remove leading slash and .html suffix
		slug := strings.TrimPrefix(path, "/")
		slug = strings.TrimSuffix(slug, ".html")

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
			// fmt.Println("Available keys in PostsMap:")
			// for k := range pkg.PostsMap {
			// 	fmt.Println(" - ", k)
			// }
			theme.Render(c, "404.html", gin.H{})
			return
		}

		content := pkg.GetCachedContent(post)
		theme.Render(c, "post.html", gin.H{
			"Post":    post,
			"Content": content,
		})
	})

	r.GET("/search", func(c *gin.Context) {
		query := c.Query("q")
		foundPosts, _ := pkg.SearchPosts(query)
		theme.Render(c, "search.html", gin.H{
			"Posts": foundPosts,
			"Query": query,
		})
	})

	// Admin routes
	admin := r.Group("/admin", gin.BasicAuth(gin.Accounts{
		pkg.AppConfig.AdminUsername: pkg.AppConfig.AdminPassword,
	}))

	admin.GET("/", func(c *gin.Context) {
		cats, _ := pkg.ListCategories()
		pages, _ := pkg.ListPages()
		// Dashboard 仅显示概览，不再默认传递 Posts 列表
		// 传递部分最近文章用于"最近动态"显示
		recentPosts := pkg.Posts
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
		err := theme.AdminTemplates.ExecuteTemplate(c.Writer, "admin-posts.html", gin.H{
			"Posts":      pkg.Posts,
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
		pkg.LoadAllPosts()
		pkg.InitSearchIndex()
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
