package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// 请求和响应结构体定义

type CheckLoginRequest struct{}

type CheckLoginResponse struct {
	IsLoggedIn bool   `json:"is_logged_in"`
	Username   string `json:"username,omitempty"`
	Message    string `json:"message"`
}

// PublishRequest 和 PublishResponse 已删除（内容发布功能已移除）

type SearchRequest struct {
	Keyword string `json:"keyword" binding:"required"`
}

type SearchResponse struct {
	Success bool        `json:"success"`
	Count   int         `json:"count"`
	Results interface{} `json:"results"`
	Message string      `json:"message"`
}

type BrowseLikeRequest struct {
	Count int    `json:"count" binding:"required,min=1,max=20"`
	Mode  string `json:"mode" binding:"required,oneof=sync async"`
}

type CommentRequest struct {
	Count      int    `json:"count" binding:"required,min=1,max=10"`
	SearchTerm string `json:"search_term"` // 搜索词，非必填
}

type BrowseLikeResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	TaskID  string      `json:"task_id,omitempty"`
	Result  interface{} `json:"result,omitempty"`
}

// API处理器实现

// handleCheckLogin 处理登录状态检查
func (app *App) handleCheckLogin(c *gin.Context) {
	logrus.Info("API: 检查登录状态")
	app.broadcastMessage("info", "开始检查登录状态...")

	// 创建浏览器实例
	browser := NewXiaohongshuBrowser(app.config.GetBrowserHeadless())

	// 检查登录状态
	isLoggedIn, err := browser.CheckLoginStatus(context.Background())

	// 如果是有头模式且用户未登录，不立即关闭浏览器
	shouldKeepOpen := !app.config.GetBrowserHeadless() && !isLoggedIn
	if !shouldKeepOpen {
		defer browser.Close()
	}

	if err != nil {
		logrus.Errorf("检查登录状态失败: %v", err)
		app.broadcastMessage("error", "检查登录状态失败: "+err.Error())
		if shouldKeepOpen {
			browser.Close() // 出错时关闭浏览器
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	response := &CheckLoginResponse{
		IsLoggedIn: isLoggedIn,
		Message:    "登录状态检查完成",
	}

	if isLoggedIn {
		response.Message = "✅ 用户已登录"
		app.broadcastMessage("success", "✅ 用户已登录")
		if shouldKeepOpen {
			browser.Close() // 已登录时可以关闭浏览器
		}
	} else {
		if app.config.GetBrowserHeadless() {
			response.Message = "❌ 用户未登录，请使用有头模式进行登录"
			app.broadcastMessage("warning", "❌ 用户未登录，请使用有头模式进行登录")
		} else {
			response.Message = "🔐 用户未登录，浏览器窗口将保持打开供您登录"
			app.broadcastMessage("warning", "🔐 用户未登录，浏览器窗口将保持打开5分钟供您登录")
			app.broadcastMessage("info", "💡 提示：每10秒自动检查一次登录状态，无需手动刷新")

			// 启动一个goroutine在5.5分钟后关闭浏览器
			go func() {
				time.Sleep(5*time.Minute + 30*time.Second) // 5分钟30秒后自动关闭
				browser.Close()
				logrus.Info("🔒 登录超时，浏览器窗口已自动关闭")
				app.broadcastMessage("info", "🔒 浏览器窗口已自动关闭，如需登录请重新检查登录状态")
			}()
		}
	}

	c.JSON(http.StatusOK, response)
}

// handlePublish 处理内容发布 - 功能已删除
/*
func (app *App) handlePublish(c *gin.Context) {
	// 内容发布功能已被移除
	c.JSON(http.StatusNotImplemented, gin.H{
		"success": false,
		"error":   "内容发布功能暂时不可用",
	})
}
*/

// handleGetFeeds 处理获取Feeds
func (app *App) handleGetFeeds(c *gin.Context) {
	logrus.Info("API: 获取Feeds")
	app.broadcastMessage("info", "开始获取Feeds...")

	// 创建浏览器实例
	browser := NewXiaohongshuBrowser(app.config.GetBrowserHeadless())
	defer browser.Close()

	// 获取Feeds
	feeds, err := browser.GetFeeds(context.Background())
	if err != nil {
		logrus.Errorf("获取Feeds失败: %v", err)
		app.broadcastMessage("error", "获取Feeds失败: "+err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	app.broadcastMessage("success", "Feeds获取成功")
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"count":   len(feeds),
		"feeds":   feeds,
		"message": "Feeds获取成功",
	})
}

// handleSearch 处理搜索
func (app *App) handleSearch(c *gin.Context) {
	var req SearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "参数错误: " + err.Error(),
		})
		return
	}

	logrus.Infof("API: 搜索内容 - 关键词: %s", req.Keyword)
	app.broadcastMessage("info", "开始搜索: "+req.Keyword)

	// 创建浏览器实例
	browser := NewXiaohongshuBrowser(app.config.GetBrowserHeadless())
	defer browser.Close()

	// 搜索内容
	results, err := browser.Search(context.Background(), req.Keyword)
	if err != nil {
		logrus.Errorf("搜索失败: %v", err)
		app.broadcastMessage("error", "搜索失败: "+err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	app.broadcastMessage("success", "搜索完成")
	c.JSON(http.StatusOK, &SearchResponse{
		Success: true,
		Count:   len(results),
		Results: results,
		Message: "搜索完成",
	})
}

// handleBrowseAndLike 处理浏览和点赞
func (app *App) handleBrowseAndLike(c *gin.Context) {
	var req BrowseLikeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "参数错误: " + err.Error(),
		})
		return
	}

	logrus.Infof("API: 浏览和点赞 - 数量: %d, 模式: %s", req.Count, req.Mode)

	if req.Mode == "async" {
		// 异步执行 - 使用带取消功能的任务创建
		taskID, ctx, _ := app.taskManager.CreateTaskWithContext("browse_and_like", map[string]interface{}{
			"count": req.Count,
		})

		// 启动异步任务
		go app.executeBrowseAndLikeAsync(taskID, ctx, req.Count)

		c.JSON(http.StatusOK, &BrowseLikeResponse{
			Success: true,
			TaskID:  taskID,
			Message: "异步任务已启动",
		})
	} else {
		// 同步执行
		app.broadcastMessage("info", "开始浏览和点赞...")

		browser := NewXiaohongshuBrowser(app.config.GetBrowserHeadless())
		defer browser.Close()

		result, err := browser.BrowseAndLike(context.Background(), req.Count)
		if err != nil {
			logrus.Errorf("浏览和点赞失败: %v", err)
			app.broadcastMessage("error", "浏览和点赞失败: "+err.Error())
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"error":   err.Error(),
			})
			return
		}

		app.broadcastMessage("success", "浏览和点赞完成")
		c.JSON(http.StatusOK, &BrowseLikeResponse{
			Success: true,
			Result:  result,
			Message: "浏览和点赞完成",
		})
	}
}

