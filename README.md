# 停止熬夜助手 (stop_staying_up_late)

一个简单易用的 Go 语言程序，帮助您养成良好作息习惯，防止熬夜。

## ✨ 功能特性

- ⏰ **定时提醒**：每天 23:00 弹出提醒窗口，提示保存工作
- 🔌 **自动关机**：每天 23:30 自动关闭电脑
- ❌ **手动取消**：23:30 前可手动取消关机
- ⚙️ **可配置**：支持自定义提醒和关机时间
- 🚀 **开机自启**：提供手动配置开机自启的方法

## 📁 项目结构

```
stop_staying_up_late/
├── main.go          # 主程序代码
├── go.mod           # Go 模块定义
├── doc.md           # 项目需求文档
├── README.md        # 使用说明（本文件）
└── bin/             # 编译输出目录
    ├── stop_staying_up_late.exe
    └── config.json  # 配置文件（首次运行在可执行文件同目录生成）
```

## 🚀 快速开始

### 1. 编译程序

```bash
# 下载依赖
go mod tidy

# 编译 Windows 可执行文件（无窗口后台运行）
go build -ldflags "-H windowsgui" -o bin/stop_staying_up_late.exe main.go

# 如果需要调试版本（带命令行窗口）
go build -o bin/stop_staying_up_late_debug.exe main.go
```

### 2. 运行程序

```bash
# 直接运行
./bin/stop_staying_up_late.exe
```

程序启动后会在后台静默运行，**不会显示命令行窗口**。

### 3. 检查程序是否运行

由于程序在后台运行，可以通过以下方式确认：

- **任务管理器**：按 `Ctrl + Shift + Esc` → "详细信息" → 查找 `stop_staying_up_late.exe`
- **任务栏**：程序运行时没有界面，只有到提醒/关机时间才会弹出窗口

### 4. 停止程序

如果需要停止程序：

1. 打开任务管理器 (`Ctrl + Shift + Esc`)
2. 找到 `stop_staying_up_late.exe`
3. 右键 → "结束任务"

或者使用命令行：

```cmd
taskkill /f /im stop_staying_up_late.exe
```

## ⚙️ 配置说明

首次运行时会在**可执行文件所在目录**自动生成 `config.json` 配置文件。

如果您按默认方式编译到 `bin/` 目录，那么配置文件路径通常是 `bin/config.json`：

```json
{
  "reminderHour": 23,
  "reminderMinute": 0,
  "shutdownHour": 23,
  "shutdownMinute": 30
}
```

| 配置项           | 说明     | 默认值 |
| ---------------- | -------- | ------ |
| `reminderHour`   | 提醒小时 | 23     |
| `reminderMinute` | 提醒分钟 | 0      |
| `shutdownHour`   | 关机小时 | 23     |
| `shutdownMinute` | 关机分钟 | 30     |

**修改配置**：

1. 编辑可执行文件同目录下的 `config.json` 文件
2. 重启程序生效

**配置约束**：提醒时间必须早于关机时间；如果配置超出范围或顺序错误，程序会自动修正并写回配置文件。

## 🔄 开机自启设置

### 方法一：任务计划程序（推荐）

1. **打开任务计划程序**
   - 按 `Win + R`，输入 `taskschd.msc`，回车

2. **创建基本任务**
   - 点击右侧"创建基本任务"
   - 名称：`停止熬夜助手`
   - 描述：防止熬夜的自动关机程序

3. **设置触发器**
   - 选择"当特定用户登录时"或"当计算机启动时"

4. **设置操作**
   - 选择"启动程序"
   - 程序/脚本：点击浏览，选择 `bin/stop_staying_up_late.exe`
   - 起始于：选择程序所在文件夹路径

5. **完成任务**
   - 勾选"当单击完成时打开此任务的属性对话框"
   - 点击完成

6. **高级设置**
   - 在"常规"选项卡中，勾选"使用最高权限运行"
   - 在"条件"选项卡中，取消勾选"只有在计算机使用交流电源时才启动"
   - 点击确定

### 方法二：启动文件夹

1. 按 `Win + R`，输入 `shell:startup`，回车
2. 将 `stop_staying_up_late.exe` 的快捷方式拖入该文件夹

## 📋 使用流程

```
23:00 ──┬── 弹出提醒窗口
        │   "现在是 23:00，该准备休息了！"
        │   点击【确定】关闭提醒
        │
23:00 ──┼── 到 23:30 ──┬── 23:30 安排 30 秒后自动关机
~23:30  │              │    同时弹出关机确认窗口
        │              │    【是】取消关机
        │              │    【否】保持关机计划
        │              │
        │              └── 如果用户未响应，仍会按计划自动关机
        │
        └── 用户可以随时按 Ctrl+C 退出程序
```

## 🛡️ 安全提示

1. **保存工作**：请务必在 23:00 提醒时保存所有未完成的工作
2. **取消关机**：如果需要在 23:30 之后继续使用，请在 30 秒倒计时内点击"是"取消关机
3. **每日重置**：关机取消仅在当天有效，第二天仍会正常提醒和关机

## 📝 命令行操作

### 取消已安排的关机

如果程序已经执行了关机命令，您可以在命令行中取消：

```cmd
shutdown /a
```

### 手动测试关机提醒

```cmd
# 60 秒后关机
shutdown /s /t 60 /c "测试关机"

# 取消关机
shutdown /a
```

## 🔧 开发说明

### 依赖安装

```bash
go mod tidy
```

### 编译命令

```bash
# Windows 64 位（无窗口，后台运行）
go build -ldflags "-H windowsgui" -o bin/stop_staying_up_late.exe main.go

# Windows 32 位（无窗口）
GOARCH=386 go build -ldflags "-H windowsgui" -o bin/stop_staying_up_late_x86.exe main.go

# 调试版本（带命令行窗口，用于查看日志）
go build -o bin/stop_staying_up_late_debug.exe main.go
```

### 交叉编译（Linux/Mac 编译 Windows 版本）

```bash
# Linux/Mac 上编译 Windows 版本
GOOS=windows GOARCH=amd64 go build -o bin/stop_staying_up_late.exe main.go
```

## ⚠️ 注意事项

1. **Windows 系统**：本程序当前仅支持 Windows 系统
2. **管理员权限**：某些功能可能需要管理员权限
3. **防病毒软件**：如果被杀毒软件拦截，请添加信任
4. **数据安全**：关机前请确保已保存所有重要数据
5. **单实例运行**：重复启动程序时，新实例会自动退出，避免重复提醒或重复关机

## 📄 许可证

MIT License

---

**祝您早睡早起，身体健康！** 🌙✨
