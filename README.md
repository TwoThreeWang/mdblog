# mdblog

`mdblog` 是一个基于 Go 语言开发的、高性能、无数据库的轻量级 Markdown 博客系统。它采用“文件即数据、内存即索引”的架构设计，特别适合追求速度与简洁的个人博客。

## 🚀 核心特性



- **无数据库设计**：所有文章和页面均以 `.md` 格式存储在 `content/` 目录下，配置存储在 `config.yaml`。

- **极致性能**：启动时将文章解析并加载至内存，提供极速响应。

- **全文检索**：内置 Bleve 搜索引擎，支持高性能全文搜索。

- **内置管理后台**：

    - **在线创作**：集成 Vditor 编辑器，支持即时预览与保存。

    - **内容管理**：支持文章、独立页面、分类的增删改查。

    - **系统设置**：支持在线修改站点信息、切换主题、调整每页文章数等。

- **模板化 UI**：管理后台采用公共 Header/Footer 设计，结构清晰，易于扩展。

- **多主题支持**：支持通过配置文件或后台设置一键切换主题。

- **动态重载**：在后台保存内容或设置后，系统自动应用更改。



## 🛠️ 技术栈



- **后端**：[Go](https://golang.org/) + [Gin](https://github.com/gin-gonic/gin)

- **模板引擎**：前台使用 [Pongo2](https://github.com/flosch/pongo2/v6) (Django 风格)，后台使用 Go 原生 `html/template`

- **Markdown 解析**：[Goldmark](https://github.com/yuin/goldmark)

- **搜索引擎**：[Bleve](https://github.com/blevesearch/bleve/v2)

- **配置管理**：[Viper](https://github.com/spf13/viper)

- **前端增强**：[HTMX](https://htmx.org/) 用于后台部分交互



## 📂 项目结构



```text

mdblog/

├── admin/                  # 后台管理系统

│   ├── layouts/            # 后台模板 (支持公共 Header/Footer)

│   └── static/             # 后台静态资源

├── content/                # 内容存储

│   ├── blog/               # 博客文章 (按分类文件夹存储)

│   └── page/               # 独立页面 (.md)

├── internal/               # 核心逻辑

│   ├── pkg/                # 功能包 (Config, Markdown, Page, Store 等)

│   ├── router/             # 路由定义

│   └── theme/              # 模板渲染逻辑

├── themes/                 # 主题目录

│   └── pure/               # 默认主题

├── config.yaml             # 站点全局配置

└── main.go                 # 入口文件

```

## ⚡ 快速开始

### 1. 安装依赖
```bash
go mod download
```

### 2. 配置环境
修改 `.env` 文件设置后台账号密码：
```env
PORT=8080
ADMIN_USERNAME=admin
ADMIN_PASSWORD=admin888
JWT_SECRET=your_secret_key
```

### 3. 运行程序
```bash
go run main.go
# 或者编译
go build -o mdblog.exe main.go
.\mdblog.exe
```

### 4. 访问
- **前台展示**：`http://localhost:8080`
- **后台管理**：`http://localhost:8080/admin`
- **搜索**：`http://localhost:8080/search?q=关键字`

## 🎨 主题定制

在 `config.yaml` 中修改 `theme: "your_theme_name"`。
系统会自动前往 `/themes/your_theme_name/layouts/` 加载 `index.html` 和 `post.html` 模板。

## 📝 备注

1. 分类目录下存放 `.md` 文件。
2. Windows 环境下，系统已处理文件锁以确保索引能顺利重建。
3. 推荐在 Frontmatter 中包含 `title` 和 `date` 字段。
