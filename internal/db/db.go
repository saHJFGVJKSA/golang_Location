package db

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
)

// Database 是数据库结构体，封装了sql.DB连接
type Database struct {
	sqlDB *sql.DB
}

// Checkin 表示一次签到记录
type Checkin struct {
	ID        int64           // 记录ID
	CreatedAt time.Time       // 创建时间
	Latitude  float64         // 纬度
	Longitude float64         // 经度
	Accuracy  sql.NullFloat64 // 定位精度（可为空）
	Note      sql.NullString  // 备注（可为空）
	IP        sql.NullString  // IP地址（可为空）
	UserAgent sql.NullString  // User-Agent（可为空）
}

// Open 打开或创建SQLite数据库，并执行迁移
func Open(path string) (*Database, error) {
	// 打开SQLite数据库连接
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	
	// 设置最大打开连接数为1（SQLite是嵌入式数据库）
	db.SetMaxOpenConns(1)
	
	// 创建Database实例
	d := &Database{sqlDB: db}
	
	// 执行数据库迁移（创建表和索引）
	if err := d.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return d, nil
}

// Close 关闭数据库连接
func (d *Database) Close() error {
	if d == nil || d.sqlDB == nil {
		return nil
	}
	return d.sqlDB.Close()
}

// migrate 执行数据库迁移，创建checkins表和相关索引
func (d *Database) migrate() error {
	if d == nil || d.sqlDB == nil {
		return errors.New("database not initialized")
	}
	
	// 执行SQL语句创建表和索引
	_, err := d.sqlDB.Exec(`
        CREATE TABLE IF NOT EXISTS checkins (
            id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 自增主键
            created_at TEXT NOT NULL,              -- 创建时间（RFC3339格式）
            latitude REAL NOT NULL,                -- 纬度
            longitude REAL NOT NULL,               -- 经度
            accuracy REAL,                         -- 定位精度（米）
            note TEXT,                             -- 备注信息
            ip TEXT,                               -- IP地址
            user_agent TEXT                        -- User-Agent
        );
        CREATE INDEX IF NOT EXISTS idx_checkins_created_at ON checkins(created_at);
    `)
	return err
}

// InsertCheckin 插入一条新的签到记录
func (d *Database) InsertCheckin(lat, lng float64, accuracy *float64, note *string, ip, userAgent string) (int64, error) {
	// 获取当前UTC时间并格式化为RFC3339格式
	now := time.Now().UTC().Format(time.RFC3339)
	
	// 执行INSERT语句插入新记录
	res, err := d.sqlDB.Exec(`
        INSERT INTO checkins (created_at, latitude, longitude, accuracy, note, ip, user_agent)
        VALUES (?, ?, ?, ?, ?, ?, ?)
    `, now, lat, lng, accuracy, note, ip, userAgent)
	if err != nil {
		return 0, err
	}
	
	// 返回新插入记录的ID
	return res.LastInsertId()
}

// ListCheckins 查询最新的签到记录列表
func (d *Database) ListCheckins(limit int) ([]Checkin, error) {
	// 执行SELECT查询，按创建时间倒序排列，限制返回记录数
	rows, err := d.sqlDB.Query(`
        SELECT id, created_at, latitude, longitude, accuracy, note, ip, user_agent
        FROM checkins
        ORDER BY datetime(created_at) DESC
        LIMIT ?
    `, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	// 遍历查询结果
	var result []Checkin
	for rows.Next() {
		var c Checkin
		var createdAtStr string
		
		// 扫描一行数据到Checkin结构体
		if err := rows.Scan(&c.ID, &createdAtStr, &c.Latitude, &c.Longitude, &c.Accuracy, &c.Note, &c.IP, &c.UserAgent); err != nil {
			return nil, err
		}
		
		// 解析时间字符串为time.Time类型
		t, err := time.Parse(time.RFC3339, createdAtStr)
		if err != nil {
			return nil, err
		}
		c.CreatedAt = t
		result = append(result, c)
	}
	return result, rows.Err()
}

// ExportCSV 将所有签到记录导出为CSV格式
func (d *Database) ExportCSV(w io.Writer) error {
	// 创建CSV writer
	writer := csv.NewWriter(w)
	defer writer.Flush()
	
	// 写入CSV头部
	if err := writer.Write([]string{"id", "created_at", "latitude", "longitude", "accuracy", "note", "ip", "user_agent"}); err != nil {
		return err
	}
	
	// 查询所有签到记录，按时间倒序排列
	rows, err := d.sqlDB.Query(`
        SELECT id, created_at, latitude, longitude, accuracy, note, ip, user_agent
        FROM checkins
        ORDER BY datetime(created_at) DESC
    `)
	if err != nil {
		return err
	}
	defer rows.Close()
	
	// 遍历查询结果并写入CSV
	for rows.Next() {
		var id int64
		var createdAt string
		var lat, lng float64
		var acc sql.NullFloat64
		var note, ip, ua sql.NullString
		
		// 扫描一行数据
		if err := rows.Scan(&id, &createdAt, &lat, &lng, &acc, &note, &ip, &ua); err != nil {
			return err
		}
		
		// 处理可空字段
		var accStr, noteStr, ipStr, uaStr string
		if acc.Valid {
			accStr = formatFloat(acc.Float64)
		}
		if note.Valid {
			noteStr = note.String
		}
		if ip.Valid {
			ipStr = ip.String
		}
		if ua.Valid {
			uaStr = ua.String
		}
		
		// 写入一行CSV数据
		if err := writer.Write([]string{
			formatInt(id), createdAt, formatFloat(lat), formatFloat(lng), accStr, noteStr, ipStr, uaStr,
		}); err != nil {
			return err
		}
	}
	return rows.Err()
}

// formatFloat 格式化浮点数为字符串
func formatFloat(v float64) string {
	return strconvFormatFloat(v)
}

// formatInt 格式化整数为字符串
func formatInt(v int64) string {
	return strconvFormatInt(v)
}

// strconvFormatFloat 使用strconv包格式化浮点数（保留6位小数）
func strconvFormatFloat(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }

// strconvFormatInt 使用strconv包格式化整数
func strconvFormatInt(v int64) string     { return strconv.FormatInt(v, 10) }