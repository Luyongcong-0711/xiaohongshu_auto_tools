// 全局变量
let ws = null;
let currentTaskId = null;
let currentBrowseLikeTaskId = null;  // 当前浏览点赞任务ID
let currentCommentTaskId = null;     // 当前评论任务ID
let currentOperations = new Set(); // 跟踪当前运行的操作

// 页面加载完成后初始化
document.addEventListener('DOMContentLoaded', function() {
    initWebSocket();
    initEventListeners();
    initTheme();
    refreshTasks();
    
    // 定期刷新任务状态
    setInterval(refreshTasks, 5000);
});

// 初始化WebSocket连接
function initWebSocket() {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${protocol}//${window.location.host}/ws`;
    
    try {
        ws = new WebSocket(wsUrl);
        
        ws.onopen = function() {
            updateConnectionStatus('已连接', 'success');
            updateWSStatus('已连接', 'success');
            addLogMessage('info', 'WebSocket连接成功');
        };
        
        ws.onmessage = function(event) {
            try {
                const data = JSON.parse(event.data);
                addLogMessage(data.type, data.message);
            } catch (e) {
                console.error('解析WebSocket消息失败:', e);
            }
        };
        
        ws.onclose = function() {
            updateConnectionStatus('已断开', 'danger');
            updateWSStatus('已断开', 'danger');
            addLogMessage('warning', 'WebSocket连接断开，5秒后重连...');
            
            // 5秒后重连
            setTimeout(initWebSocket, 5000);
        };
        
        ws.onerror = function(error) {
            updateConnectionStatus('连接错误', 'danger');
            updateWSStatus('连接错误', 'danger');
            addLogMessage('error', 'WebSocket连接错误');
        };
        
    } catch (e) {
        updateConnectionStatus('连接失败', 'danger');
        updateWSStatus('连接失败', 'danger');
        addLogMessage('error', 'WebSocket初始化失败');
    }
}

// 初始化事件监听器
function initEventListeners() {
    // 检查登录状态
    document.getElementById('checkLoginBtn').addEventListener('click', checkLoginStatus);
    
    // 发布内容
    // 删除了内容发布功能的事件监听
    
    // 获取Feeds
    document.getElementById('getFeedsBtn').addEventListener('click', getFeeds);
    
    // 搜索内容
    document.getElementById('searchForm').addEventListener('submit', handleSearch);
    
    // 浏览和点赞
    document.getElementById('browseLikeForm').addEventListener('submit', handleBrowseLike);
    
    // 评论文章
    document.getElementById('commentForm').addEventListener('submit', handleComment);
    
    // 任务管理
    document.getElementById('refreshTasksBtn').addEventListener('click', refreshTasks);
    document.getElementById('clearCompletedBtn').addEventListener('click', clearCompletedTasks);
    
    // 清空日志
    document.getElementById('clearLogBtn').addEventListener('click', clearLog);
    
    // 删除任务
    document.getElementById('deleteTaskBtn').addEventListener('click', deleteCurrentTask);
    
    // 主题切换
    document.getElementById('themeToggle').addEventListener('click', toggleTheme);
    
    // 强制停止
    document.getElementById('forceStopBtn').addEventListener('click', forceStopOperations);
    
    // 功能特定的取消按钮
    document.getElementById('cancelBrowseLikeBtn').addEventListener('click', cancelCurrentBrowseLikeTask);
    document.getElementById('cancelCommentBtn').addEventListener('click', cancelCurrentCommentTask);
    
    // 紧急刷新按钮
    document.getElementById('emergencyRefreshBtn').addEventListener('click', function() {
        if (confirm('确定要立即刷新页面吗？这将停止所有正在进行的操作。')) {
            location.reload();
        }
    });
}

// 更新连接状态
function updateConnectionStatus(text, type) {
    const statusEl = document.getElementById('connectionStatus');
    statusEl.textContent = text;
    statusEl.className = `badge bg-${type}`;
}

// 更新WebSocket状态
function updateWSStatus(text, type) {
    const statusEl = document.getElementById('wsStatus');
    statusEl.textContent = text;
    statusEl.className = `badge bg-${type}`;
}

