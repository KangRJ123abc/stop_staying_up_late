package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Config 存储程序配置
// 配置文件允许用户自定义提醒时间和关机时间
type Config struct {
	// ReminderHour 提醒小时（默认23）
	ReminderHour int `json:"reminderHour"`
	// ReminderMinute 提醒分钟（默认0）
	ReminderMinute int `json:"reminderMinute"`
	// ShutdownHour 关机小时（默认23）
	ShutdownHour int `json:"shutdownHour"`
	// ShutdownMinute 关机分钟（默认30）
	ShutdownMinute int `json:"shutdownMinute"`
}

var (
	// config 全局配置
	config Config
	// stateMu 保护运行时状态
	stateMu sync.Mutex
	// hasRemindedToday 今天是否已经提醒过
	hasRemindedToday bool
	// shutdownCancelled 关机是否被取消
	shutdownCancelled bool
	// shutdownTriggeredToday 今天是否已经触发过关机流程
	shutdownTriggeredToday bool
	// todayDate 今天的日期（用于重置每日状态）
	todayDate string
)

// 常量定义
const (
	configFileName           = "config.json"
	shutdownCountdownSeconds = 30

	// Windows API 常量
	MB_OK              = 0x00000000
	MB_OKCANCEL        = 0x00000001
	MB_YESNO           = 0x00000004
	MB_ICONWARNING     = 0x00000030
	MB_ICONINFORMATION = 0x00000040
	MB_ICONQUESTION    = 0x00000020
	MB_ICONERROR       = 0x00000010
	MB_SYSTEMMODAL     = 0x00001000

	IDOK     = 1
	IDCANCEL = 2
	IDYES    = 6
	IDNO     = 7

	ERROR_ALREADY_EXISTS = 183
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procMessageBoxW  = user32.NewProc("MessageBoxW")
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procCloseHandle  = kernel32.NewProc("CloseHandle")
)

func main() {
	// 设置当前目录为程序所在目录
	setWorkingDir()

	// 确保程序只运行一个实例
	releaseSingleInstance := ensureSingleInstance()
	if releaseSingleInstance != nil {
		defer releaseSingleInstance()
	}

	// 加载配置
	loadConfig()

	// 打印启动信息
	printStartupInfo()

	// 启动定时检查
	startScheduler()
}

// defaultConfig 返回默认配置
func defaultConfig() Config {
	return Config{
		ReminderHour:   23,
		ReminderMinute: 0,
		ShutdownHour:   23,
		ShutdownMinute: 30,
	}
}

// setWorkingDir 设置工作目录为程序所在目录
// 这样无论从哪里启动程序，都能正确找到配置文件
func setWorkingDir() {
	execPath, err := os.Executable()
	if err != nil {
		fmt.Printf("获取程序路径失败: %v\n", err)
		return
	}
	execDir := filepath.Dir(execPath)
	if err := os.Chdir(execDir); err != nil {
		fmt.Printf("切换工作目录失败: %v\n", err)
	}
}

// ensureSingleInstance 确保程序只运行一个实例
func ensureSingleInstance() func() {
	if runtime.GOOS != "windows" {
		return nil
	}

	mutexName, err := syscall.UTF16PtrFromString("Global\\stop_staying_up_late_single_instance")
	if err != nil {
		fmt.Printf("创建单实例名称失败: %v\n", err)
		return nil
	}

	handle, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	if handle == 0 {
		fmt.Printf("创建单实例互斥锁失败: %v\n", callErr)
		return nil
	}

	if errno, ok := callErr.(syscall.Errno); ok && errno == ERROR_ALREADY_EXISTS {
		fmt.Println("程序已在运行，本次启动将退出")
		procCloseHandle.Call(handle)
		os.Exit(0)
	}

	return func() {
		procCloseHandle.Call(handle)
	}
}

// loadConfig 加载配置文件
// 如果配置文件不存在，则创建默认配置
func loadConfig() {
	defaults := defaultConfig()
	saveRequired := false

	// 检查配置文件是否存在
	if _, err := os.Stat(configFileName); os.IsNotExist(err) {
		// 配置文件不存在，创建默认配置
		config = defaults
		saveRequired = true
		fmt.Println("已创建默认配置文件 config.json")
	} else {
		// 读取配置文件
		data, err := os.ReadFile(configFileName)
		if err != nil {
			fmt.Printf("读取配置文件失败，已恢复默认配置: %v\n", err)
			config = defaults
			saveRequired = true
		} else {
			err = json.Unmarshal(data, &config)
			if err != nil {
				fmt.Printf("解析配置文件失败，已恢复默认配置: %v\n", err)
				config = defaults
				saveRequired = true
			}
		}
	}

	validatedConfig, warnings := validateConfig(config)
	config = validatedConfig
	if len(warnings) > 0 {
		saveRequired = true
		for _, warning := range warnings {
			fmt.Printf("配置修正: %s\n", warning)
		}
	}

	if saveRequired {
		saveConfig()
	}
}

