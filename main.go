package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"location-system/internal/db"
	"location-system/internal/server"
)

// main 函数是程序的入口点
func main() {
	// 获取当前工作目录作为基础目录
	baseDir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	
	// 创建数据目录，用于存储SQLite数据库文件
	dataDir := filepath.Join(baseDir, "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Fatal(err)
	}
	
	// 设置数据库文件路径
	dbPath := filepath.Join(dataDir, "location.db")

	// 打开或创建SQLite数据库
	d, err := db.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	// 程序退出时关闭数据库连接
	defer d.Close()

	// 从环境变量ADDR读取监听地址，如果未设置则使用默认值":8080"
	addr := server.ReadEnvOrDefault("ADDR", ":8080")
	
	// 设置静态文件和模板文件目录路径
	staticDir := filepath.Join(baseDir, "static")
	templatesDir := filepath.Join(baseDir, "templates")

	// 创建服务器实例
	srv := server.New(d, addr, staticDir, templatesDir)

	// 配置HTTP服务器，设置各种超时参数以提高安全性
	httpServer := &http.Server{
		Addr:              addr,                     // 服务器监听地址
		Handler:           srv.Handler(),            // HTTP请求处理器
		ReadHeaderTimeout: 5 * time.Second,         // 读取请求头超时时间
		ReadTimeout:       10 * time.Second,        // 读取整个请求超时时间
		WriteTimeout:      10 * time.Second,        // 写入响应超时时间
		IdleTimeout:       60 * time.Second,        // 空闲连接保持时间
	}

	// 启动HTTP服务器（在goroutine中运行，避免阻塞）
	go func() {
		log.Printf("server listening on %s\n", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	// 设置优雅关闭：监听中断信号（如Ctrl+C）
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	
	// 收到关闭信号后，设置5秒超时的上下文
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	
	// 优雅关闭HTTP服务器
	_ = httpServer.Shutdown(ctx)
}