// 添加日志消息
function addLogMessage(type, message) {
    const logContainer = document.getElementById('logContainer');
    const logMessage = document.createElement('div');
    logMessage.className = 'log-message';
    
    const timestamp = new Date().toLocaleTimeString();
    const typeIcon = getTypeIcon(type);
    
    logMessage.innerHTML = `<span class="text-muted">[${timestamp}]</span> ${typeIcon} ${message}`;
    
    logContainer.appendChild(logMessage);
    logContainer.scrollTop = logContainer.scrollHeight;
    
    // 限制日志数量
    const messages = logContainer.querySelectorAll('.log-message');
    if (messages.length > 100) {
        messages[0].remove();
    }
}

// 获取类型图标
function getTypeIcon(type) {
    const icons = {
        'info': '<i class="bi bi-info-circle text-info"></i>',
        'success': '<i class="bi bi-check-circle text-success"></i>',
        'warning': '<i class="bi bi-exclamation-triangle text-warning"></i>',
        'error': '<i class="bi bi-x-circle text-danger"></i>',
        'progress': '<i class="bi bi-arrow-right text-primary"></i>'
    };
    return icons[type] || '<i class="bi bi-circle text-secondary"></i>';
}

// 清空日志
function clearLog() {
    const logContainer = document.getElementById('logContainer');
    logContainer.innerHTML = '<div class="log-message text-muted">日志已清空</div>';
}

// 显示加载状态
function showLoading(buttonId, text = '处理中...') {
    const btn = document.getElementById(buttonId);
    const originalText = btn.innerHTML;
    btn.innerHTML = `<span class="spinner-border spinner-border-sm me-2"></span>${text}`;
    btn.disabled = true;
    return originalText;
}

// 隐藏加载状态
function hideLoading(buttonId, originalText) {
    const btn = document.getElementById(buttonId);
    btn.innerHTML = originalText;
    btn.disabled = false;
}

// 显示结果
function showResult(containerId, result, isError = false) {
    const container = document.getElementById(containerId);
    const alertClass = isError ? 'alert-danger' : 'alert-success';
    const icon = isError ? 'bi-x-circle' : 'bi-check-circle';
    
    let content;
    if (typeof result === 'string') {
        content = result;
    } else {
        content = `<pre>${JSON.stringify(result, null, 2)}</pre>`;
    }
    
    container.innerHTML = `
        <div class="alert ${alertClass}">
            <i class="bi ${icon}"></i> ${content}
        </div>
    `;
}

// API调用封装
async function apiCall(url, method = 'GET', data = null) {
    const options = {
        method: method,
        headers: {
            'Content-Type': 'application/json',
        }
    };
    
    if (data) {
        options.body = JSON.stringify(data);
    }
    
    try {
        const response = await fetch(url, options);
        const result = await response.json();
        
        if (!response.ok) {
            throw new Error(result.error || '请求失败');
        }
        
        return result;
    } catch (error) {
        throw error;
    }
}

// 检查登录状态
async function checkLoginStatus() {
    const operationId = 'login-check-' + Date.now();
    addCurrentOperation(operationId);
    
    const originalText = showLoading('checkLoginBtn', '检查中...');
    
    try {
        const result = await apiCall('/api/login/check', 'POST');
        showResult('loginResult', result);
        addLogMessage('success', '登录状态检查完成');
    } catch (error) {
        showResult('loginResult', error.message, true);
        addLogMessage('error', `登录状态检查失败: ${error.message}`);
    } finally {
        hideLoading('checkLoginBtn', originalText);
        removeCurrentOperation(operationId);
    }
}

// 删除了发布内容相关功能

// 获取Feeds
async function getFeeds() {
    const operationId = 'feeds-' + Date.now();
    addCurrentOperation(operationId);
    
    const originalText = showLoading('getFeedsBtn', '获取中...');
    
    try {
        const result = await apiCall('/api/feeds');
        showResult('feedsResult', result);
        addLogMessage('success', `获取到 ${result.count || 0} 个Feeds`);
    } catch (error) {
        showResult('feedsResult', error.message, true);
        addLogMessage('error', `获取Feeds失败: ${error.message}`);
    } finally {
        hideLoading('getFeedsBtn', originalText);
        removeCurrentOperation(operationId);
    }
}

