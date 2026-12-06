package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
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

//go:embed web/*
var webFS embed.FS

type FileItem struct {
	Name    string `json:"name"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

type ListResponse struct {
	Path  string     `json:"path"`
	Title string     `json:"title"`
	Items []FileItem `json:"items"`
}

func main() {
	dir := flag.String("dir", ".", "directory to serve")
	host := flag.String("host", "0.0.0.0", "listen host")
	port := flag.Int("port", 5245, "listen port")
	title := flag.String("title", "go-http-file-server", "page title")
	showVer := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVer {
		fmt.Printf("go-http-file-server v%s\n", version)
		return
	}

	targetDir := *dir
	if flag.NArg() > 0 && targetDir == "." {
		targetDir = flag.Arg(0)
	}

	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		log.Fatalf("resolve dir: %v", err)
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		log.Fatalf("invalid directory %q: %v", absDir, err)
	}

	webSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embed web fs: %v", err)
	}
	indexHTML, err := fs.ReadFile(webSub, "index.html")
	if err != nil {
		log.Fatalf("read index.html: %v", err)
	}

	mux := http.NewServeMux()

	mux.Handle("/__ghfs/", http.StripPrefix("/__ghfs/", http.FileServer(http.FS(webSub))))

	mux.HandleFunc("/api/list", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		reqPath := r.URL.Query().Get("path")
		target, cleanRel, err := resolveSafePath(absDir, reqPath)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		stat, err := os.Stat(target)
		if err != nil || !stat.IsDir() {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		entries, err := os.ReadDir(target)
		if err != nil {
			http.Error(w, "read dir failed", http.StatusInternalServerError)
			return
		}

		items := make([]FileItem, 0, len(entries))
		for _, entry := range entries {
			fi, err := entry.Info()
			if err != nil {
				continue
			}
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

		sort.Slice(items, func(i, j int) bool {
			if items[i].IsDir != items[j].IsDir {
				return items[i].IsDir
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(ListResponse{
			Path:  cleanRel,
			Title: *title,
			Items: items,
		})
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		decodedPath, err := url.PathUnescape(r.URL.Path)
		if err != nil {
			decodedPath = r.URL.Path
		}

		target, _, err := resolveSafePath(absDir, decodedPath)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		stat, err := os.Stat(target)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		if stat.IsDir() {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write(indexHTML)
			return
		}

		http.ServeFile(w, r, target)
	})

	addr := fmt.Sprintf("%s:%d", *host, *port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("go-http-file-server v%s serving %s on http://%s", version, absDir, addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func resolveSafePath(root, reqPath string) (string, string, error) {
	cleaned := path.Clean("/" + strings.ReplaceAll(reqPath, "\\", "/"))
	rel := strings.TrimPrefix(cleaned, "/")
	full := filepath.Join(root, filepath.FromSlash(rel))
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", "", err
	}
	rootWithSep := root
	if !strings.HasSuffix(rootWithSep, string(filepath.Separator)) {
		rootWithSep += string(filepath.Separator)
	}
	if absFull != root && !strings.HasPrefix(absFull, rootWithSep) {
		return "", "", fmt.Errorf("path escapes root")
	}
	return absFull, cleaned, nil
}
