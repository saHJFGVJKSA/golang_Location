# 本地位置签到系统（Golang）

无需购买云服务器，本程序在本机运行，使用 SQLite 存储签到记录。

## 运行环境
- Windows 10/11
- 已安装 Go 1.22+

## 快速开始（PowerShell）
```powershell
cd "C:\\Users\\13035\\OneDrive\\Desktop\\location system"
# 首次拉取依赖
go mod tidy
# 运行
go run .
```
启动后输出：`server listening on :8080`

浏览器访问：`http://localhost:8080`

## 目录结构
- `main.go`：入口
- `internal/db`：SQLite 封装（使用 pure Go 驱动 modernc.org/sqlite）
- `internal/server`：HTTP 服务与路由
- `templates/`：页面模板
- `static/`：静态资源
- `data/location.db`：SQLite 数据库文件（运行后生成）

## 配置
- 监听地址：环境变量 `ADDR`，默认 `:8080`
  - 例如：`$env:ADDR = ":9090"; go run .`

## 功能
- 首页定位并签到（HTML5 geolocation）
- 最近记录列表
- 管理页查看全部（简易）
- 导出 CSV

## 常见问题
- 浏览器拒绝定位：请在浏览器允许本地站点获取位置权限。
- 端口被占用：修改 `ADDR` 环境变量或关闭占用程序。

## 备份
- 直接拷贝 `data/location.db` 即可备份全部数据。