// 处理搜索
async function handleSearch(event) {
    event.preventDefault();
    
    const operationId = 'search-' + Date.now();
    addCurrentOperation(operationId);
    
    const keyword = document.getElementById('searchKeyword').value;
    const submitBtn = document.querySelector('#searchForm button[type="submit"]');
    const originalText = submitBtn.innerHTML;
    
    submitBtn.innerHTML = '<span class="spinner-border spinner-border-sm me-2"></span>搜索中...';
    submitBtn.disabled = true;
    
    try {
        const result = await apiCall('/api/search', 'POST', { keyword: keyword });
        showResult('searchResult', result);
        addLogMessage('success', `搜索完成，找到 ${result.count || 0} 个结果`);
    } catch (error) {
        showResult('searchResult', error.message, true);
        addLogMessage('error', `搜索失败: ${error.message}`);
    } finally {
        submitBtn.innerHTML = originalText;
        submitBtn.disabled = false;
        removeCurrentOperation(operationId);
    }
}

// 处理浏览和点赞
async function handleBrowseLike(event) {
    event.preventDefault();
    
    const operationId = 'browse-like-' + Date.now();
    addCurrentOperation(operationId);
    
    const count = parseInt(document.getElementById('browseCount').value);
    const mode = document.getElementById('executeMode').value;
    const submitBtn = document.querySelector('#browseLikeForm button[type="submit"]');
    const originalText = submitBtn.innerHTML;
    
    submitBtn.innerHTML = '<span class="spinner-border spinner-border-sm me-2"></span>执行中...';
    submitBtn.disabled = true;
    
    try {
        const result = await apiCall('/api/browse-like', 'POST', { 
            count: count, 
            mode: mode 
        });
        
        if (mode === 'async') {
            addLogMessage('success', `异步任务已启动，任务ID: ${result.task_id}`);
            // 保存任务ID并显示控制区域
            currentBrowseLikeTaskId = result.task_id;
            showBrowseLikeControls();
            // 刷新任务列表
            setTimeout(refreshTasks, 1000);
        } else {
            addLogMessage('success', '浏览和点赞操作完成');
        }
        
    } catch (error) {
        addLogMessage('error', `浏览和点赞失败: ${error.message}`);
    } finally {
        submitBtn.innerHTML = originalText;
        submitBtn.disabled = false;
        removeCurrentOperation(operationId);
    }
}

// 刷新任务列表
async function refreshTasks() {
    try {
        const result = await apiCall('/api/tasks');
        displayTasks(result.tasks || []);
    } catch (error) {
        console.error('刷新任务失败:', error);
    }
}

// 显示任务列表
function displayTasks(tasks) {
    const container = document.getElementById('tasksContainer');
    
    // 检查当前任务状态，自动隐藏已完成任务的控制区域
    checkAndHideCompletedTaskControls(tasks);
    
    if (tasks.length === 0) {
        container.innerHTML = '<div class="col-12"><div class="alert alert-info">暂无任务</div></div>';
        return;
    }
    
    container.innerHTML = tasks.map(task => `
        <div class="col-md-6 col-lg-4 mb-3">
            <div class="card task-card h-100">
                <div class="card-header d-flex justify-content-between align-items-center">
                    <small class="text-muted">${task.type}</small>
                    <span class="badge bg-${getStatusColor(task.status)}">${getStatusText(task.status)}</span>
                </div>
                <div class="card-body">
                    <h6 class="card-title">${task.id}</h6>
                    <p class="card-text">
                        <small class="text-muted">${task.progress}</small>
                    </p>
                    ${task.duration ? `<p class="card-text"><small>耗时: ${task.duration}</small></p>` : ''}
                </div>
                <div class="card-footer">
                    <button class="btn btn-sm btn-outline-primary" onclick="showTaskDetail('${task.id}')">
                        <i class="bi bi-eye"></i> 查看详情
                    </button>
                    ${task.status === 'running' || task.status === 'pending' ? 
                        `<button class="btn btn-sm btn-outline-warning ms-2" onclick="cancelTask('${task.id}')">
                            <i class="bi bi-stop"></i> 取消
                        </button>` : ''
                    }
                    ${task.status === 'completed' || task.status === 'failed' || task.status === 'cancelled' ? 
                        `<button class="btn btn-sm btn-outline-danger ms-2" onclick="deleteTask('${task.id}')">
                            <i class="bi bi-trash"></i> 删除
                        </button>` : ''
                    }
                </div>
            </div>
        </div>
    `).join('');
}

