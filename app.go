package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
)

// App 应用主体
type App struct {
	config      *Config
	router      *gin.Engine
	taskManager *TaskManager
	wsUpgrader  websocket.Upgrader
	clients     map[*websocket.Conn]bool
	broadcast   chan []byte
}

// NewApp 创建新的应用实例
func NewApp(config *Config) *App {
	app := &App{
		config:      config,
		taskManager: NewTaskManager(),
		wsUpgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true // 允许跨域
			},
		},
		clients:   make(map[*websocket.Conn]bool),
		broadcast: make(chan []byte),
	}

	app.setupRoutes()
	return app
}

// Start 启动应用
func (app *App) Start() error {
	// 启动WebSocket消息广播
	go app.handleWebSocketMessages()

	// 启动HTTP服务器
	return app.router.Run(":" + app.config.Port)
}

// setupRoutes 设置路由
func (app *App) setupRoutes() {
	app.router = gin.Default()

	// 设置静态文件服务
	app.router.Static("/static", "./static")
	app.router.LoadHTMLGlob("templates/*")

	// 主页
	app.router.GET("/", app.handleHome)

	// API路由
	api := app.router.Group("/api")
	{
		api.GET("/status", app.handleStatus)
		api.POST("/login/check", app.handleCheckLogin)
		// api.POST("/publish", app.handlePublish) // 内容发布功能已删除
		api.GET("/feeds", app.handleGetFeeds)
		api.POST("/search", app.handleSearch)
		api.POST("/browse-like", app.handleBrowseAndLike)
		api.POST("/comment", app.handleCommentOnArticles)
		api.GET("/tasks", app.handleGetTasks)
		api.GET("/tasks/:id", app.handleGetTask)
		api.DELETE("/tasks/:id", app.handleDeleteTask)
		api.POST("/tasks/:id/cancel", app.handleCancelTask) // 新增：取消任务API
	}

	// WebSocket路由
	app.router.GET("/ws", app.handleWebSocket)
}

// handleHome 处理主页请求
func (app *App) handleHome(c *gin.Context) {
	c.HTML(http.StatusOK, "index.html", gin.H{
		"title": "小红书自动化工具",
	})
}

// handleStatus 处理状态检查
func (app *App) handleStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "running",
		"time":   time.Now().Format("2006-01-02 15:04:05"),
	})
}

// handleWebSocket 处理WebSocket连接
func (app *App) handleWebSocket(c *gin.Context) {
	conn, err := app.wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logrus.Errorf("WebSocket升级失败: %v", err)
		return
	}
	defer conn.Close()

	// 注册客户端
	app.clients[conn] = true
	logrus.Info("新的WebSocket客户端连接")

	// 发送欢迎消息
	welcomeMsg := map[string]interface{}{
		"type":    "info",
		"message": "WebSocket连接成功",
		"time":    time.Now().Format("15:04:05"),
	}
	conn.WriteJSON(welcomeMsg)

	// 监听客户端断开
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			logrus.Info("WebSocket客户端断开连接")
			delete(app.clients, conn)
			break
		}
	}
}

// handleWebSocketMessages 处理WebSocket消息广播
func (app *App) handleWebSocketMessages() {
	for {
		select {
		case message := <-app.broadcast:
			// 向所有客户端广播消息
			for client := range app.clients {
				err := client.WriteMessage(websocket.TextMessage, message)
				if err != nil {
					logrus.Errorf("WebSocket消息发送失败: %v", err)
					client.Close()
					delete(app.clients, client)
				}
			}
		}
	}
}

// broadcastMessage 广播消息到所有WebSocket客户端
func (app *App) broadcastMessage(msgType, message string) {
	msg := map[string]interface{}{
		"type":    msgType,
		"message": message,
		"time":    time.Now().Format("15:04:05"),
	}

	// 发送给所有连接的客户端
	for client := range app.clients {
		err := client.WriteJSON(msg)
		if err != nil {
			logrus.Errorf("WebSocket消息发送失败: %v", err)
			client.Close()
			delete(app.clients, client)
		}
	}
}
