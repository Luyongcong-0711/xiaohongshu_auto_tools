package main

// Config 应用配置
type Config struct {
	Port     string `json:"port"`
	Headless bool   `json:"headless"`
}

// GetBrowserHeadless 获取浏览器无头模式设置
func (c *Config) GetBrowserHeadless() bool {
	return c.Headless
}
