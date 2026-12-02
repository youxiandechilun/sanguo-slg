package config

import (
	"os"
	"strconv"
)

// Config 服务端运行时配置（游戏服与管理后台共用）
type Config struct {
	ServerID    int32  // 当前逻辑区服 ID（用于滚服与后期合服）
	GameAddr    string // 游戏服监听地址（公网经 Nginx/LB 转 HTTPS/WSS）
	AdminAddr   string // GM 后台监听地址（仅内网/VPN 访问）
	MySQLDSN    string // MySQL 8.0 连接串
	RedisAddr   string // Redis 地址
	RedisPass   string // Redis 密码
	RedisDB     int    // Redis DB 索引
	ConfigDir   string // 共享 JSON 配置表目录
	AdminAPIKey string // 管理端内部鉴权密钥（生产环境请替换为 JWT + RBAC）
}

func Load() *Config {
	return &Config{
		ServerID:    int32(getEnvInt("SERVER_ID", 1001)),
		GameAddr:    getEnv("GAME_ADDR", ":8080"),
		AdminAddr:   getEnv("ADMIN_ADDR", "127.0.0.1:8081"),
		MySQLDSN:    getEnv("MYSQL_DSN", "root:sanguo123456@tcp(127.0.0.1:3306)/sanguo_slg?charset=utf8mb4&parseTime=True&loc=Local"),
		RedisAddr:   getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPass:   getEnv("REDIS_PASS", ""),
		RedisDB:     getEnvInt("REDIS_DB", 0),
		ConfigDir:   getEnv("CONFIG_DIR", "./configs"),
		AdminAPIKey: getEnv("ADMIN_API_KEY", "dev-admin-secret-change-me"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
