// Package main 实现 go-http-file-server —— 一个轻量级、单二进制的 HTTP
// 文件浏览与下载服务，整个程序只依赖 Go 标准库。
//
// 🗂️ 服务器承担两件事：
//
//  1. 暴露一个很小的 JSON API（/api/list），供内嵌的单页前端渲染可排序、
//     可搜索的目录列表。
//  2. 直接提供文件内容，用于浏览器内查看或下载。文件统一交给
//     http.ServeFile 处理，因此 HTTP Range（断点续传）开箱即用。
//
// 🧩 整个前端 —— HTML、CSS、JavaScript 以及仓库内置的 Markdown 渲染器 ——
// 都通过 embed 编译进二进制，部署时只需要一个可执行文件，没有任何运行时依赖。
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// webFS 通过 go:embed 把 web/ 目录下的完整前端打包进二进制。
// 📦 index.html、样式、脚本以及 vendor 目录里的浏览器库都会随程序一起分发，
// 因此服务器在任何机器上启动都不需要额外的静态资源文件。
//
//go:embed web/*
var webFS embed.FS

// defaultTitle 是目录列表 API 在没有配置目录级标题时返回的文档标题。
// 🏷️ 前端会根据这个值判断：是展示带配色的品牌字标，还是展示普通标题文本。
const defaultTitle = "go-http-file-server"

// readHeaderTimeout 限制客户端发送请求头的最大耗时。
// 🛡️ 这是一个成本极低的慢速请求（Slowloris）防护，对本地文件服务器来说，
// 也是我们唯一需要显式设置的服务器超时。
const readHeaderTimeout = 10 * time.Second

// 以下是启动横幅与访问日志使用的 ANSI 转义序列。
// 🎨 保持为普通常量，避免引入终端能力检测依赖：Linux、macOS、Windows Terminal
// 以及 PowerShell 7 等现代终端都能正确渲染这些颜色码。
const (
	ansiReset  = "\033[0m"  // 🔄 重置所有样式
	ansiBold   = "\033[1m"  // 💪 加粗
	ansiRed    = "\033[31m" // ❤️ 红色：错误 / 5xx
	ansiGreen  = "\033[32m" // 💚 绿色：成功 / 2xx
	ansiYellow = "\033[33m" // 💛 黄色：客户端错误 / 4xx
	ansiCyan   = "\033[36m" // 💙 青色：重定向 / 3xx、品牌色
)

// FileItem 表示目录列表中的一个条目。
//
// 📏 大小以字节为单位，目录会被强制置为 0，因为目录在磁盘上的占用对最终用户
// 没有意义。ModTime 是 Unix 秒级时间戳，由前端在浏览器本地时区格式化展示。
type FileItem struct {
	Name    string `json:"name"`    // 📄 仅文件名（不含路径分隔符）
	IsDir   bool   `json:"isDir"`   // 📁 是否为目录
	Size    int64  `json:"size"`    // 📐 字节数，目录固定为 0
	ModTime int64  `json:"modTime"` // 🕒 修改时间，Unix 秒
}

// ListResponse 是 GET /api/list 返回的 JSON 载荷。
//
// Path 是清理后、相对于根目录的目录路径（始终使用正斜杠并以 "/" 开头）。
// Items 每个条目对应一个可读取的目录项，默认目录在前、文件在后，
// 名称按不区分大小写比较。
type ListResponse struct {
	Path  string     `json:"path"`  // 🧭 当前列出的目录（根相对）
	Title string     `json:"title"` // 🏷️ 页面标题
	Items []FileItem `json:"items"` // 🗃️ 目录条目列表
}

