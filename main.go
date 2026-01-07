package main

import (
	"log"
	"mdblog/internal/pkg"
	"mdblog/internal/router"
	"mdblog/internal/theme"
)

func main() {
	// 1. Initialize Config
	pkg.InitConfig()

	// 2. Initialize Markdown Processor
	pkg.InitMarkdown()

	// 3. Initialize Store (Load posts into memory & Index for search)
	pkg.InitStore()

	// 4. Load Theme Templates
	theme.InitPongo2()         // 前台 Pongo2
	theme.LoadAdminTemplates() // 后台 原生模板

	// 5. Setup Router
	r := router.SetupRouter()

	// 6. Start Server
	log.Printf("Server starting on port %s...", pkg.AppConfig.Port)
	if err := r.Run(":" + pkg.AppConfig.Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
