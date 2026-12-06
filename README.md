# go-http-file-server

轻量、单二进制的 HTTP 文件浏览与下载服务（Go 标准库 + `embed` 前端）。

## 特性

- 单文件零依赖部署，支持 HTTP `Range` 断点续传
- 按名称、大小、修改时间升序 / 降序排序
- 实时文件名搜索过滤、面包屑导航、一键复制下载链接
- 浅色 / 深色主题切换，内嵌公共 CDN `LXGW WenKai` 字体

## 使用

```bash
./go-http-file-server --dir /data/archive/packs --port 5245 --title "Packs"
```

常用参数：
- `--dir`：要共享的目录（默认 `.`）
- `--host`：监听地址（默认 `0.0.0.0`）
- `--port`：监听端口（默认 `5245`）
- `--title`：页面标题（默认 `File Server`）
- `--version`：查看版本号