// main 解析命令行参数、准备工作目录与内嵌资源，然后启动 HTTP 服务。
//
// 🚦 启动流程：
//
//  1. 解析 --dir / --host / --port / --version 等参数；
//  2. 校验并解析要共享的目录；
//  3. 从 embed 文件系统中取出 index.html 与静态资源；
//  4. 组装带访问日志的 Handler，开始监听。
func main() {
	// 🎛️ 命令行参数：默认共享当前目录、监听所有网卡的 5246 端口。
	dir := flag.String("dir", ".", "directory to serve")
	host := flag.String("host", "0.0.0.0", "listen host")
	port := flag.Int("port", 5246, "listen port")
	showVer := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	// 🔖 --version 只打印版本号后立即退出，不启动任何监听。
	if *showVer {
		fmt.Printf("go-http-file-server v%s\n", version)
		return
	}

	// 🔍 校验 --dir 必须存在且确实是目录；失败时以红色 ❌ 提示并退出。
	absDir, err := resolveServeDir(*dir)
	if err != nil {
		log.Fatalf("%s❌ invalid directory %q: %v%s", ansiRed, *dir, err, ansiReset)
	}

	// 📦 内嵌文件树的根包含 web/ 前缀，这里剥掉它，
	// 让 /__ghfs/ 直接对应 index.html、app.js、style.css 与 vendor/*。
	assets, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("%s❌ embed web fs: %v%s", ansiRed, err, ansiReset)
	}
	indexHTML, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		log.Fatalf("%s❌ read index.html: %v%s", ansiRed, err, ansiReset)
	}

	// 🌐 组装监听地址，并把路由表包上一层彩色访问日志中间件。
	addr := fmt.Sprintf("%s:%d", *host, *port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           withAccessLog(newMux(absDir, indexHTML, assets)),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	// 🚀 固定四行启动横幅：版本、共享目录、监听地址、退出提示。
	log.Printf("🚀 %s%sgo-http-file-server v%s%s", ansiBold, ansiCyan, version, ansiReset)
	log.Printf("📂 Serving %s%s%s", ansiBold, absDir, ansiReset)
	log.Printf("🌐 Listening on %shttp://%s%s", ansiGreen, addr, ansiReset)
	log.Printf("💡 Press Ctrl+C to stop")

	// 🛑 正常关闭（Ctrl+C 触发 ErrServerClosed）不报错，其余错误以红色 ❌ 退出。
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("%s❌ server error: %v%s", ansiRed, err, ansiReset)
	}
}

// resolveServeDir 校验 --dir 参数并返回其绝对路径。
//
// ✅ 目录必须已经存在；filepath.Abs 会解析符号链接，使后续的路径检查始终
// 基于一个稳定、规范的根目录。把这段逻辑从 main 中拆出来，方便单独测试启动校验。
func resolveServeDir(dir string) (string, error) {
	// 🧮 先转成绝对路径，避免相对路径随工作目录变化而漂移。
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve dir: %w", err)
	}
	// 📂 确认路径存在。
	info, err := os.Stat(absDir)
	if err != nil {
		return "", err
	}
	// 📁 必须是目录，普通文件不能作为共享根。
	if !info.IsDir() {
		return "", fmt.Errorf("not a directory")
	}
	return absDir, nil
}

// newMux 构建服务器的 HTTP 路由表。
//
// 🛣️ 路由划分：
//
//	/__ghfs/     内嵌前端静态资源（index.html 由 / 路由提供）
//	/api/list    单页前端使用的 JSON 目录列表
//	/            目录返回 index.html，其他请求按文件内容返回
//
// Handler 通过 absDir 与 indexHTML 构造，而不是闭包引用全局变量，
// 这样测试就可以在临时目录树上挂载与生产完全一致的路由。
func newMux(absDir string, indexHTML []byte, assets fs.FS) *http.ServeMux {
	mux := http.NewServeMux()
	// 🎨 静态资源：剥掉 /__ghfs/ 前缀后交给标准库文件服务器。
	mux.Handle("/__ghfs/", http.StripPrefix("/__ghfs/", http.FileServer(http.FS(assets))))
	// 🧾 目录列表 JSON API。
	mux.HandleFunc("/api/list", handleList(absDir))
	// 🌍 兜底路由：目录 -> SPA 外壳，文件 -> 原始内容。
	mux.HandleFunc("/", handleFile(absDir, indexHTML))
	return mux
}