// executeBrowseAndLikeAsync 异步执行浏览和点赞
func (app *App) executeBrowseAndLikeAsync(taskID string, ctx context.Context, count int) {
	// 更新任务状态
	app.taskManager.UpdateTaskStatus(taskID, TaskStatusRunning, "开始浏览和点赞...")
	app.taskManager.AddTaskLog(taskID, "任务开始执行")
	app.broadcastMessage("info", "异步任务开始: "+taskID)

	// 创建浏览器实例
	browser := NewXiaohongshuBrowser(app.config.GetBrowserHeadless())
	defer func() {
		app.taskManager.UnregisterBrowser(taskID)
		browser.Close()
	}()

	// 注册浏览器实例到任务管理器
	app.taskManager.RegisterBrowser(taskID, browser)

	// 执行浏览和点赞 - 传入可取消的上下文
	result, err := browser.BrowseAndLike(ctx, count)
	if err != nil {
		if ctx.Err() == context.Canceled || strings.Contains(err.Error(), "强制停止") {
			// 任务被取消或强制停止
			app.taskManager.UpdateTaskStatus(taskID, TaskStatusCancelled, "任务已被强制取消")
			app.taskManager.AddTaskLog(taskID, "任务被用户强制取消")
			app.broadcastMessage("warning", "异步任务已强制取消: "+taskID)
		} else {
			// 任务执行失败
			app.taskManager.SetTaskError(taskID, err)
			app.taskManager.AddTaskLog(taskID, "任务执行失败: "+err.Error())
			app.broadcastMessage("error", "异步任务失败: "+taskID)
		}
		return
	}

	// 设置任务结果
	app.taskManager.SetTaskResult(taskID, result)
	app.taskManager.AddTaskLog(taskID, "任务执行完成")
	app.broadcastMessage("success", "异步任务完成: "+taskID)
}

// handleGetTasks 处理获取任务列表
func (app *App) handleGetTasks(c *gin.Context) {
	tasks := app.taskManager.GetAllTasks()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"count":   len(tasks),
		"tasks":   tasks,
	})
}

// handleGetTask 处理获取单个任务
func (app *App) handleGetTask(c *gin.Context) {
	taskID := c.Param("id")
	task, exists := app.taskManager.GetTask(taskID)
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"error":   "任务不存在",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"task":    task,
	})
}

// handleDeleteTask 处理删除任务
func (app *App) handleDeleteTask(c *gin.Context) {
	taskID := c.Param("id")
	success := app.taskManager.DeleteTask(taskID)
	if !success {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"error":   "任务不存在",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "任务已删除",
	})
}