// 获取状态颜色
function getStatusColor(status) {
    const colors = {
        'pending': 'secondary',
        'running': 'primary',
        'completed': 'success',
        'failed': 'danger',
        'cancelled': 'warning'
    };
    return colors[status] || 'secondary';
}

// 获取状态文本
function getStatusText(status) {
    const texts = {
        'pending': '等待中',
        'running': '运行中',
        'completed': '已完成',
        'failed': '失败',
        'cancelled': '已取消'
    };
    return texts[status] || status;
}

// 显示任务详情
async function showTaskDetail(taskId) {
    try {
        const result = await apiCall(`/api/tasks/${taskId}`);
        const task = result.task;
        
        currentTaskId = taskId;
        
        const content = `
            <div class="row">
                <div class="col-md-6">
                    <h6>基本信息</h6>
                    <table class="table table-sm">
                        <tr><td>任务ID</td><td>${task.id}</td></tr>
                        <tr><td>类型</td><td>${task.type}</td></tr>
                        <tr><td>状态</td><td><span class="badge bg-${getStatusColor(task.status)}">${getStatusText(task.status)}</span></td></tr>
                        <tr><td>开始时间</td><td>${new Date(task.start_time).toLocaleString()}</td></tr>
                        ${task.end_time ? `<tr><td>结束时间</td><td>${new Date(task.end_time).toLocaleString()}</td></tr>` : ''}
                        ${task.duration ? `<tr><td>耗时</td><td>${task.duration}</td></tr>` : ''}
                    </table>
                </div>
                <div class="col-md-6">
                    <h6>参数</h6>
                    <pre class="bg-light p-2 rounded">${JSON.stringify(task.parameters, null, 2)}</pre>
                </div>
            </div>
            
            ${task.result ? `
                <div class="mt-3">
                    <h6>执行结果</h6>
                    <pre class="bg-light p-2 rounded">${JSON.stringify(task.result, null, 2)}</pre>
                </div>
            ` : ''}
            
            ${task.error ? `
                <div class="mt-3">
                    <h6>错误信息</h6>
                    <div class="alert alert-danger">${task.error}</div>
                </div>
            ` : ''}
            
            ${task.log_messages && task.log_messages.length > 0 ? `
                <div class="mt-3">
                    <h6>执行日志</h6>
                    <div class="log-container" style="max-height: 200px;">
                        ${task.log_messages.map(log => `<div class="log-message">${log}</div>`).join('')}
                    </div>
                </div>
            ` : ''}
        `;
        
        document.getElementById('taskDetailContent').innerHTML = content;
        
        // 显示模态框
        const modal = new bootstrap.Modal(document.getElementById('taskDetailModal'));
        modal.show();
        
    } catch (error) {
        addLogMessage('error', `获取任务详情失败: ${error.message}`);
    }
}

// 删除任务
async function deleteTask(taskId) {
    if (!confirm('确定要删除这个任务吗？')) {
        return;
    }
    
    try {
        await apiCall(`/api/tasks/${taskId}`, 'DELETE');
        addLogMessage('success', `任务 ${taskId} 已删除`);
        refreshTasks();
    } catch (error) {
        addLogMessage('error', `删除任务失败: ${error.message}`);
    }
}

// 删除当前任务（模态框中）
function deleteCurrentTask() {
    if (currentTaskId) {
        deleteTask(currentTaskId);
        // 关闭模态框
        const modal = bootstrap.Modal.getInstance(document.getElementById('taskDetailModal'));
        modal.hide();
        currentTaskId = null;
    }
}

// 取消任务
async function cancelTask(taskId) {
    if (!confirm('确定要取消这个任务吗？正在执行的操作会被强制中断。')) {
        return;
    }
    
    try {
        const result = await apiCall(`/api/tasks/${taskId}/cancel`, 'POST');
        addLogMessage('warning', result.message || `任务 ${taskId} 已强制取消`);
        
        // 显示额外选项
        setTimeout(() => {
            if (confirm('如果小红书网页仍在执行操作，建议刷新页面来彻底停止所有操作。是否立即刷新？')) {
                location.reload();
            }
        }, 2000);
        
        refreshTasks();
    } catch (error) {
        addLogMessage('error', `取消任务失败: ${error.message}`);
        
        // 如果API调用失败，提供强制刷新选项
        if (confirm('取消任务失败，可能需要刷新页面来强制停止所有操作。是否立即刷新？')) {
            location.reload();
        }
    }
}