// statusRecorder 包装 ResponseWriter，记录下游 Handler 写出的状态码与响应体大小，
// 包括隐式的 200 响应（仅调用 Write 而没有显式 WriteHeader 的情况）。
type statusRecorder struct {
	http.ResponseWriter
	status int   // 🚦 已写出的状态码，0 表示尚未写出
	bytes  int64 // 📏 已写出的响应体字节数
}

// WriteHeader 记录首次写出的状态码，并原样透传给底层 ResponseWriter。
// ⚠️ HTTP 规范只允许写一次状态码，因此后续调用只透传、不覆盖记录。
func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

// Write 在首次写入时把状态码补记为 200，并累计实际写出的字节数。
// ✍️ 包装层必须返回底层写入的长度与错误，保证语义完全透明。
func (r *statusRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += int64(n)
	return n, err
}

// ReadFrom 保留 http.ServeFile 在底层 Writer 实现 io.ReaderFrom 时使用的
// 零拷贝快速路径，让 Range 下载依然高效，同时不丢失字节统计。
// 🚚 这里用 io.Copy 把数据从 src 直接搬运到底层 Writer。
func (r *statusRecorder) ReadFrom(src io.Reader) (int64, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := io.Copy(r.ResponseWriter, src)
	r.bytes += n
	return n, err
}

// withAccessLog 为每个请求输出一行带颜色的访问日志，前缀 emoji 按状态码分类：
//
//	🟢 2xx 成功    ↪️ 3xx 重定向    ⚠️ 4xx 客户端错误    💥 5xx 服务端错误
//
// 🔎 请求 URI 以转义后的原始形式记录，保证每条日志都是单行，方便 grep 检索。
func withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// ⏱️ 记录开始时间，并在包装后的 ResponseWriter 上执行业务 Handler。
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)

		// 🚦 没写过状态码就视为 200。
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		// 🎨 根据状态码区间选择 emoji 与颜色：默认绿色成功，再按 5xx/4xx/3xx 覆盖。
		icon, color := "🟢", ansiGreen
		switch {
		case status >= 500:
			icon, color = "💥", ansiRed
		case status >= 400:
			icon, color = "⚠️", ansiYellow
		case status >= 300:
			icon, color = "↪️", ansiCyan
		}
		// ⏱️ 耗时四舍五入到微秒，与响应字节数一起放进行尾括号。
		timing := fmt.Sprintf("(%s, %dB)", time.Since(start).Round(time.Microsecond), rec.bytes)
		log.Printf("%s %s%-3d%s %s%s %s%s %s",
			icon, color, status, ansiReset,
			ansiBold, r.Method, r.URL.RequestURI(), ansiReset,
			timing,
		)
	})
}

