package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/sirupsen/logrus"
	"sync"
)

// XiaohongshuBrowser 小红书浏览器操作封装
type XiaohongshuBrowser struct {
	browser    *rod.Browser
	page       *rod.Page
	headless   bool
	cancelChan chan struct{} // 新增：取消通道
	stopped    bool          // 新增：停止标志
	mutex      sync.RWMutex  // 新增：保护停止状态的锁
}

// BrowseAndLikeResult 浏览和点赞结果
type BrowseAndLikeResult struct {
	TotalArticles   int      `json:"total_articles"`
	ReadCount       int      `json:"read_count"`
	LikedCount      int      `json:"liked_count"`
	ReadArticles    []string `json:"read_articles"`
	LikedArticles   []string `json:"liked_articles"`
	FailedArticles  []string `json:"failed_articles"`
	Message         string   `json:"message"`
	StartTime       string   `json:"start_time"`
	EndTime         string   `json:"end_time"`
	Duration        string   `json:"duration"`
	DurationSeconds float64  `json:"duration_seconds"`
}

// CommentOnArticlesResult 评论文章结果
type CommentOnArticlesResult struct {
	TotalArticles     int      `json:"total_articles"`
	ReadCount         int      `json:"read_count"`
	CommentedCount    int      `json:"commented_count"`
	ReadArticles      []string `json:"read_articles"`
	CommentedArticles []string `json:"commented_articles"`
	FailedArticles    []string `json:"failed_articles"`
	Comments          []string `json:"comments"` // 收集到的评论内容
	Message           string   `json:"message"`
	StartTime         string   `json:"start_time"`
	EndTime           string   `json:"end_time"`
	Duration          string   `json:"duration"`
	DurationSeconds   float64  `json:"duration_seconds"`
}

// Feed 简化的Feed结构
type Feed struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Author    string `json:"author,omitempty"`
	LikeCount string `json:"like_count,omitempty"`
	CoverURL  string `json:"cover_url,omitempty"`
}

// SearchFeed 搜索结果的Feed结构（对应原MCP项目的Feed结构）
type SearchFeed struct {
	ID        string   `json:"id"`
	ModelType string   `json:"modelType"`
	NoteCard  NoteCard `json:"noteCard"`
}

// NoteCard 笔记卡片信息
type NoteCard struct {
	Type         string       `json:"type"`
	DisplayTitle string       `json:"displayTitle"`
	User         User         `json:"user"`
	InteractInfo InteractInfo `json:"interactInfo"`
	Cover        Cover        `json:"cover"`
}

