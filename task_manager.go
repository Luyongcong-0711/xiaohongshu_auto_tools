package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// TaskStatus 任务状态
type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"
	TaskStatusRunning   TaskStatus = "running"
	TaskStatusCompleted TaskStatus = "completed"
	TaskStatusFailed    TaskStatus = "failed"
	TaskStatusCancelled TaskStatus = "cancelled" // 新增取消状态
)

// Task 任务结构
type Task struct {
	ID          string                 `json:"id"`
	Type        string                 `json:"type"`
	Status      TaskStatus             `json:"status"`
	Progress    string                 `json:"progress"`
	StartTime   time.Time              `json:"start_time"`
	EndTime     *time.Time             `json:"end_time,omitempty"`
	Duration    string                 `json:"duration,omitempty"`
	DurationSec float64                `json:"duration_seconds,omitempty"`
	Parameters  map[string]interface{} `json:"parameters"`
	Result      interface{}            `json:"result,omitempty"`
	Error       string                 `json:"error,omitempty"`
	LogMessages []string               `json:"log_messages,omitempty"`
}

// TaskManager 任务管理器
type TaskManager struct {
	tasks       map[string]*Task
	cancelFuncs map[string]context.CancelFunc  // 存储每个任务的取消函数
	browsers    map[string]*XiaohongshuBrowser // 新增：存储每个任务的浏览器实例
	mutex       sync.RWMutex
}

// NewTaskManager 创建任务管理器
func NewTaskManager() *TaskManager {
	tm := &TaskManager{
		tasks:       make(map[string]*Task),
		cancelFuncs: make(map[string]context.CancelFunc),  // 初始化取消函数映射
		browsers:    make(map[string]*XiaohongshuBrowser), // 初始化浏览器实例映射
	}

	// 启动定期清理
	go tm.startCleanup()

	return tm
}

// CreateTask 创建新任务
func (tm *TaskManager) CreateTask(taskType string, params map[string]interface{}) string {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	taskID := fmt.Sprintf("%s_%d", taskType, time.Now().UnixNano())
	task := &Task{
		ID:          taskID,
		Type:        taskType,
		Status:      TaskStatusPending,
		StartTime:   time.Now(),
		Parameters:  params,
		Progress:    "任务已创建，等待执行",
		LogMessages: []string{},
	}

	tm.tasks[taskID] = task
	logrus.Infof("创建任务: %s, 类型: %s", taskID, taskType)
	return taskID
}

// CreateTaskWithContext 创建带取消功能的任务
func (tm *TaskManager) CreateTaskWithContext(taskType string, params map[string]interface{}) (string, context.Context, context.CancelFunc) {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	taskID := fmt.Sprintf("%s_%d", taskType, time.Now().UnixNano())
	task := &Task{
		ID:          taskID,
		Type:        taskType,
		Status:      TaskStatusPending,
		StartTime:   time.Now(),
		Parameters:  params,
		Progress:    "任务已创建，等待执行",
		LogMessages: []string{},
	}

	tm.tasks[taskID] = task

	// 创建可取消的上下文
	ctx, cancel := context.WithCancel(context.Background())
	tm.cancelFuncs[taskID] = cancel

	logrus.Infof("创建可取消任务: %s, 类型: %s", taskID, taskType)
	return taskID, ctx, cancel
}

// CancelTask 取消任务
func (tm *TaskManager) CancelTask(taskID string) bool {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	task, exists := tm.tasks[taskID]
	if !exists {
		return false
	}

	// 只能取消正在运行或等待的任务
	if task.Status != TaskStatusRunning && task.Status != TaskStatusPending {
		return false
	}

	// 强制停止浏览器实例
	if browser, ok := tm.browsers[taskID]; ok {
		logrus.Infof("🛑 强制停止任务 %s 的浏览器操作", taskID)
		browser.ForceStop()
		delete(tm.browsers, taskID)
	}

	// 调用取消函数
	if cancelFunc, ok := tm.cancelFuncs[taskID]; ok {
		cancelFunc()
		delete(tm.cancelFuncs, taskID)
	}

	// 更新任务状态
	task.Status = TaskStatusCancelled
	task.Progress = "任务已被强制取消"
	now := time.Now()
	task.EndTime = &now

	logrus.Infof("任务已强制取消: %s", taskID)
	return true
}

// RegisterBrowser 注册任务的浏览器实例
func (tm *TaskManager) RegisterBrowser(taskID string, browser *XiaohongshuBrowser) {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()
	tm.browsers[taskID] = browser
	logrus.Infof("注册任务 %s 的浏览器实例", taskID)
}

// UnregisterBrowser 取消注册任务的浏览器实例
func (tm *TaskManager) UnregisterBrowser(taskID string) {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()
	delete(tm.browsers, taskID)
	logrus.Infof("取消注册任务 %s 的浏览器实例", taskID)
}

// GetTask 获取任务
func (tm *TaskManager) GetTask(taskID string) (*Task, bool) {
	tm.mutex.RLock()
	defer tm.mutex.RUnlock()

	task, exists := tm.tasks[taskID]
	if !exists {
		return nil, false
	}

	// 更新持续时间
	tm.updateTaskDuration(task)
	return task, true
}

