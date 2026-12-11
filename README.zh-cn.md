# 📁 go-http-file-server

> **[📖 English](README.md)**
> **[📖 简体中文(大陆)](README.zh-cn.md)**

![Go Version](https://img.shields.io/badge/Go-%3E%3D%201.22-00ADD8?logo=go&logoColor=white)
![GitHub Release](https://img.shields.io/github/v/release/VincentZyuApps/go-http-file-server?color=00ADD8)

轻量、单二进制的 HTTP 文件浏览与下载服务（Go 标准库 + `embed` 前端）。

## ✨ 特性

- 单文件零依赖部署，支持 HTTP `Range` 断点续传
- 按名称、大小、修改时间升序 / 降序排序
- 实时文件名搜索过滤、面包屑导航、一键复制 `wget` 下载指令
- 内置 Markdown 预览：GFM 常用语法、相对图片 / 链接解析、源码切换、代码块一键复制（浏览器端渲染，单文件 5 MB 上限）
- 彩色访问日志（状态码配色 + emoji）与启动横幅
- 跟随系统 / 白天 / 黑夜渐变主题切换，内置 `LXGW WenKai` / 系统字体切换

## 🖼️ 界面预览

白天与黑夜主题对比。

文件列表：

| ☀️ 白天 | 🌙 黑夜 |
| :---: | :---: |
| ![preview-filelist-light](./preview/preview.webui.filelist.light.png) | ![preview-filelist-dark](./preview/preview.webui.filelist.dark.png) |

Markdown 预览：

| ☀️ 白天 | 🌙 黑夜 |
| :---: | :---: |
| ![preview-markdown-light](./preview/preview.webui.mdpreview.light.png) | ![preview-markdown-dark](./preview/preview.webui.mdpreview.dark.png) |

## 🖥️ 控制台输出

彩色启动横幅、`--help` 输出与访问日志（状态码配色 + emoji）：

![console-log](./preview/preview.console.log.png)

## 📦 一键安装（走本地代理 `127.0.0.1:7890`）

安装后会自动全局注册 `go-http-file-server` 与简写指令 `ghfs`。

### 🪟 PowerShell (Windows x64)

```powershell
$env:HTTP_PROXY="http://127.0.0.1:7890"
$env:HTTPS_PROXY="http://127.0.0.1:7890"
irm https://raw.githubusercontent.com/VincentZyuApps/go-http-file-server/main/scripts/install.ps1 | iex
```

### 🐧 Bash (Linux x64)

```bash
export HTTP_PROXY="http://127.0.0.1:7890"
export HTTPS_PROXY="http://127.0.0.1:7890"
curl -fsSL https://raw.githubusercontent.com/VincentZyuApps/go-http-file-server/main/scripts/install.sh | bash
```

> [!TIP]
> 如果你已经配置好了 `proxychains4`，可以直接使用：
>
> ```bash
> proxychains4 curl -fsSL https://raw.githubusercontent.com/VincentZyuApps/go-http-file-server/main/scripts/install.sh | proxychains4 bash
> ```

## 🚀 使用

```bash
# 默认共享当前目录，端口 5246
ghfs

# 指定目录
ghfs --dir /data/archive/packs

# 完整参数
go-http-file-server --dir /data/archive/packs --port 5246
```

常用参数：
- `--dir`：要共享的目录（默认 `.`）
- `--host`：监听地址（默认 `0.0.0.0`）
- `--port`：监听端口（默认 `5246`）
- `--version`：查看版本号
- `--help`：查看帮助信息

## 🔌 接口说明

| 路径 | 方法 | 说明 |
| :--- | :--- | :--- |
| `/api/list?path=/` | `GET` | 返回目录列表 JSON（`path`、`title`、`items`） |
| `/__ghfs/*` | `GET` | 提供内置前端静态资源（`style.css`、`app.js`、`vendor/*`） |
| `/*` | `GET` / `HEAD` | 目录返回 `index.html`，文件通过 `http.ServeFile` 下载（支持 `Range`） |

`/api/list` 返回示例：

```json
{
  "path": "/",
  "title": "go-http-file-server",
  "items": [
    { "name": "docs", "isDir": true, "size": 0, "modTime": 1796538000 },
    { "name": "app.zip", "isDir": false, "size": 1048576, "modTime": 1796538000 }
  ]
}
```

## 🛠️ 本地构建

```bash
python scripts/build.py
```

产物会输出到 `build/` 目录（已加入 `.gitignore`），包含 `linux-amd64` 与 `windows-amd64.exe`，GitHub Actions Release CI 亦复用此脚本。
