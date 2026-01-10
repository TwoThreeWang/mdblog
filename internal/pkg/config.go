package pkg

import (
	"log"
	"os"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	Site          SiteConfig
	Theme         string
	PostsPerPage  int `mapstructure:"posts_per_page"`
	Search        SearchConfig
	AdminUsername string
	AdminPassword string
	JWTSecret     string
	Port          string
}

type SiteConfig struct {
	Title       string
	Description string
	BaseURL     string `mapstructure:"base_url"`
}

type SearchConfig struct {
	IndexPath string `mapstructure:"index_path"`
}

var AppConfig Config

func InitConfig() {
	// Load .env
	err := godotenv.Load()
	if err != nil {
		log.Println("No .env file found, using environment variables")
	}

	// Load config.yaml
	viper.SetConfigFile("config.yaml")
	if err := viper.ReadInConfig(); err != nil {
		log.Fatalf("Error reading config file, %s", err)
	}

	if err := viper.Unmarshal(&AppConfig); err != nil {
		log.Fatalf("Unable to decode into struct, %v", err)
	}

	// Override with env vars
	AppConfig.AdminUsername = os.Getenv("ADMIN_USERNAME")
	AppConfig.AdminPassword = os.Getenv("ADMIN_PASSWORD")
	AppConfig.JWTSecret = os.Getenv("JWT_SECRET")
	AppConfig.Port = os.Getenv("PORT")
	if AppConfig.Port == "" {
		AppConfig.Port = "8080"
	}

	// Set default admin credentials if not set
	if AppConfig.AdminUsername == "" {
		AppConfig.AdminUsername = "admin"
		log.Println("Warning: ADMIN_USERNAME not set, using default: 'admin'")
	}
	if AppConfig.AdminPassword == "" {
		AppConfig.AdminPassword = "admin"
		log.Println("Warning: ADMIN_PASSWORD not set, using default: 'admin'")
	}
}

func UpdateConfig(siteTitle, siteDesc, baseURL, theme string, postsPerPage int) error {
	// Update in-memory config
	AppConfig.Site.Title = siteTitle
	AppConfig.Site.Description = siteDesc
	AppConfig.Site.BaseURL = baseURL
	AppConfig.Theme = theme
	AppConfig.PostsPerPage = postsPerPage

	// Update viper registry
	viper.Set("site.title", siteTitle)
	viper.Set("site.description", siteDesc)
	viper.Set("site.base_url", baseURL)
	viper.Set("theme", theme)
	viper.Set("posts_per_page", postsPerPage)

	// Write to file
	return viper.WriteConfig()
}

func ListThemes() ([]string, error) {
	entries, err := os.ReadDir("themes")
	if err != nil {
		return nil, err
	}
	var themes []string
	for _, e := range entries {
		if e.IsDir() {
			themes = append(themes, e.Name())
		}
	}
	return themes, nil
}
