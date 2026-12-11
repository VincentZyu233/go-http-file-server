# 📁 go-http-file-server

> **[📖 English](README.md)**
> **[📖 简体中文(大陆)](README.zh-cn.md)**

![Go Version](https://img.shields.io/badge/Go-%3E%3D%201.22-00ADD8?logo=go&logoColor=white)
![GitHub Release](https://img.shields.io/github/v/release/VincentZyuApps/go-http-file-server?color=00ADD8)

A lightweight, single-binary HTTP file browser and download server built with Go standard library and an embedded frontend.

## ✨ Features

- Single-binary zero-dependency deployment with native HTTP `Range` resume support
- Sort by name, size, or modified time in ascending / descending order
- Real-time filename search, breadcrumb navigation, and one-click `wget` command copy
- Built-in Markdown preview: GFM essentials, relative image/link resolution, raw-source toggle, per-block copy buttons (client-side rendering, 5 MB limit)
- Colorful access logs with status-code colors, status emoji, and a friendly startup banner
- Smooth System / Light / Dark theme switching and `LXGW WenKai` / System font toggle

## 🖼️ Preview

Light and dark themes side by side.

File list:

| ☀️ Light | 🌙 Dark |
| :---: | :---: |
| ![preview-filelist-light](./preview/preview.webui.filelist.light.png) | ![preview-filelist-dark](./preview/preview.webui.filelist.dark.png) |

Markdown preview:

| ☀️ Light | 🌙 Dark |
| :---: | :---: |
| ![preview-markdown-light](./preview/preview.webui.mdpreview.light.png) | ![preview-markdown-dark](./preview/preview.webui.mdpreview.dark.png) |

## 🖥️ Console Output

Colorful startup banner, `--help` output and access logs (status colors + emoji):

![console-log](./preview/preview.console.log.png)

## 📦 Quick Install (with local proxy `127.0.0.1:7890`)

Automatically installs `go-http-file-server` and registers the `ghfs` alias globally.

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
> If you already have `proxychains4` configured, you can run directly:
>
> ```bash
> proxychains4 curl -fsSL https://raw.githubusercontent.com/VincentZyuApps/go-http-file-server/main/scripts/install.sh | proxychains4 bash
> ```

## 🚀 Usage

```bash
# Serve current directory on port 5246
ghfs

# Serve a specific directory
ghfs --dir /data/archive/packs

# Full flags
go-http-file-server --dir /data/archive/packs --port 5246
```

Flags:
- `--dir`: directory to serve (default `.`)
- `--host`: listen host (default `0.0.0.0`)
- `--port`: listen port (default `5246`)
- `--version`: print version and exit
- `--help`: show help message

## 🔌 Endpoints

| Path | Method | Description |
| :--- | :--- | :--- |
| `/api/list?path=/` | `GET` | Return directory listing JSON (`path`, `title`, `items`) |
| `/__ghfs/*` | `GET` | Serve embedded frontend static assets (`style.css`, `app.js`, `vendor/*`) |
| `/*` | `GET` / `HEAD` | Serve `index.html` for directories, or file content with `Range` support |

Example response from `/api/list`:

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

## 🛠️ Local Build

```bash
python scripts/build.py
```

Outputs `linux-amd64` and `windows-amd64.exe` binaries to `build/` (gitignored). GitHub Actions Release CI reuses the same script.
