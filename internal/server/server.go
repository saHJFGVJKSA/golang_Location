package server

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"location-system/internal/db"
)

// Server 是HTTP服务器结构体，包含数据库连接和配置信息
type Server struct {
	DB           *db.Database // 数据库连接
	Addr         string       // 监听地址
	StaticDir    string       // 静态文件目录路径
	TemplatesDir string       // 模板文件目录路径
	mux          *http.ServeMux // HTTP路由多路复用器
}

// New 创建一个新的Server实例
func New(d *db.Database, addr, staticDir, templatesDir string) *Server {
	s := &Server{
		DB:           d,           // 设置数据库连接
		Addr:         addr,        // 设置监听地址
		StaticDir:    staticDir,   // 设置静态文件目录
		TemplatesDir: templatesDir, // 设置模板文件目录
		mux:          http.NewServeMux(), // 创建新的路由多路复用器
	}
	s.routes() // 注册路由
	return s
}

// routes 注册所有HTTP路由
func (s *Server) routes() {
	// 静态文件服务路由：将/static/前缀的请求映射到静态文件目录
	s.mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(s.StaticDir))))
	
	// 首页路由：返回index.html模板
	s.mux.HandleFunc("/", s.handleIndex())
	
	// 管理页面路由：返回admin.html模板
	s.mux.HandleFunc("/admin", s.handleAdmin())
	
	// 签到API路由：处理签到请求
	s.mux.HandleFunc("/api/checkin", s.handleCheckin())
	
	// 列表API路由：返回签到记录列表
	s.mux.HandleFunc("/api/list", s.handleList())
	
	// 导出API路由：导出CSV文件
	s.mux.HandleFunc("/api/export", s.handleExport())
}

// Handler 返回HTTP处理器
func (s *Server) Handler() http.Handler { return s.mux }

// handleIndex 处理首页请求，返回index.html文件
func (s *Server) handleIndex() http.HandlerFunc {
	// 构建index.html文件的完整路径
	indexPath := filepath.Join(s.TemplatesDir, "index.html")
	return func(w http.ResponseWriter, r *http.Request) {
		// 直接返回index.html文件内容
		http.ServeFile(w, r, indexPath)
	}
}

// handleAdmin 处理管理页面请求，返回admin.html文件
func (s *Server) handleAdmin() http.HandlerFunc {
	// 构建admin.html文件的完整路径
	adminPath := filepath.Join(s.TemplatesDir, "admin.html")
	return func(w http.ResponseWriter, r *http.Request) {
		// 直接返回admin.html文件内容
		http.ServeFile(w, r, adminPath)
	}
}

// checkinRequest 表示签到请求的数据结构
type checkinRequest struct {
	Latitude  float64  `json:"latitude"`  // 纬度
	Longitude float64  `json:"longitude"` // 经度
	Accuracy  *float64 `json:"accuracy"`  // 精度（可选）
	Note      *string  `json:"note"`      // 备注（可选）
}

// handleCheckin 处理签到API请求
func (s *Server) handleCheckin() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 只允许POST方法
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		
		// 解析JSON请求体到checkinRequest结构体
		var req checkinRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		
		// 检查经纬度是否有效（不能同时为0）
		if req.Latitude == 0 && req.Longitude == 0 {
			http.Error(w, "missing coordinates", http.StatusBadRequest)
			return
		}
		
		// 获取客户端IP地址和User-Agent
		ip := clientIP(r)
		ua := r.UserAgent()
		
		// 将签到记录插入数据库
		id, err := s.DB.InsertCheckin(req.Latitude, req.Longitude, req.Accuracy, req.Note, ip, ua)
		if err != nil {
			log.Println("insert error:", err)
			http.Error(w, "failed to save", http.StatusInternalServerError)
			return
		}
		
		// 设置响应内容类型为JSON
		w.Header().Set("Content-Type", "application/json")
		
		// 返回成功响应，包含记录ID
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": id})
	}
}

// handleList 处理获取签到记录列表的请求
func (s *Server) handleList() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 默认限制返回20条记录
		limit := 100
		
		// 从查询参数获取limit值（如果存在）
		if q := r.URL.Query().Get("limit"); q != "" {
			if v, err := strconv.Atoi(q); err == nil && v > 0 && v <= 10000 {
				limit = v
			}
		}
		
		// 从数据库获取签到记录列表
		items, err := s.DB.ListCheckins(limit)
		if err != nil {
			http.Error(w, "failed to list", http.StatusInternalServerError)
			return
		}
		
		// 设置响应内容类型为JSON
		w.Header().Set("Content-Type", "application/json")
		
		// 将记录列表编码为JSON并返回
		_ = json.NewEncoder(w).Encode(items)
	}
}

// handleExport 处理导出CSV文件的请求
func (s *Server) handleExport() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 生成CSV文件名，包含当前时间戳
		filename := "checkins-" + time.Now().UTC().Format("20060102-150405") + ".csv"
		
		// 设置响应头，指定内容类型和文件下载名称
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
		
		// 从数据库导出CSV数据到响应
		if err := s.DB.ExportCSV(w); err != nil {
			http.Error(w, "failed to export", http.StatusInternalServerError)
			return
		}
	}
}

// clientIP 获取客户端真实IP地址
func clientIP(r *http.Request) string {
	// 优先检查X-Forwarded-For头部（处理代理情况）
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return xff
	}
	
	// 如果没有X-Forwarded-For头部，则使用RemoteAddr
	return r.RemoteAddr
}

// ReadEnvOrDefault 从环境变量读取值，如果不存在则返回默认值
func ReadEnvOrDefault(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}