// 清理已完成任务
async function clearCompletedTasks() {
    if (!confirm('确定要清理所有已完成和失败的任务吗？')) {
        return;
    }
    
    try {
        const result = await apiCall('/api/tasks');
        const completedTasks = result.tasks.filter(task => 
            task.status === 'completed' || task.status === 'failed'
        );
        
        for (const task of completedTasks) {
            await apiCall(`/api/tasks/${task.id}`, 'DELETE');
        }
        
        addLogMessage('success', `清理了 ${completedTasks.length} 个已完成的任务`);
        refreshTasks();
    } catch (error) {
        addLogMessage('error', `清理任务失败: ${error.message}`);
    }
}

// ========== 主题切换功能 ==========

// 初始化主题
function initTheme() {
    // 从localStorage获取保存的主题，默认为深色模式
    const savedTheme = localStorage.getItem('theme') || 'dark';
    setTheme(savedTheme);
}

// 切换主题
function toggleTheme() {
    const currentTheme = document.documentElement.getAttribute('data-bs-theme');
    const newTheme = currentTheme === 'dark' ? 'light' : 'dark';
    setTheme(newTheme);
    addLogMessage('info', `已切换到${newTheme === 'dark' ? '深色' : '浅色'}模式`);
}

// 设置主题
function setTheme(theme) {
    document.documentElement.setAttribute('data-bs-theme', theme);
    localStorage.setItem('theme', theme);
    
    const themeIcon = document.getElementById('themeIcon');
    if (theme === 'dark') {
        themeIcon.className = 'bi bi-sun-fill';
    } else {
        themeIcon.className = 'bi bi-moon-fill';
    }
}

// ========== 强制停止功能 ==========

// 显示强制停止按钮
function showForceStopBtn() {
    document.getElementById('forceStopBtn').style.display = 'block';
}

// 隐藏强制停止按钮
function hideForceStopBtn() {
    if (currentOperations.size === 0) {
        document.getElementById('forceStopBtn').style.display = 'none';
    }
}

// 添加当前操作
function addCurrentOperation(operationId) {
    currentOperations.add(operationId);
    showForceStopBtn();
    addLogMessage('info', `操作 ${operationId} 已开始`);
}

// 移除当前操作
function removeCurrentOperation(operationId) {
    currentOperations.delete(operationId);
    hideForceStopBtn();
    addLogMessage('info', `操作 ${operationId} 已结束`);
}

// 强制停止所有操作
function forceStopOperations() {
    if (!confirm('确定要强制停止所有正在进行的操作吗？这可能会导致数据不完整。')) {
        return;
    }
    
    addLogMessage('warning', '正在强制停止所有操作...');
    
    // 停止所有当前操作
    currentOperations.forEach(operationId => {
        addLogMessage('warning', `强制停止操作: ${operationId}`);
    });
    
    // 清空操作列表
    currentOperations.clear();
    hideForceStopBtn();
    
    // 重新加载页面以确保所有操作都停止
    setTimeout(() => {
        if (confirm('为了确保所有操作完全停止，建议刷新页面。是否立即刷新？')) {
            location.reload();
        }
    }, 1000);
    
    addLogMessage('success', '所有操作已强制停止');
}

// ========== 功能特定的任务控制 ==========

// 取消当前浏览点赞任务
async function cancelCurrentBrowseLikeTask() {
    if (currentBrowseLikeTaskId) {
        try {
            const result = await apiCall(`/api/tasks/${currentBrowseLikeTaskId}/cancel`, 'POST');
            addLogMessage('warning', result.message || `浏览点赞任务已强制取消`);
            hideBrowseLikeControls();
            
            // 提供强制刷新选项
            setTimeout(() => {
                if (confirm('如果小红书网页仍在执行操作，点击确定刷新页面来彻底停止。')) {
                    location.reload();
                }
            }, 1500);
            
            refreshTasks();
        } catch (error) {
            addLogMessage('error', `取消浏览点赞任务失败: ${error.message}`);
            // 提供强制刷新选项
            if (confirm('取消任务失败，点击确定刷新页面来强制停止所有操作。')) {
                location.reload();
            }
        }
    }
}