// User 用户信息
type User struct {
	UserID   string `json:"userId"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

// InteractInfo 互动信息
type InteractInfo struct {
	Liked      bool   `json:"liked"`
	LikedCount string `json:"likedCount"`
}

// Cover 封面信息
type Cover struct {
	URL string `json:"url"`
}

// NewXiaohongshuBrowser 创建新的浏览器实例
func NewXiaohongshuBrowser(headless bool) *XiaohongshuBrowser {
	logrus.Infof("🚀 启动浏览器实例，无头模式: %t", headless)

	// 启动浏览器，默认显示窗口让用户看到操作过程
	var browser *rod.Browser

	// 配置launcher，优先显示浏览器窗口
	launcher := launcher.New().
		Headless(headless).
		NoSandbox(true).
		UserDataDir("./chrome_user_data").
		Set("disable-web-security").
		Set("disable-features", "VizDisplayCompositor")

	// 如果是有头模式，设置窗口大小和位置
	if !headless {
		launcher = launcher.Set("window-size", "1200,800").
			Set("window-position", "100,100")
		logrus.Info("🖥️ 设置浏览器窗口大小为1200x800")
	}

	// 启动浏览器
	logrus.Info("🔧 启动Chrome浏览器...")
	url, err := launcher.Launch()
	if err != nil {
		logrus.Errorf("❌ 启动浏览器失败: %v", err)
		panic(fmt.Sprintf("启动浏览器失败: %v", err))
	}

	logrus.Infof("✅ 浏览器启动成功，连接URL: %s", url)

	browser = rod.New().ControlURL(url)
	err = browser.Connect()
	if err != nil {
		logrus.Errorf("❌ 连接浏览器失败: %v", err)
		panic(fmt.Sprintf("连接浏览器失败: %v", err))
	}

	logrus.Info("🔗 浏览器连接成功")

	// 创建页面
	logrus.Info("📄 创建新页面...")
	page, err := browser.Page(proto.TargetCreateTarget{})
	if err != nil {
		logrus.Errorf("❌ 创建页面失败: %v", err)
		panic(fmt.Sprintf("创建页面失败: %v", err))
	}

	logrus.Info("✅ 浏览器实例创建完成")

	return &XiaohongshuBrowser{
		browser:    browser,
		page:       page,
		headless:   headless,
		cancelChan: make(chan struct{}),
		stopped:    false,
		mutex:      sync.RWMutex{},
	}
}

// Close 关闭浏览器
func (xb *XiaohongshuBrowser) Close() {
	xb.mutex.Lock()
	defer xb.mutex.Unlock()

	if !xb.stopped {
		xb.stopped = true
		close(xb.cancelChan)
	}

	if xb.page != nil {
		xb.page.Close()
	}
	if xb.browser != nil {
		xb.browser.Close()
	}
}

// ForceStop 强制停止所有浏览器操作
func (xb *XiaohongshuBrowser) ForceStop() {
	xb.mutex.Lock()
	defer xb.mutex.Unlock()

	if !xb.stopped {
		xb.stopped = true
		close(xb.cancelChan)
		logrus.Info("🛑 强制停止浏览器操作")

		// 立即关闭浏览器实例
		if xb.page != nil {
			go func() {
				defer func() {
					if r := recover(); r != nil {
						logrus.Warnf("关闭页面时发生异常: %v", r)
					}
				}()
				xb.page.Close()
			}()
		}
		if xb.browser != nil {
			go func() {
				defer func() {
					if r := recover(); r != nil {
						logrus.Warnf("关闭浏览器时发生异常: %v", r)
					}
				}()
				xb.browser.Close()
			}()
		}
	}
}

// IsStopped 检查是否已停止
func (xb *XiaohongshuBrowser) IsStopped() bool {
	xb.mutex.RLock()
	defer xb.mutex.RUnlock()
	return xb.stopped
}

// checkIfStopped 检查是否应该停止，如果是则返回错误
func (xb *XiaohongshuBrowser) checkIfStopped() error {
	if xb.IsStopped() {
		return fmt.Errorf("浏览器操作已被强制停止")
	}
	return nil
}

// CheckLoginStatus 检查登录状态
func (xb *XiaohongshuBrowser) CheckLoginStatus(ctx context.Context) (bool, error) {
	logrus.Info("检查小红书登录状态")

	// 导航到小红书主页
	err := xb.page.Navigate("https://www.xiaohongshu.com")
	if err != nil {
		return false, fmt.Errorf("导航到主页失败: %w", err)
	}

	// 等待页面加载
	xb.page.MustWaitStable()
	time.Sleep(3 * time.Second)

	// 检查是否存在登录用户信息
	userElements, err := xb.page.Elements(".user")
	if err != nil {
		return false, fmt.Errorf("查找用户元素失败: %w", err)
	}

	// 如果找到用户元素，说明已登录
	isLoggedIn := len(userElements) > 0

	// 如果未登录，提示用户在浏览器窗口中登录并等待
	if !isLoggedIn {
		if xb.headless {
			logrus.Info("检测到未登录状态，请使用有头模式以便在浏览器中登录")
		} else {
			logrus.Info("🔐 检测到未登录状态，浏览器窗口将保持打开2分钟供您登录")
			logrus.Info("📱 请在浏览器窗口中扫码或输入账号密码登录小红书")
			logrus.Info("⏰ 登录完成后，程序将自动检测登录状态")

			// 等待用户登录，最多等待5分钟，每10秒检查一次
			for i := 0; i < 30; i++ { // 30次 * 10秒 = 300秒 = 5分钟
				time.Sleep(10 * time.Second)

				logrus.Infof("🔍 正在检查登录状态... (%d/30)", i+1)

				// 刷新页面并检查登录状态
				xb.page.MustReload()
				xb.page.MustWaitStable()
				time.Sleep(2 * time.Second)

				// 重新检查用户元素
				userElements, err = xb.page.Elements(".user")
				if err == nil && len(userElements) > 0 {
					logrus.Info("✅ 检测到用户已成功登录！")
					isLoggedIn = true
					break
				}
			}

			if !isLoggedIn {
				logrus.Info("⏰ 等待超时（5分钟），请稍后重新检查登录状态")
				logrus.Info("💡 提示：您可以保持浏览器窗口打开，完成登录后再次点击检查登录状态")
			}
		}
	}

	logrus.Infof("登录状态: %t", isLoggedIn)
	return isLoggedIn, nil
}

// PublishContent 发布内容功能已删除

// uploadImagesMCP 上传图片功能已删除

// submitPublishMCP 提交发布功能已删除

// getContentElementMCP 查找内容输入框功能已删除

// findTextboxByPlaceholderMCP 通过placeholder查找文本框功能已删除

// findPlaceholderElement 查找placeholder元素
func (xb *XiaohongshuBrowser) findPlaceholderElement(elements []*rod.Element, searchText string) *rod.Element {
	for _, elem := range elements {
		placeholder, err := elem.Attribute("data-placeholder")
		if err != nil || placeholder == nil {
			continue
		}

		if strings.Contains(*placeholder, searchText) {
			return elem
		}
	}
	return nil
}

// findTextboxParent 查找textbox父元素
func (xb *XiaohongshuBrowser) findTextboxParent(elem *rod.Element) *rod.Element {
	currentElem := elem
	for i := 0; i < 5; i++ {
		parent, err := currentElem.Parent()
		if err != nil {
			break
		}

		role, err := parent.Attribute("role")
		if err != nil || role == nil {
			currentElem = parent
			continue
		}

		if *role == "textbox" {
			return parent
		}

		currentElem = parent
	}
	return nil
}

// GetFeeds 获取用户Feeds
func (xb *XiaohongshuBrowser) GetFeeds(ctx context.Context) ([]Feed, error) {
	logrus.Info("📋 获取用户Feeds")

	// 导航到小红书主页
	logrus.Info("🌐 导航到小红书主页...")
	err := xb.page.Navigate("https://www.xiaohongshu.com")
	if err != nil {
		return nil, fmt.Errorf("导航到主页失败: %w", err)
	}

	xb.page.MustWaitStable()
	time.Sleep(3 * time.Second)

	logrus.Info("⏳ 等待页面初始状态加载...")

	// 等待 __INITIAL_STATE__ 加载
	_, err = xb.page.Eval(`() => {
		return new Promise((resolve, reject) => {
			let attempts = 0;
			const maxAttempts = 30; // 最多等待30秒
			
			const checkState = () => {
				if (window.__INITIAL_STATE__ && window.__INITIAL_STATE__.feed) {
					resolve(true);
				} else if (attempts >= maxAttempts) {
					reject(new Error('等待__INITIAL_STATE__超时'));
				} else {
					attempts++;
					setTimeout(checkState, 1000);
				}
			};
			
			checkState();
		});
	}`)

	if err != nil {
		logrus.Warnf("等待__INITIAL_STATE__失败: %v，尝试继续获取数据", err)
	}

	// 获取 window.__INITIAL_STATE__ 中的feed数据
	result, err := xb.page.Eval(`() => {
		if (window.__INITIAL_STATE__ && window.__INITIAL_STATE__.feed && window.__INITIAL_STATE__.feed.feeds) {
			return JSON.stringify(window.__INITIAL_STATE__.feed.feeds._value || []);
		}
		return "[]";
	}`)

	if err != nil {
		return nil, fmt.Errorf("获取Feeds数据失败: %w", err)
	}

	resultStr := result.Value.String()
	logrus.Infof("📊 获取到原始Feeds数据长度: %d", len(resultStr))

	// 解析Feeds结果
	var feedResults []SearchFeed
	if err := json.Unmarshal([]byte(resultStr), &feedResults); err != nil {
		return nil, fmt.Errorf("解析Feeds数据失败: %w", err)
	}

	// 转换为Feed格式
	var feeds []Feed
	for i, result := range feedResults {
		if i >= 20 { // 限制返回前20个结果
			break
		}

		feed := Feed{
			ID:    result.ID,
			Title: result.NoteCard.DisplayTitle,
			URL:   fmt.Sprintf("/explore/%s", result.ID),
		}

		// 添加更多信息
		if result.NoteCard.User.Nickname != "" {
			feed.Author = result.NoteCard.User.Nickname
		}
		if result.NoteCard.InteractInfo.LikedCount != "" {
			feed.LikeCount = result.NoteCard.InteractInfo.LikedCount
		}
		if result.NoteCard.Cover.URL != "" {
			feed.CoverURL = result.NoteCard.Cover.URL
		}

		feeds = append(feeds, feed)
	}

	logrus.Infof("✅ 获取Feeds完成，找到 %d 个结果", len(feeds))
	return feeds, nil
}

// Search 搜索内容
func (xb *XiaohongshuBrowser) Search(ctx context.Context, keyword string) ([]Feed, error) {
	logrus.Infof("🔍 搜索内容: %s", keyword)

	// 构建搜索URL，添加source参数
	searchURL := fmt.Sprintf("https://www.xiaohongshu.com/search_result?keyword=%s&source=web_explore_feed", keyword)
	logrus.Infof("🌐 导航到搜索页面: %s", searchURL)

	// 导航到搜索页面
	err := xb.page.Navigate(searchURL)
	if err != nil {
		return nil, fmt.Errorf("导航到搜索页面失败: %w", err)
	}

	xb.page.MustWaitStable()
	time.Sleep(3 * time.Second)

	logrus.Info("⏳ 等待页面初始状态加载...")

	// 等待 __INITIAL_STATE__ 加载
	_, err = xb.page.Eval(`() => {
		return new Promise((resolve, reject) => {
			let attempts = 0;
			const maxAttempts = 30; // 最多等待30秒
			
			const checkState = () => {
				if (window.__INITIAL_STATE__ && window.__INITIAL_STATE__.search) {
					resolve(true);
				} else if (attempts >= maxAttempts) {
					reject(new Error('等待__INITIAL_STATE__超时'));
				} else {
					attempts++;
					setTimeout(checkState, 1000);
				}
			};
			
			checkState();
		});
	}`)

	if err != nil {
		logrus.Warnf("等待__INITIAL_STATE__失败: %v，尝试继续获取数据", err)
	}

	// 获取 window.__INITIAL_STATE__ 中的搜索结果
	result, err := xb.page.Eval(`() => {
		if (window.__INITIAL_STATE__ && window.__INITIAL_STATE__.search && window.__INITIAL_STATE__.search.feeds) {
			return JSON.stringify(window.__INITIAL_STATE__.search.feeds._value || []);
		}
		return "[]";
	}`)

	if err != nil {
		return nil, fmt.Errorf("获取搜索结果失败: %w", err)
	}

	resultStr := result.Value.String()
	logrus.Infof("📊 获取到原始搜索数据长度: %d", len(resultStr))

	// 解析搜索结果
	var searchResults []SearchFeed
	if err := json.Unmarshal([]byte(resultStr), &searchResults); err != nil {
		return nil, fmt.Errorf("解析搜索结果失败: %w", err)
	}

	// 转换为Feed格式
	var feeds []Feed
	for i, result := range searchResults {
		if i >= 10 { // 限制返回前10个结果
			break
		}

		feed := Feed{
			ID:    result.ID,
			Title: result.NoteCard.DisplayTitle,
			URL:   fmt.Sprintf("/explore/%s", result.ID),
		}

		// 添加更多信息
		if result.NoteCard.User.Nickname != "" {
			feed.Author = result.NoteCard.User.Nickname
		}
		if result.NoteCard.InteractInfo.LikedCount != "" {
			feed.LikeCount = result.NoteCard.InteractInfo.LikedCount
		}
		if result.NoteCard.Cover.URL != "" {
			feed.CoverURL = result.NoteCard.Cover.URL
		}

		feeds = append(feeds, feed)
	}

	logrus.Infof("✅ 搜索完成，找到 %d 个结果", len(feeds))
	return feeds, nil
}

// BrowseAndLike 浏览和点赞主页文章
func (xb *XiaohongshuBrowser) BrowseAndLike(ctx context.Context, count int) (*BrowseAndLikeResult, error) {
	startTime := time.Now()
	logrus.Infof("🚀 开始浏览和点赞 %d 篇文章", count)

	if !xb.headless {
		logrus.Info("📺 浏览器窗口已打开，您可以实时观看操作过程")
	}

	// 导航到小红书主页
	logrus.Info("🌐 正在导航到小红书主页...")
	err := xb.page.Navigate("https://www.xiaohongshu.com")
	if err != nil {
		return nil, fmt.Errorf("导航到主页失败: %w", err)
	}

	xb.page.MustWaitStable()
	time.Sleep(2 * time.Second)
	logrus.Info("✅ 主页加载完成")

	result := &BrowseAndLikeResult{
		TotalArticles:  count,
		ReadCount:      0,
		LikedCount:     0,
		ReadArticles:   []string{},
		LikedArticles:  []string{},
		FailedArticles: []string{},
		StartTime:      startTime.Format("2006-01-02 15:04:05"),
	}

	// 循环处理文章
	for i := 0; i < count; i++ {
		// 检查是否被取消或强制停止
		select {
		case <-ctx.Done():
			logrus.Info("⏹️ 浏览和点赞任务被取消")
			return nil, ctx.Err()
		default:
		}

		if err := xb.checkIfStopped(); err != nil {
			logrus.Info("🛑 浏览和点赞任务被强制停止")
			return nil, err
		}

		articleIndex := fmt.Sprintf("第%d个文章", i+1)
		logrus.Infof("📖 正在处理: %s", articleIndex)

		success := xb.processArticle(ctx, i, articleIndex, result)
		if !success {
			logrus.Warnf("❌ %s 处理失败", articleIndex)
			time.Sleep(1 * time.Second)
		} else {
			logrus.Infof("✅ %s 处理成功", articleIndex)
		}

		// 文章间延迟（也检查取消和强制停止）
		if i < count-1 {
			logrus.Info("⏳ 等待500ms后处理下一篇...")
			select {
			case <-ctx.Done():
				logrus.Info("⏹️ 浏览和点赞任务在等待期间被取消")
				return nil, ctx.Err()
			case <-xb.cancelChan:
				logrus.Info("🛑 浏览和点赞任务在等待期间被强制停止")
				return nil, fmt.Errorf("浏览器操作已被强制停止")
			case <-time.After(500 * time.Millisecond):
			}
		}
	}

	// 计算耗时
	endTime := time.Now()
	duration := endTime.Sub(startTime)
	result.EndTime = endTime.Format("2006-01-02 15:04:05")
	result.Duration = duration.String()
	result.DurationSeconds = duration.Seconds()

	result.Message = fmt.Sprintf("🎉 完成自动浏览操作：共处理 %d 个文章，成功阅读 %d 个，成功点赞 %d 个，总耗时 %.1f 秒",
		result.TotalArticles, result.ReadCount, result.LikedCount, result.DurationSeconds)

	logrus.Info(result.Message)
	return result, nil
}

// processArticle 处理单个文章
func (xb *XiaohongshuBrowser) processArticle(ctx context.Context, index int, articleIndex string, result *BrowseAndLikeResult) bool {
	// 查找文章链接
	articleLinks, err := xb.page.Elements(`a.cover.mask.ld[data-v-a264b01a]`)
	if err != nil || len(articleLinks) <= index {
		logrus.Errorf("查找文章链接失败: %v", err)
		result.FailedArticles = append(result.FailedArticles, articleIndex+"(查找链接失败)")
		return false
	}

	articleLink := articleLinks[index]

	// 点击文章进入预览
	err = xb.clickArticle(articleLink, articleIndex)
	if err != nil {
		logrus.Errorf("点击文章失败: %v", err)
		result.FailedArticles = append(result.FailedArticles, articleIndex+"(点击失败)")
		return false
	}

	result.ReadCount++
	result.ReadArticles = append(result.ReadArticles, articleIndex)

	// 在预览页面停顿2秒
	time.Sleep(2 * time.Second)

	// 点击退出按钮
	err = xb.clickExitButton(articleIndex)
	if err != nil {
		logrus.Warnf("点击退出按钮失败: %v", err)
	}

	// 等待页面稳定
	time.Sleep(500 * time.Millisecond)

	// 点击点赞按钮
	err = xb.clickLikeButton(index, articleIndex)
	if err != nil {
		logrus.Warnf("点击点赞按钮失败: %v", err)
		return true // 阅读成功，点赞失败不影响整体
	}

	result.LikedCount++
	result.LikedArticles = append(result.LikedArticles, articleIndex)

	return true
}

// clickArticle 点击文章链接
func (xb *XiaohongshuBrowser) clickArticle(articleLink *rod.Element, articleIndex string) error {
	visible, err := articleLink.Visible()
	if err != nil {
		return fmt.Errorf("检查文章链接可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("文章链接不可见")
	}

	// 滚动到链接位置
	err = articleLink.ScrollIntoView()
	if err != nil {
		logrus.Warnf("滚动到文章链接失败: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	// 点击文章链接
	err = articleLink.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击文章链接失败: %w", err)
	}

	logrus.Infof("成功点击文章链接: %s", articleIndex)
	return nil
}

// clickExitButton 点击退出按钮
func (xb *XiaohongshuBrowser) clickExitButton(articleIndex string) error {
	exitButton, err := xb.page.Element(`div.close.close-mask-dark[data-v-6c30aded]`)
	if err != nil {
		return fmt.Errorf("查找退出按钮失败: %w", err)
	}

	visible, err := exitButton.Visible()
	if err != nil {
		return fmt.Errorf("检查退出按钮可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("退出按钮不可见")
	}

	err = exitButton.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击退出按钮失败: %w", err)
	}

	logrus.Infof("成功点击退出按钮: %s", articleIndex)
	return nil
}

// clickLikeButton 点击点赞按钮
func (xb *XiaohongshuBrowser) clickLikeButton(index int, articleIndex string) error {
	likeButtons, err := xb.page.Elements(`span.like-lottie[data-v-dc3a3972]`)
	if err != nil {
		return fmt.Errorf("查找点赞按钮失败: %w", err)
	}

	if len(likeButtons) <= index {
		return fmt.Errorf("点赞按钮数量不足，需要第%d个但只找到%d个", index+1, len(likeButtons))
	}

	likeButton := likeButtons[index]

	visible, err := likeButton.Visible()
	if err != nil {
		return fmt.Errorf("检查点赞按钮可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("点赞按钮不可见")
	}

	// 滚动到按钮位置
	err = likeButton.ScrollIntoView()
	if err != nil {
		logrus.Warnf("滚动到点赞按钮失败: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	err = likeButton.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击点赞按钮失败: %w", err)
	}

	logrus.Infof("成功点击点赞按钮: %s", articleIndex)
	return nil
}

// findPlaceholderElementMCP 和 findTextboxParentMCP 功能已删除

// CommentOnArticles 浏览主页文章并进行评论
func (xb *XiaohongshuBrowser) CommentOnArticles(ctx context.Context, count int, searchTerm string) (*CommentOnArticlesResult, error) {
	startTime := time.Now()

	if searchTerm != "" {
		logrus.Infof("🚀 开始搜索 '%s' 并评论 %d 篇文章", searchTerm, count)
	} else {
		logrus.Infof("🚀 开始浏览主页并评论 %d 篇文章", count)
	}

	if !xb.headless {
		logrus.Info("📺 浏览器窗口已打开，您可以实时观看操作过程")
	}

	// 导航到小红书主页
	logrus.Info("🌐 正在导航到小红书主页...")
	err := xb.page.Navigate("https://www.xiaohongshu.com")
	if err != nil {
		return nil, fmt.Errorf("导航到主页失败: %w", err)
	}

	xb.page.MustWaitStable()
	time.Sleep(2 * time.Second)
	logrus.Info("✅ 主页加载完成")

	// 如果有搜索词，先执行搜索
	if searchTerm != "" {
		logrus.Infof("🔍 开始搜索: %s", searchTerm)
		err = xb.performSearch(searchTerm)
		if err != nil {
			return nil, fmt.Errorf("搜索失败: %w", err)
		}
		logrus.Info("✅ 搜索完成，现在开始评论搜索结果中的文章")
	}

	result := &CommentOnArticlesResult{
		TotalArticles:     count,
		ReadCount:         0,
		CommentedCount:    0,
		ReadArticles:      []string{},
		CommentedArticles: []string{},
		FailedArticles:    []string{},
		Comments:          []string{},
		StartTime:         startTime.Format("2006-01-02 15:04:05"),
	}

	// 循环处理文章
	for i := 0; i < count; i++ {
		// 检查是否被取消或强制停止
		select {
		case <-ctx.Done():
			logrus.Info("⏹️ 评论任务被取消")
			return nil, ctx.Err()
		default:
		}

		if err := xb.checkIfStopped(); err != nil {
			logrus.Info("🛑 评论任务被强制停止")
			return nil, err
		}

		articleIndex := fmt.Sprintf("第%d个文章", i+1)
		logrus.Infof("📖 正在处理: %s", articleIndex)

		success := xb.processArticleForComment(ctx, i, articleIndex, result)
		if !success {
			logrus.Warnf("❌ %s 处理失败", articleIndex)
			time.Sleep(1 * time.Second)
		} else {
			logrus.Infof("✅ %s 处理成功", articleIndex)
		}

		// 文章间延迟（也检查取消和强制停止）
		if i < count-1 {
			logrus.Info("⏳ 等待500ms后处理下一篇...")
			select {
			case <-ctx.Done():
				logrus.Info("⏹️ 评论任务在等待期间被取消")
				return nil, ctx.Err()
			case <-xb.cancelChan:
				logrus.Info("🛑 评论任务在等待期间被强制停止")
				return nil, fmt.Errorf("浏览器操作已被强制停止")
			case <-time.After(500 * time.Millisecond):
			}
		}
	}

	// 计算耗时
	endTime := time.Now()
	duration := endTime.Sub(startTime)
	result.EndTime = endTime.Format("2006-01-02 15:04:05")
	result.Duration = duration.String()
	result.DurationSeconds = duration.Seconds()

	result.Message = fmt.Sprintf("🎉 完成自动评论操作：共处理 %d 个文章，成功阅读 %d 个，成功评论 %d 个，总耗时 %.1f 秒",
		result.TotalArticles, result.ReadCount, result.CommentedCount, result.DurationSeconds)

	logrus.Info(result.Message)
	return result, nil
}

// processArticleForComment 处理单个文章的评论
func (xb *XiaohongshuBrowser) processArticleForComment(ctx context.Context, index int, articleIndex string, result *CommentOnArticlesResult) bool {
	// 查找文章链接
	articleLinks, err := xb.page.Elements(`a.cover.mask.ld[data-v-a264b01a]`)
	if err != nil || len(articleLinks) <= index {
		logrus.Errorf("查找文章链接失败: %v", err)
		result.FailedArticles = append(result.FailedArticles, articleIndex+"(查找链接失败)")
		return false
	}

	articleLink := articleLinks[index]

	// 点击文章进入详情页
	err = xb.clickArticleForComment(articleLink, articleIndex)
	if err != nil {
		logrus.Errorf("点击文章失败: %v", err)
		result.FailedArticles = append(result.FailedArticles, articleIndex+"(点击失败)")
		return false
	}

	result.ReadCount++
	result.ReadArticles = append(result.ReadArticles, articleIndex)

	// 等待页面加载
	time.Sleep(3 * time.Second)

	// 获取第一条评论内容
	commentText, err := xb.getFirstCommentText(articleIndex)
	if err != nil {
		logrus.Warnf("获取第一条评论内容失败: %v", err)
		// 点击返回按钮
		xb.clickBackButton(articleIndex)
		return true // 阅读成功，评论失败不影响整体
	}

	result.Comments = append(result.Comments, commentText)
	logrus.Infof("📄 获取到评论内容: %s", commentText)

	// 点击回复按钮
	err = xb.clickReplyButton(articleIndex)
	if err != nil {
		logrus.Warnf("点击回复按钮失败: %v", err)
		xb.clickBackButton(articleIndex)
		return true
	}

	// 等待评论框出现
	time.Sleep(2 * time.Second)

	// 点击表情图标
	err = xb.clickEmojiIcon(articleIndex)
	if err != nil {
		logrus.Warnf("点击表情图标失败: %v", err)
	}

	// 输入评论内容
	err = xb.inputComment(commentText, articleIndex)
	if err != nil {
		logrus.Warnf("输入评论内容失败: %v", err)
		xb.clickBackButton(articleIndex)
		return true
	}

	// 等待1秒让文字内容稳定，避免点击发送时文字消失
	logrus.Infof("等待1秒让评论内容稳定: %s", articleIndex)
	time.Sleep(1 * time.Second)

	// 点击发送按钮
	err = xb.clickSendButton(articleIndex)
	if err != nil {
		logrus.Warnf("点击发送按钮失败: %v", err)
		xb.clickBackButton(articleIndex)
		return true
	}

	result.CommentedCount++
	result.CommentedArticles = append(result.CommentedArticles, articleIndex)

	// 等待评论发送完成
	time.Sleep(2 * time.Second)

	// 点击返回按钮返回主页
	err = xb.clickBackButton(articleIndex)
	if err != nil {
		logrus.Warnf("点击返回按钮失败: %v", err)
	}

	// 等待页面稳定
	time.Sleep(1 * time.Second)

	return true
}

// clickArticleForComment 点击文章链接进入详情页
func (xb *XiaohongshuBrowser) clickArticleForComment(articleLink *rod.Element, articleIndex string) error {
	visible, err := articleLink.Visible()
	if err != nil {
		return fmt.Errorf("检查文章链接可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("文章链接不可见")
	}

	// 滚动到链接位置
	err = articleLink.ScrollIntoView()
	if err != nil {
		logrus.Warnf("滚动到文章链接失败: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	// 点击文章链接
	err = articleLink.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击文章链接失败: %w", err)
	}

	logrus.Infof("成功点击文章链接: %s", articleIndex)
	return nil
}

// getFirstCommentText 获取第一条评论的文字内容
func (xb *XiaohongshuBrowser) getFirstCommentText(articleIndex string) (string, error) {
	// 等待评论区域加载
	time.Sleep(3 * time.Second)

	// 查找评论回复区域中的第一条子评论的文字内容
	// 根据新的HTML结构：div.reply-container -> div.comment-item-sub -> .note-text span
	commentTextElements, err := xb.page.Elements(`div.reply-container .comment-item-sub .note-text span`)
	if err != nil || len(commentTextElements) == 0 {
		logrus.Warnf("未找到回复区域评论，尝试查找主评论区域")
		// 备用方案：查找主评论区域
		commentTextElements, err = xb.page.Elements(`div.comment-inner-container .note-text span`)
		if err != nil || len(commentTextElements) == 0 {
			return "", fmt.Errorf("查找评论文字失败: %w", err)
		}
	}

	// 遍历找到第一个有文字内容的评论
	for _, element := range commentTextElements {
		commentText, err := element.Text()
		if err != nil {
			continue
		}

		// 过滤掉空白和纯表情的评论
		trimmedText := strings.TrimSpace(commentText)
		if trimmedText != "" && !strings.Contains(trimmedText, "src=") && !strings.Contains(trimmedText, "http") {
			logrus.Infof("📝 获取到评论文字: %s", trimmedText)
			return trimmedText, nil
		}
	}

	return "", fmt.Errorf("未找到有效的评论文字内容")
}

// clickReplyButton 点击回复按钮
func (xb *XiaohongshuBrowser) clickReplyButton(articleIndex string) error {
	// 查找回复区域中第一条子评论的回复按钮
	replyButtons, err := xb.page.Elements(`div.reply-container .comment-item-sub .reply.icon-container`)
	if err != nil || len(replyButtons) == 0 {
		logrus.Warnf("未找到子评论回复按钮，尝试查找主评论回复按钮")
		// 备用方案：查找主评论的回复按钮
		replyButtons, err = xb.page.Elements(`div.comment-inner-container .reply.icon-container`)
		if err != nil || len(replyButtons) == 0 {
			return fmt.Errorf("查找回复按钮失败: %w", err)
		}
	}

	firstReplyButton := replyButtons[0]

	visible, err := firstReplyButton.Visible()
	if err != nil {
		return fmt.Errorf("检查回复按钮可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("回复按钮不可见")
	}

	// 滚动到按钮位置
	err = firstReplyButton.ScrollIntoView()
	if err != nil {
		logrus.Warnf("滚动到回复按钮失败: %v", err)
	}

	time.Sleep(500 * time.Millisecond)

	err = firstReplyButton.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击回复按钮失败: %w", err)
	}

	logrus.Infof("成功点击回复按钮: %s", articleIndex)
	return nil
}

// clickEmojiIcon 点击表情图标
func (xb *XiaohongshuBrowser) clickEmojiIcon(articleIndex string) error {
	// 查找表情图标
	emojiIcons, err := xb.page.Elements(`div.emoji-area .click-area img.emoji`)
	if err != nil || len(emojiIcons) == 0 {
		return fmt.Errorf("查找表情图标失败: %w", err)
	}

	firstEmojiIcon := emojiIcons[0]

	visible, err := firstEmojiIcon.Visible()
	if err != nil {
		return fmt.Errorf("检查表情图标可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("表情图标不可见")
	}

	err = firstEmojiIcon.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击表情图标失败: %w", err)
	}

	logrus.Infof("成功点击表情图标: %s", articleIndex)
	return nil
}

// inputComment 输入评论内容
func (xb *XiaohongshuBrowser) inputComment(commentText string, articleIndex string) error {
	// 查找评论输入框
	commentInput, err := xb.page.Element(`#content-textarea`)
	if err != nil {
		return fmt.Errorf("查找评论输入框失败: %w", err)
	}

	visible, err := commentInput.Visible()
	if err != nil {
		return fmt.Errorf("检查评论输入框可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("评论输入框不可见")
	}

	// 点击输入框获取焦点
	err = commentInput.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击评论输入框失败: %w", err)
	}

	time.Sleep(500 * time.Millisecond)

	// 输入评论内容
	err = commentInput.Input(commentText)
	if err != nil {
		return fmt.Errorf("输入评论内容失败: %w", err)
	}

	logrus.Infof("成功输入评论内容: %s", commentText)
	return nil
}

