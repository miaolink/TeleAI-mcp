package config

import (
	"os"
)

const (
	// DefaultBaseURL 是天翼 AI MaaS 公网网关地址，可用 TELEAI_BASE_URL 覆盖。
	DefaultBaseURL = "https://api-maas.teleai.com.cn"
)

type Config struct {
	APIKey  string
	BaseURL string
}

func Load() Config {
	c := Config{
		BaseURL: DefaultBaseURL,
	}
	// API Key 不再内置默认值，必须通过环境变量 TELEAI_API_KEY 传入
	// （由 MCP 客户端配置的 env 提供），避免密钥写死在二进制中。
	if v := os.Getenv("TELEAI_API_KEY"); v != "" {
		c.APIKey = v
	}
	if v := os.Getenv("TELEAI_BASE_URL"); v != "" {
		c.BaseURL = v
	}
	return c
}