// 取消当前评论任务
async function cancelCurrentCommentTask() {
    if (currentCommentTaskId) {
        try {
            const result = await apiCall(`/api/tasks/${currentCommentTaskId}/cancel`, 'POST');
            addLogMessage('warning', result.message || `评论任务已强制取消`);
            hideCommentControls();
            
            // 提供强制刷新选项
            setTimeout(() => {
                if (confirm('如果小红书网页仍在执行操作，点击确定刷新页面来彻底停止。')) {
                    location.reload();
                }
            }, 1500);
            
            refreshTasks();
        } catch (error) {
            addLogMessage('error', `取消评论任务失败: ${error.message}`);
            // 提供强制刷新选项
            if (confirm('取消任务失败，点击确定刷新页面来强制停止所有操作。')) {
                location.reload();
            }
        }
    }
}

// 显示浏览点赞控制区域
function showBrowseLikeControls() {
    document.getElementById('browseLikeControls').style.display = 'block';
    showEmergencyRefreshBtn();
}

// 隐藏浏览点赞控制区域
function hideBrowseLikeControls() {
    document.getElementById('browseLikeControls').style.display = 'none';
    currentBrowseLikeTaskId = null;
    checkAndHideEmergencyRefreshBtn();
}

// 显示评论控制区域
function showCommentControls() {
    document.getElementById('commentControls').style.display = 'block';
    showEmergencyRefreshBtn();
}

// 隐藏评论控制区域
function hideCommentControls() {
    document.getElementById('commentControls').style.display = 'none';
    currentCommentTaskId = null;
    checkAndHideEmergencyRefreshBtn();
}

// 显示紧急刷新按钮
function showEmergencyRefreshBtn() {
    document.getElementById('emergencyRefreshBtn').style.display = 'block';
}

// 检查并隐藏紧急刷新按钮
function checkAndHideEmergencyRefreshBtn() {
    // 如果没有活动任务，隐藏紧急刷新按钮
    if (!currentBrowseLikeTaskId && !currentCommentTaskId) {
        document.getElementById('emergencyRefreshBtn').style.display = 'none';
    }
}

// 检查并隐藏已完成任务的控制区域
function checkAndHideCompletedTaskControls(tasks) {
    // 检查浏览点赞任务
    if (currentBrowseLikeTaskId) {
        const task = tasks.find(t => t.id === currentBrowseLikeTaskId);
        if (task && (task.status === 'completed' || task.status === 'failed' || task.status === 'cancelled')) {
            hideBrowseLikeControls();
        }
    }
    
    // 检查评论任务
    if (currentCommentTaskId) {
        const task = tasks.find(t => t.id === currentCommentTaskId);
        if (task && (task.status === 'completed' || task.status === 'failed' || task.status === 'cancelled')) {
            hideCommentControls();
        }
    }
} 

// 处理评论文章
async function handleComment(event) {
    event.preventDefault();
    
    const operationId = 'comment-' + Date.now();
    addCurrentOperation(operationId);
    
    const count = parseInt(document.getElementById('commentCount').value);
    const searchTerm = document.getElementById('commentSearchTerm').value.trim();
    
    const originalText = document.querySelector('#commentForm button[type="submit"]').innerHTML;
    const submitBtn = document.querySelector('#commentForm button[type="submit"]');
    submitBtn.innerHTML = '<span class="spinner-border spinner-border-sm me-2"></span>评论中...';
    submitBtn.disabled = true;
    
    try {
        const result = await apiCall('/api/comment', 'POST', {
            count: count,
            search_term: searchTerm
        });
        
        if (result.task_id) {
            addLogMessage('success', `评论任务已启动: ${result.task_id}`);
            // 保存任务ID并显示控制区域
            currentCommentTaskId = result.task_id;
            showCommentControls();
            
            if (searchTerm) {
                addLogMessage('info', `将搜索 "${searchTerm}" 后对 ${count} 篇文章进行评论`);
            } else {
                addLogMessage('info', `将对主页 ${count} 篇文章进行评论`);
            }
            // 刷新任务列表
            refreshTasks();
        } else {
            addLogMessage('error', '启动评论任务失败');
        }
        
    } catch (error) {
        addLogMessage('error', `评论文章失败: ${error.message}`);
    } finally {
        submitBtn.innerHTML = originalText;
        submitBtn.disabled = false;
        removeCurrentOperation(operationId);
    }
} 