// clickSendButton 点击发送按钮
func (xb *XiaohongshuBrowser) clickSendButton(articleIndex string) error {
	// 查找发送按钮
	sendButton, err := xb.page.Element(`button.btn.submit`)
	if err != nil {
		return fmt.Errorf("查找发送按钮失败: %w", err)
	}

	visible, err := sendButton.Visible()
	if err != nil {
		return fmt.Errorf("检查发送按钮可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("发送按钮不可见")
	}

	err = sendButton.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击发送按钮失败: %w", err)
	}

	logrus.Infof("成功点击发送按钮: %s", articleIndex)
	return nil
}

// clickBackButton 点击返回按钮
func (xb *XiaohongshuBrowser) clickBackButton(articleIndex string) error {
	backButton, err := xb.page.Element(`div.close.close-mask-dark[data-v-6c30aded]`)
	if err != nil {
		return fmt.Errorf("查找返回按钮失败: %w", err)
	}

	visible, err := backButton.Visible()
	if err != nil {
		return fmt.Errorf("检查返回按钮可见性失败: %w", err)
	}

	if !visible {
		return fmt.Errorf("返回按钮不可见")
	}

	err = backButton.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击返回按钮失败: %w", err)
	}

	logrus.Infof("成功点击返回按钮: %s", articleIndex)
	return nil
}

