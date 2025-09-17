package main

import (
	"flag"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

func main() {
	var (
		port     string
		headless bool
	)

	flag.StringVar(&port, "port", "8080", "Web服务器端口")
	flag.BoolVar(&headless, "headless", false, "是否无头模式（默认显示浏览器窗口）")
	flag.Parse()

	// 设置日志级别
	logrus.SetLevel(logrus.InfoLevel)

	// 初始化配置
	config := &Config{
		Port:     port,
		Headless: headless,
	}

	// 创建应用实例
	app := NewApp(config)

	// 设置Gin模式
	gin.SetMode(gin.ReleaseMode)

	// 启动Web服务器
	logrus.Infof("启动小红书Web UI服务器，端口: %s", port)
	logrus.Infof("浏览器访问: http://localhost:%s", port)

	if err := app.Start(); err != nil {
		log.Fatalf("启动服务器失败: %v", err)
	}
}