// handleCancelTask 处理取消任务
func (app *App) handleCancelTask(c *gin.Context) {
	taskID := c.Param("id")
	success := app.taskManager.CancelTask(taskID)
	if !success {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"error":   "任务不存在或无法取消",
		})
		return
	}

	app.broadcastMessage("warning", "任务已取消: "+taskID)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "任务已取消",
	})
}

// handleCommentOnArticles 处理评论文章
func (app *App) handleCommentOnArticles(c *gin.Context) {
	logrus.Info("💬 API: 收到评论文章请求")
	app.broadcastMessage("info", "💬 收到评论文章请求")

	var req CommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logrus.Errorf("❌ 评论参数绑定失败: %v", err)
		app.broadcastMessage("error", "参数错误: "+err.Error())
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "参数错误: " + err.Error(),
		})
		return
	}

	if req.SearchTerm != "" {
		logrus.Infof("📝 API: 搜索后评论文章 - 搜索词: %s, 数量: %d", req.SearchTerm, req.Count)
		app.broadcastMessage("info", fmt.Sprintf("搜索 '%s' 后评论 %d 篇文章", req.SearchTerm, req.Count))
	} else {
		logrus.Infof("📝 API: 评论主页文章 - 数量: %d", req.Count)
		app.broadcastMessage("info", fmt.Sprintf("评论主页 %d 篇文章", req.Count))
	}

	// 创建任务
	taskDescription := "评论主页文章"
	if req.SearchTerm != "" {
		taskDescription = fmt.Sprintf("搜索'%s'后评论文章", req.SearchTerm)
	}

	taskID, ctx, _ := app.taskManager.CreateTaskWithContext("comment_articles", map[string]interface{}{
		"count":       req.Count,
		"search_term": req.SearchTerm,
		"description": fmt.Sprintf("%s %d 篇", taskDescription, req.Count),
	})
	logrus.Infof("📋 创建任务: %s", taskID)
	app.broadcastMessage("info", fmt.Sprintf("创建任务: %s", taskID))

	// 异步执行评论任务
	go app.executeCommentOnArticlesAsync(taskID, ctx, req.Count, req.SearchTerm)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"task_id": taskID,
		"message": "评论任务已启动",
	})
}

// executeCommentOnArticlesAsync 异步执行评论文章任务
func (app *App) executeCommentOnArticlesAsync(taskID string, ctx context.Context, count int, searchTerm string) {
	logrus.Infof("🚀 开始异步执行评论任务: %s", taskID)
	app.taskManager.UpdateTaskStatus(taskID, TaskStatusRunning, "🚀 开始执行评论任务...")
	app.taskManager.AddTaskLog(taskID, "🚀 开始执行评论任务...")

	// 创建浏览器实例
	logrus.Info("🌐 创建浏览器实例...")
	app.taskManager.AddTaskLog(taskID, "🌐 创建浏览器实例...")
	browser := NewXiaohongshuBrowser(app.config.GetBrowserHeadless())
	defer func() {
		logrus.Info("🔒 关闭浏览器实例")
		app.taskManager.UnregisterBrowser(taskID)
		browser.Close()
	}()

	// 注册浏览器实例到任务管理器
	app.taskManager.RegisterBrowser(taskID, browser)

	// 执行评论操作 - 传入可取消的上下文
	result, err := browser.CommentOnArticles(ctx, count, searchTerm)
	if err != nil {
		if ctx.Err() == context.Canceled || strings.Contains(err.Error(), "强制停止") {
			// 任务被取消或强制停止
			logrus.Infof("⏹️ 评论任务被强制取消: %s", taskID)
			app.taskManager.UpdateTaskStatus(taskID, TaskStatusCancelled, "⏹️ 任务已被强制取消")
			app.taskManager.AddTaskLog(taskID, "⏹️ 任务被用户强制取消")
			app.broadcastMessage("warning", "评论任务已强制取消: "+taskID)
		} else {
			// 任务执行失败
			logrus.Errorf("❌ 评论文章失败: %v", err)
			app.taskManager.SetTaskError(taskID, err)
			app.taskManager.AddTaskLog(taskID, fmt.Sprintf("❌ 评论文章失败: %v", err))
			app.broadcastMessage("error", "评论文章失败: "+err.Error())
		}
		return
	}

	// 设置任务结果
	app.taskManager.SetTaskResult(taskID, result)
	app.taskManager.UpdateTaskStatus(taskID, TaskStatusCompleted, "✅ 评论任务完成")
	app.taskManager.AddTaskLog(taskID, "✅ 评论任务完成")

	logrus.Info("✅ 评论任务完成")
	app.broadcastMessage("success", result.Message)
}
