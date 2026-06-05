# filelook

一个零依赖、单二进制文件的 CLI 工具，用于扫描服务器目录树，在终端以彩色树形结构展示，并可导出 JSON 文件方便传给本地开发。

## 特性

- 🌲 **彩色树形输出**：目录高亮、文件大小 human-readable，一目了然
- 📄 **JSON 导出**：`-o tree.json` 一键导出完整目录结构，方便本地分析
- 🎯 **聚焦模式**：`-f path/to/dir` 只保留根到目标的链路，其余折叠，快速定位
- ✂️ **智能折叠**：单目录条目过多时自动省略，避免 `node_modules` 刷屏
- 🚫 **自动遵循 .gitignore**：扫描时自动跳过被忽略的文件
- ⚡ **零依赖**：单 Go 文件编译成一个二进制，随手丢到服务器就能跑

## 安装

```bash
# 本地编译
go build -o filelook .

# 或者安装到 $GOPATH/bin
go install .
```

编译后得到一个单文件可执行程序 `filelook`（或 `filelook.exe`），无需任何运行时依赖。

## 使用

```bash
# 查看当前目录
./filelook

# 查看指定目录
./filelook /var/www/app

# 导出 JSON 发给同事
./filelook /var/www/app -o app-tree.json

# 限制扫描深度
./filelook -d 2 /var/www/app

# 聚焦某个子项目
./filelook -f src/components/Button

# 单目录最多显示 10 个条目，其余折叠
./filelook -L 10

# 忽略额外文件（支持多次使用）
./filelook -i "*.log" -i "tmp"

# 禁用颜色输出
./filelook --no-color
```

## 参数说明

| 参数 | 说明 | 默认值 |
|---|---|---|
| `dir` | 要扫描的目录 | `.` |
| `-o, --output <file>` | 导出 JSON 文件 | 无 |
| `-d, --depth <n>` | 最大扫描深度 | 无限制 |
| `-i, --ignore <pattern>` | 额外忽略规则（可多次使用） | 无 |
| `--no-ignore` | 不读取 `.gitignore` | 否 |
| `--no-color` | 禁用终端颜色 | 否 |
| `-L, --max-files <n>` | 单目录最多显示条目数，超出折叠 | `30` |
| `-f, --focus <path>` | 聚焦路径，只展示根到目标的链路 + 目标下完整内容 | 无 |

## JSON 输出示例

```json
{
  "root": "/var/www/app",
  "generated_at": "2026-06-05T13:03:15+08:00",
  "tree": {
    "name": "app",
    "path": "",
    "is_dir": true,
    "size": 1048576,
    "size_human": "1.0 MB",
    "mod_time": "2026-06-01T10:00:00Z",
    "children": [
      {
        "name": "main.go",
        "path": "main.go",
        "is_dir": false,
        "size": 2048,
        "size_human": "2.0 KB",
        "mod_time": "2026-06-01T09:00:00Z"
      }
    ]
  }
}
```

## License

MIT