// performSearch 执行搜索操作
func (xb *XiaohongshuBrowser) performSearch(searchTerm string) error {
	// 查找搜索框
	searchInput, err := xb.page.Element(`input[placeholder*="搜索"]`)
	if err != nil {
		// 尝试其他可能的搜索框选择器
		searchInput, err = xb.page.Element(`input.search-input`)
		if err != nil {
			searchInput, err = xb.page.Element(`input[type="search"]`)
			if err != nil {
				return fmt.Errorf("未找到搜索框: %w", err)
			}
		}
	}

	// 点击搜索框获取焦点
	err = searchInput.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("点击搜索框失败: %w", err)
	}

	time.Sleep(500 * time.Millisecond)

	// 清空搜索框并输入搜索词
	err = searchInput.SelectAllText()
	if err != nil {
		logrus.Warnf("清空搜索框失败: %v", err)
	}

	err = searchInput.Input(searchTerm)
	if err != nil {
		return fmt.Errorf("输入搜索词失败: %w", err)
	}

	logrus.Infof("已输入搜索词: %s", searchTerm)
	time.Sleep(1 * time.Second)

	// 按Enter键执行搜索
	err = xb.page.Keyboard.Press(input.Enter)
	if err != nil {
		// 如果按Enter失败，尝试点击搜索按钮
		searchButton, btnErr := xb.page.Element(`button[type="submit"]`)
		if btnErr == nil {
			btnErr = searchButton.Click(proto.InputMouseButtonLeft, 1)
			if btnErr != nil {
				return fmt.Errorf("搜索执行失败: %w", err)
			}
		} else {
			return fmt.Errorf("搜索执行失败: %w", err)
		}
	}

	logrus.Info("⏳ 等待搜索结果加载...")

	// 等待搜索结果页面加载
	time.Sleep(3 * time.Second)
	xb.page.MustWaitStable()

	// 验证是否成功跳转到搜索结果页面
	info, err := xb.page.Info()
	if err == nil && info != nil && strings.Contains(info.URL, "search") {
		logrus.Info("✅ 搜索结果页面加载成功")
	} else {
		currentURL := ""
		if err == nil && info != nil {
			currentURL = info.URL
		}
		logrus.Warnf("⚠️ 可能未成功跳转到搜索页面，当前URL: %s", currentURL)
	}

	return nil
}