// handleList 处理 GET /api/list?path=<相对目录>。
//
// 🧾 响应永远不缓存，因为目录内容变化频繁，过期列表会让用户困惑。
// 非法或试图越界的路径在触碰文件系统之前就返回 403；目录不存在返回 404。
func handleList(absDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 🚫 只接受 GET，其他方法一律 405。
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// 🔐 把不可信的请求路径解析到共享根之内，失败即视为越界。
		target, cleanRel, err := resolveSafePath(absDir, r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		// 📂 目标必须存在且是目录，否则 404。
		stat, err := os.Stat(target)
		if err != nil || !stat.IsDir() {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		// 📖 读取目录项；读失败时返回 500。
		entries, err := os.ReadDir(target)
		if err != nil {
			http.Error(w, "read dir failed", http.StatusInternalServerError)
			return
		}

		// 🗃️ 预分配切片容量，逐个提取名称、类型、大小与修改时间。
		items := make([]FileItem, 0, len(entries))
		for _, entry := range entries {
			fi, err := entry.Info()
			if err != nil {
				// 🫥 条目可能在 ReadDir 与 Info 之间被删除或变得不可读，
				// 此时跳过它，而不是让整个目录列表失败。
				continue
			}
			// 📐 目录大小固定为 0，只有普通文件才上报真实字节数。
			size := fi.Size()
			if entry.IsDir() {
				size = 0
			}
			items = append(items, FileItem{
				Name:    entry.Name(),
				IsDir:   entry.IsDir(),
				Size:    size,
				ModTime: fi.ModTime().Unix(),
			})
		}

		// 🔤 默认排序：目录在前，然后按名称不区分大小写升序。
		// 前端会应用用户选择的排序，但稳定的默认顺序能让 API 调用方
		// 以及直接查看原始 JSON 的人获得可预期的结果。
		sort.Slice(items, func(i, j int) bool {
			if items[i].IsDir != items[j].IsDir {
				return items[i].IsDir
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})

		// 📤 输出 JSON；no-store 保证浏览器与代理都不会缓存列表。
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(ListResponse{
			Path:  cleanRel,
			Title: defaultTitle,
			Items: items,
		})
	}
}

// handleFile 处理兜底路由。
//
// 🗂️ 目录渲染内嵌的 SPA 外壳；文件通过 http.ServeFile 流式输出，
// 因而免费获得条件请求与 Range 支持。列表 HTML 标记为 no-store，
// 保证新二进制里的前端更新在重启后立刻生效。
func handleFile(absDir string, indexHTML []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 🚫 只允许 GET / HEAD，其他方法返回 405。
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// 🔓 r.URL.Path 是百分号编码的，先解码再解析文件系统路径，
		// 这样带空格或非 ASCII 字符的文件名才能正常工作。
		// 非法的转义序列会原样使用，随后要么无法通过包含性检查，要么 Stat 失败。
		decodedPath, err := url.PathUnescape(r.URL.Path)
		if err != nil {
			decodedPath = r.URL.Path
		}

		// 🔐 安全检查：解析后的路径必须位于共享根之内。
		target, _, err := resolveSafePath(absDir, decodedPath)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		// 📂 目标不存在则 404。
		stat, err := os.Stat(target)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		// 🖥️ 目录返回单页应用外壳；HEAD 只返回响应头，不写响应体。
		if stat.IsDir() {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write(indexHTML)
			return
		}

		// 📥 普通文件交给标准库：它负责 Content-Type、Last-Modified、
		// 条件请求与 Range 断点续传。
		http.ServeFile(w, r, target)
	}
}

// resolveSafePath 把不可信、以斜杠分隔的请求路径映射到文件系统根上，
// 并保证结果绝不会逃逸出根目录。
//
// 🧱 Windows 风格分隔符与开头斜杠都会先被规范化，因此 "..\\secret" 与
// "../secret" 的处理结果完全一致。返回的 full 是绝对路径；cleanRel 是
// 清理后的请求路径（以 "/" 开头，除根目录外不带尾部斜杠），API 会把它
// 原样回显给客户端。
//
// 🚨 前缀检查是本服务器的安全边界：在任何文件系统访问之前，它必须是
// 最后一道放行判断。调用方绝不能绕过这个函数，直接用用户输入拼接路径。
func resolveSafePath(root, reqPath string) (string, string, error) {
	// 🧹 把反斜杠统一成正斜杠，再用 path.Clean 消解 "."、".." 与重复分隔符。
	// 注意：Clean 会把越过根的 ".." 夹紧到根（"../secret" => "/secret"），
	// 这本身不会越界，但仍需后面的前缀检查兜底。
	cleaned := path.Clean("/" + strings.ReplaceAll(reqPath, "\\", "/"))
	rel := strings.TrimPrefix(cleaned, "/")
	full := filepath.Join(root, filepath.FromSlash(rel))
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", "", err
	}

	// 🛡️ 前缀检查：根目录本身放行，其余路径必须以 "根 + 分隔符" 开头。
	rootWithSep := root
	if !strings.HasSuffix(rootWithSep, string(filepath.Separator)) {
		rootWithSep += string(filepath.Separator)
	}
	if absFull != root && !strings.HasPrefix(absFull, rootWithSep) {
		return "", "", fmt.Errorf("path escapes root")
	}
	return absFull, cleaned, nil
}
