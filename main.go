package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	// hasRemindedToday 今天是否已经提醒过
	hasRemindedToday bool
	// shutdownCancelled 关机是否被取消
	shutdownCancelled bool
	// todayDate 今天的日期（用于重置每日状态）
	todayDate string
)

// 常量定义
const (
	configFileName = "config.json"

	// Windows API 常量
	MB_OK                = 0x00000000
	MB_OKCANCEL          = 0x00000001
	MB_YESNO             = 0x00000004
	MB_ICONWARNING       = 0x00000030
	MB_ICONINFORMATION   = 0x00000040
	MB_ICONQUESTION      = 0x00000020
	MB_ICONERROR         = 0x00000010
	MB_SYSTEMMODAL       = 0x00001000

	IDOK     = 1
	IDCANCEL = 2
	IDYES    = 6
	IDNO     = 7
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW   = user32.NewProc("MessageBoxW")
)

func main() {
	// 设置当前目录为程序所在目录
	setWorkingDir()

	// 加载配置
	loadConfig()

	// 打印启动信息
	printStartupInfo()

	// 启动定时检查
	startScheduler()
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
	os.Chdir(execDir)
}

// loadConfig 加载配置文件
// 如果配置文件不存在，则创建默认配置
func loadConfig() {
	defaultConfig := Config{
		ReminderHour:   23,
		ReminderMinute: 0,
		ShutdownHour:   23,
		ShutdownMinute: 30,
	}

	// 检查配置文件是否存在
	if _, err := os.Stat(configFileName); os.IsNotExist(err) {
		// 配置文件不存在，创建默认配置
		config = defaultConfig
		saveConfig()
		fmt.Println("已创建默认配置文件 config.json")
	} else {
		// 读取配置文件
		data, err := os.ReadFile(configFileName)
		if err != nil {
			fmt.Printf("读取配置文件失败，使用默认配置: %v\n", err)
			config = defaultConfig
			return
		}
		err = json.Unmarshal(data, &config)
		if err != nil {
			fmt.Printf("解析配置文件失败，使用默认配置: %v\n", err)
			config = defaultConfig
			return
		}
	}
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

	// 如果日期变了，重置每日状态
	if currentDate != todayDate {
		todayDate = currentDate
		hasRemindedToday = false
		shutdownCancelled = false
		fmt.Printf("\n[%s] 新的一天开始，重置状态\n", currentDate)
	}

	// 检查是否需要提醒（23:00）
	if !hasRemindedToday && currentHour == config.ReminderHour && currentMinute == config.ReminderMinute {
		go showReminder()
		hasRemindedToday = true
	}

	// 检查是否需要关机（23:30），且未被取消
	if !shutdownCancelled && currentHour == config.ShutdownHour && currentMinute == config.ShutdownMinute {
		go performShutdown()
	}
}

// showReminder 显示提醒窗口
// 使用 Windows MessageBox API 弹出提醒
func showReminder() {
	title := "⏰ 停止熬夜提醒"
	message := "现在是 23:00，该准备休息了！\n\n" +
		"请在 23:30 前保存好所有工作，\n" +
		"系统将自动关机。\n\n" +
		"点击【确定】关闭此提醒。\n" +
		"如果需要取消关机，请不要关闭程序。"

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
	message := "系统将在 30 秒后自动关机！\n\n" +
		"是否取消关机？\n\n" +
		"点击【是】取消关机\n" +
		"点击【否】立即关机"

	result := showMessageBox(title, message, MB_YESNO|MB_ICONWARNING|MB_SYSTEMMODAL)

	// IDYES = 6, IDNO = 7
	return result == IDYES
}

// performShutdown 执行关机操作
// 先显示取消对话框，如果用户不取消则执行关机
func performShutdown() {
	fmt.Printf("\n[%s] 准备关机...\n", time.Now().Format("2006-01-02 15:04:05"))

	// 显示取消对话框
	if showCancelDialog() {
		// 用户选择取消关机
		shutdownCancelled = true
		fmt.Println("用户取消了关机")

		// 显示已取消的消息
		time.Sleep(500 * time.Millisecond)
		showMessageBox("✓ 已取消关机",
			"关机已取消，您可以继续工作。\n\n" +
				"注意：此取消仅对今天的关机有效，\n" +
				"明天仍会按照设定时间提醒和关机。",
			MB_OK|MB_ICONINFORMATION)
		return
	}

	// 用户没有取消，执行关机
	fmt.Println("正在执行关机...")
	executeShutdown()
}

// executeShutdown 执行系统关机命令
// 使用 Windows shutdown 命令，30秒后关机
func executeShutdown() {
	// 显示最终提醒
	showMessageBox("💤 正在关机",
		"系统即将关机，感谢您的使用！\n\n" +
			"晚安，祝您睡个好觉！",
		MB_OK|MB_ICONINFORMATION)

	// 执行关机命令
	// /s = 关机, /t 30 = 30秒后关机, /f = 强制关闭应用, /c = 注释
	cmd := exec.Command("shutdown", "/s", "/t", "30", "/f", "/c", "stop_staying_up_late: 按计划自动关机，晚安！")
	err := cmd.Run()
	if err != nil {
		fmt.Printf("执行关机命令失败: %v\n", err)
		showMessageBox("错误",
			"关机命令执行失败，请手动关机。\n" +
				"错误信息: "+err.Error(),
			MB_OK|MB_ICONERROR)
	}
}
