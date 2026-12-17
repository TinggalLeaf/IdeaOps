package main

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// all: 前缀保证 _next 等以下划线开头的目录也被打进二进制。
// server/web/dist 的内容由前端静态导出产物填充（见 Makefile / Dockerfile）。
//
//go:embed all:web/dist
var embeddedWeb embed.FS

func webAssets() fs.FS {
	assets, err := fs.Sub(embeddedWeb, "web/dist")
	if err != nil {
		panic(err)
	}
	return assets
}

// staticHandler 从编译进二进制的前端产物提供页面和静态资源。
func staticHandler() http.Handler {
	assets := webAssets()
	fileServer := http.FileServer(http.FS(assets))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "api" || strings.HasPrefix(path, "api/") {
			http.NotFound(w, r)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/_next/static/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}

		if path == "" {
			fileServer.ServeHTTP(w, r)
			return
		}

		if info, err := fs.Stat(assets, path); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}

		// 静态导出生成 login.html / admin.html，浏览器地址却是 /login / /admin。
		if !strings.HasSuffix(path, ".html") {
			if info, err := fs.Stat(assets, path+".html"); err == nil && !info.IsDir() {
				req := r.Clone(r.Context())
				req.URL.Path = "/" + path + ".html"
				fileServer.ServeHTTP(w, req)
				return
			}
		}

		serveIndex(w, r, assets)
	})
}

func serveIndex(w http.ResponseWriter, r *http.Request, assets fs.FS) {
	content, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		http.Error(w, "前端尚未编译进二进制，请先执行 make build", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Gin 的 NoRoute 会预置 404 状态，这里必须显式写回 200。
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}