// GetAllTasks 获取所有任务
func (tm *TaskManager) GetAllTasks() []*Task {
	tm.mutex.RLock()
	defer tm.mutex.RUnlock()

	tasks := make([]*Task, 0, len(tm.tasks))
	for _, task := range tm.tasks {
		tm.updateTaskDuration(task)
		tasks = append(tasks, task)
	}
	return tasks
}

// UpdateTaskStatus 更新任务状态
func (tm *TaskManager) UpdateTaskStatus(taskID string, status TaskStatus, progress string) {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	task, exists := tm.tasks[taskID]
	if !exists {
		return
	}

	task.Status = status
	task.Progress = progress

	if status == TaskStatusRunning && task.StartTime.IsZero() {
		task.StartTime = time.Now()
	}

	if status == TaskStatusCompleted || status == TaskStatusFailed || status == TaskStatusCancelled {
		now := time.Now()
		task.EndTime = &now

		// 清理取消函数和浏览器实例
		if cancelFunc, ok := tm.cancelFuncs[taskID]; ok {
			cancelFunc()
			delete(tm.cancelFuncs, taskID)
		}
		delete(tm.browsers, taskID)
	}

	logrus.Infof("任务状态更新: %s -> %s: %s", taskID, status, progress)
}

// SetTaskResult 设置任务结果
func (tm *TaskManager) SetTaskResult(taskID string, result interface{}) {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	task, exists := tm.tasks[taskID]
	if !exists {
		return
	}

	task.Result = result
	task.Status = TaskStatusCompleted
	task.Progress = "任务执行完成"
	now := time.Now()
	task.EndTime = &now

	// 清理取消函数和浏览器实例
	if cancelFunc, ok := tm.cancelFuncs[taskID]; ok {
		cancelFunc()
		delete(tm.cancelFuncs, taskID)
	}
	delete(tm.browsers, taskID)

	logrus.Infof("任务完成: %s", taskID)
}

// SetTaskError 设置任务错误
func (tm *TaskManager) SetTaskError(taskID string, err error) {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	task, exists := tm.tasks[taskID]
	if !exists {
		return
	}

	task.Error = err.Error()
	task.Status = TaskStatusFailed
	task.Progress = "任务执行失败"
	now := time.Now()
	task.EndTime = &now

	// 清理取消函数和浏览器实例
	if cancelFunc, ok := tm.cancelFuncs[taskID]; ok {
		cancelFunc()
		delete(tm.cancelFuncs, taskID)
	}
	delete(tm.browsers, taskID)

	logrus.Errorf("任务失败: %s, 错误: %v", taskID, err)
}

// AddTaskLog 添加任务日志
func (tm *TaskManager) AddTaskLog(taskID string, message string) {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	task, exists := tm.tasks[taskID]
	if !exists {
		return
	}

	logMessage := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), message)
	task.LogMessages = append(task.LogMessages, logMessage)

	// 限制日志数量，避免内存泄漏
	if len(task.LogMessages) > 100 {
		task.LogMessages = task.LogMessages[len(task.LogMessages)-100:]
	}
}

// DeleteTask 删除任务
func (tm *TaskManager) DeleteTask(taskID string) bool {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	task, exists := tm.tasks[taskID]
	if exists {
		// 如果任务正在运行，先取消它
		if task.Status == TaskStatusRunning || task.Status == TaskStatusPending {
			// 强制停止浏览器实例
			if browser, ok := tm.browsers[taskID]; ok {
				browser.ForceStop()
			}
			if cancelFunc, ok := tm.cancelFuncs[taskID]; ok {
				cancelFunc()
			}
		}

		delete(tm.tasks, taskID)
		delete(tm.cancelFuncs, taskID)
		delete(tm.browsers, taskID)
		logrus.Infof("删除任务: %s", taskID)
		return true
	}
	return false
}

// updateTaskDuration 更新任务持续时间（内部方法，需要调用方持有锁）
func (tm *TaskManager) updateTaskDuration(task *Task) {
	if task.Status == TaskStatusRunning || task.Status == TaskStatusCompleted || task.Status == TaskStatusFailed || task.Status == TaskStatusCancelled {
		var endTime time.Time
		if task.EndTime != nil {
			endTime = *task.EndTime
		} else {
			endTime = time.Now()
		}
		duration := endTime.Sub(task.StartTime)
		task.Duration = duration.String()
		task.DurationSec = duration.Seconds()
	}
}

// startCleanup 启动定期清理
func (tm *TaskManager) startCleanup() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		tm.cleanupOldTasks()
	}
}

// cleanupOldTasks 清理旧任务
func (tm *TaskManager) cleanupOldTasks() {
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	cutoff := time.Now().Add(-2 * time.Hour) // 保留2小时内的任务
	count := 0

	for taskID, task := range tm.tasks {
		if task.StartTime.Before(cutoff) {
			// 清理取消函数和浏览器实例
			if cancelFunc, ok := tm.cancelFuncs[taskID]; ok {
				cancelFunc()
				delete(tm.cancelFuncs, taskID)
			}
			delete(tm.browsers, taskID)
			delete(tm.tasks, taskID)
			count++
		}
	}

	if count > 0 {
		logrus.Infof("清理了 %d 个旧任务", count)
	}
}