// validateConfig 校验并修正配置
func validateConfig(cfg Config) (Config, []string) {
	defaults := defaultConfig()
	warnings := make([]string, 0)

	if cfg.ReminderHour < 0 || cfg.ReminderHour > 23 {
		warnings = append(warnings, fmt.Sprintf("reminderHour=%d 超出范围，已恢复为 %d", cfg.ReminderHour, defaults.ReminderHour))
		cfg.ReminderHour = defaults.ReminderHour
	}
	if cfg.ReminderMinute < 0 || cfg.ReminderMinute > 59 {
		warnings = append(warnings, fmt.Sprintf("reminderMinute=%d 超出范围，已恢复为 %d", cfg.ReminderMinute, defaults.ReminderMinute))
		cfg.ReminderMinute = defaults.ReminderMinute
	}
	if cfg.ShutdownHour < 0 || cfg.ShutdownHour > 23 {
		warnings = append(warnings, fmt.Sprintf("shutdownHour=%d 超出范围，已恢复为 %d", cfg.ShutdownHour, defaults.ShutdownHour))
		cfg.ShutdownHour = defaults.ShutdownHour
	}
	if cfg.ShutdownMinute < 0 || cfg.ShutdownMinute > 59 {
		warnings = append(warnings, fmt.Sprintf("shutdownMinute=%d 超出范围，已恢复为 %d", cfg.ShutdownMinute, defaults.ShutdownMinute))
		cfg.ShutdownMinute = defaults.ShutdownMinute
	}

	if timeToMinutes(cfg.ReminderHour, cfg.ReminderMinute) >= timeToMinutes(cfg.ShutdownHour, cfg.ShutdownMinute) {
		warnings = append(warnings,
			fmt.Sprintf("提醒时间 %s 必须早于关机时间 %s，已恢复默认配置",
				formatClock(cfg.ReminderHour, cfg.ReminderMinute),
				formatClock(cfg.ShutdownHour, cfg.ShutdownMinute),
			),
		)
		cfg = defaults
	}

	return cfg, warnings
}

// timeToMinutes 将时分转换为当天总分钟数
func timeToMinutes(hour, minute int) int {
	return hour*60 + minute
}

// formatClock 格式化时间显示
func formatClock(hour, minute int) string {
	return fmt.Sprintf("%02d:%02d", hour, minute)
}

// saveConfig 保存配置到文件
func saveConfig() {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		fmt.Printf("序列化配置失败: %v\n", err)
		return
	}
	err = os.WriteFile(configFileName, data, 0644)
	if err != nil {
		fmt.Printf("保存配置文件失败: %v\n", err)
	}
}

// printStartupInfo 打印启动信息
func printStartupInfo() {
	fmt.Println("====================================")
	fmt.Println("  停止熬夜助手 - stop_staying_up_late")
	fmt.Println("====================================")
	fmt.Printf("提醒时间: %02d:%02d\n", config.ReminderHour, config.ReminderMinute)
	fmt.Printf("关机时间: %02d:%02d\n", config.ShutdownHour, config.ShutdownMinute)
	fmt.Println("------------------------------------")
	fmt.Println("程序已启动，将在指定时间执行任务")
	fmt.Println("按 Ctrl+C 退出程序")
	fmt.Println("====================================")
}

// startScheduler 启动定时调度器
// 每分钟检查一次是否需要执行任务
func startScheduler() {
	// 立即执行一次检查
	checkAndExecute()

	// 每分钟检查一次
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			checkAndExecute()
		}
	}
}

// checkAndExecute 检查时间并执行相应任务
func checkAndExecute() {
	now := time.Now()
	currentDate := now.Format("2006-01-02")
	currentHour := now.Hour()
	currentMinute := now.Minute()
	var reminderDue bool
	var shutdownDue bool

	stateMu.Lock()
	// 如果日期变了，重置每日状态
	if currentDate != todayDate {
		todayDate = currentDate
		hasRemindedToday = false
		shutdownCancelled = false
		shutdownTriggeredToday = false
		fmt.Printf("\n[%s] 新的一天开始，重置状态\n", currentDate)
	}

	// 检查是否需要提醒
	if !hasRemindedToday && currentHour == config.ReminderHour && currentMinute == config.ReminderMinute {
		hasRemindedToday = true
		reminderDue = true
	}

	// 检查是否需要关机，且未被取消、未重复触发
	if !shutdownCancelled && !shutdownTriggeredToday && currentHour == config.ShutdownHour && currentMinute == config.ShutdownMinute {
		shutdownTriggeredToday = true
		shutdownDue = true
	}
	stateMu.Unlock()

	if reminderDue {
		go showReminder()
	}
	if shutdownDue {
		go performShutdown()
	}
}

// showReminder 显示提醒窗口
// 使用 Windows MessageBox API 弹出提醒
func showReminder() {
	title := "⏰ 停止熬夜提醒"
	message := fmt.Sprintf("现在是 %s，该准备休息了！\n\n", formatClock(config.ReminderHour, config.ReminderMinute)) +
		fmt.Sprintf("请在 %s 前保存好所有工作，\n", formatClock(config.ShutdownHour, config.ShutdownMinute)) +
		"系统将自动关机。\n\n" +
		"点击【确定】关闭此提醒。\n" +
		"如果需要取消关机，请在关机提示框中点击【是】。"

	fmt.Printf("\n[%s] 显示提醒窗口\n", time.Now().Format("2006-01-02 15:04:05"))

	// 使用 Windows MessageBox
	showMessageBox(title, message, MB_OK|MB_ICONWARNING|MB_SYSTEMMODAL)
}

// showMessageBox 显示 Windows 消息框
// 参数: 标题, 消息, 消息框类型
func showMessageBox(title, message string, flags uint32) int {
	if runtime.GOOS != "windows" {
		fmt.Printf("[非Windows系统] %s: %s\n", title, message)
		return 0
	}

	titlePtr, _ := syscall.UTF16PtrFromString(title)
	messagePtr, _ := syscall.UTF16PtrFromString(message)

	ret, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(messagePtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(flags),
	)
	return int(ret)
}

// showCancelDialog 显示取消关机对话框
// 返回用户的选择结果
func showCancelDialog() bool {
	title := "⚠️ 即将自动关机"
	message := fmt.Sprintf("当前时间已到 %s。\n", formatClock(config.ShutdownHour, config.ShutdownMinute)) +
		fmt.Sprintf("系统已安排在 %d 秒后自动关机！\n\n", shutdownCountdownSeconds) +
		"是否取消本次关机？\n\n" +
		"点击【是】取消关机\n" +
		"点击【否】保持关机计划"

	result := showMessageBox(title, message, MB_YESNO|MB_ICONWARNING|MB_SYSTEMMODAL)

	// IDYES = 6, IDNO = 7
	return result == IDYES
}

// performShutdown 执行关机操作
// 先安排系统关机，再允许用户在倒计时内取消
func performShutdown() {
	fmt.Printf("\n[%s] 准备执行自动关机流程...\n", time.Now().Format("2006-01-02 15:04:05"))

	if err := scheduleShutdown(); err != nil {
		fmt.Printf("安排关机失败: %v\n", err)
		resetShutdownTrigger()
		showMessageBox("错误",
			"关机命令执行失败，请手动关机。\n"+
				"错误信息: "+err.Error(),
			MB_OK|MB_ICONERROR)
		return
	}

	fmt.Printf("[%s] 已安排 %d 秒后自动关机\n", time.Now().Format("2006-01-02 15:04:05"), shutdownCountdownSeconds)

	// 显示取消对话框
	if showCancelDialog() {
		if err := abortShutdown(); err != nil {
			fmt.Printf("取消关机失败: %v\n", err)
			showMessageBox("错误",
				"取消关机失败，请尽快手动执行 shutdown /a。\n"+
					"错误信息: "+err.Error(),
				MB_OK|MB_ICONERROR)
			return
		}

		stateMu.Lock()
		shutdownCancelled = true
		stateMu.Unlock()
		fmt.Println("用户取消了关机")

		// 显示已取消的消息
		time.Sleep(500 * time.Millisecond)
		showMessageBox("✓ 已取消关机",
			"关机已取消，您可以继续工作。\n\n"+
				"注意：此取消仅对今天的关机有效，\n"+
				"明天仍会按照设定时间提醒和关机。",
			MB_OK|MB_ICONINFORMATION)
		return
	}

	// 用户没有取消，保持已安排的关机计划
	fmt.Println("用户未取消关机，系统将按计划自动关机")
}

// scheduleShutdown 安排系统在倒计时后关机
func scheduleShutdown() error {
	cmd := exec.Command(
		"shutdown",
		"/s",
		"/t",
		fmt.Sprintf("%d", shutdownCountdownSeconds),
		"/f",
		"/c",
		"stop_staying_up_late: 按计划自动关机，晚安！",
	)
	return cmd.Run()
}

// abortShutdown 取消已经安排的关机
func abortShutdown() error {
	cmd := exec.Command("shutdown", "/a")
	return cmd.Run()
}

// resetShutdownTrigger 在关机流程失败时重置触发状态
func resetShutdownTrigger() {
	stateMu.Lock()
	shutdownTriggeredToday = false
	stateMu.Unlock()
}
