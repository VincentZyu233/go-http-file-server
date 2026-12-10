const state = {
  path: "/",
  items: [],
  sortBy: "name",
  sortOrder: "asc",
  query: "",
  preview: null
};

const MAX_PREVIEW_BYTES = 5 * 1024 * 1024;
const MD_RE = /\.(md|markdown)$/i;
const TEXT_EXTS = new Set([
  "txt", "log", "json", "jsonl", "yaml", "yml", "toml", "ini", "conf", "cfg", "env",
  "csv", "tsv", "xml", "html", "htm", "css", "js", "mjs", "cjs", "ts", "jsx", "tsx",
  "vue", "svelte", "go", "py", "rs", "c", "h", "cc", "cpp", "hpp", "java", "kt",
  "swift", "rb", "php", "sh", "bash", "zsh", "fish", "ps1", "bat", "cmd", "sql",
  "lua", "pl", "r", "scala", "gradle", "properties", "dockerfile", "makefile",
  "mod", "sum", "lock", "patch", "diff", "proto", "hcl", "tf", "tmpl", "tpl", "tex"
]);
const TEXT_NAMES = new Set([
  ".gitignore", ".gitattributes", ".editorconfig", ".env",
  "license", "licence", "makefile", "dockerfile", "readme", "changelog", "authors", "notice"
]);
let previewToken = 0;

const folderSVG = '<svg class="icon folder" viewBox="0 0 16 16" fill="currentColor"><path d="M1.75 1A1.75 1.75 0 0 0 0 2.75v10.5C0 14.216.784 15 1.75 15h12.5A1.75 1.75 0 0 0 16 13.25v-8.5A1.75 1.75 0 0 0 14.25 3H7.5a.25.25 0 0 1-.2-.1l-.9-1.2C6.07 1.26 5.55 1 5 1H1.75Z"/></svg>';
const fileSVG = '<svg class="icon" viewBox="0 0 16 16" fill="currentColor"><path d="M2 1.75C2 .784 2.784 0 3.75 0h6.586c.464 0 .909.184 1.237.513l2.914 2.914c.329.328.513.773.513 1.237v9.586A1.75 1.75 0 0 1 13.25 16h-9.5A1.75 1.75 0 0 1 2 14.25Zm1.75-.25a.25.25 0 0 0-.25.25v12.5c0 .138.112.25.25.25h9.5a.25.25 0 0 0 .25-.25V6h-2.75A1.75 1.75 0 0 1 9 4.25V1.5Zm6.75.062V4.25c0 .138.112.25.25.25h2.688l-.011-.013-2.914-2.914-.013-.011Z"/></svg>';

const THEME_MODES = ["system", "light", "dark"];
const THEME_LABELS = { system: "🖥️ 跟随系统", light: "☀️ 白天", dark: "🌙 黑夜" };
const mediaDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)");

function applyTheme(mode) {
  const resolved = mode === "system" ? (mediaDark && mediaDark.matches ? "dark" : "light") : mode;
  document.documentElement.setAttribute("data-theme", resolved);
  document.getElementById("theme-toggle").textContent = THEME_LABELS[mode];
}

function initTheme() {
  const saved = localStorage.getItem("theme-mode");
  const mode = THEME_MODES.includes(saved) ? saved : "system";
  applyTheme(mode);
  if (mediaDark && mediaDark.addEventListener) {
    mediaDark.addEventListener("change", () => {
      const curr = localStorage.getItem("theme-mode") || "system";
      if (curr === "system") applyTheme("system");
    });
  }
}

document.getElementById("theme-toggle").addEventListener("click", () => {
  const curr = localStorage.getItem("theme-mode") || "system";
  const next = THEME_MODES[(THEME_MODES.indexOf(curr) + 1) % THEME_MODES.length];
  localStorage.setItem("theme-mode", next);
  applyTheme(next);
});

function applyFont(mode) {
  document.documentElement.setAttribute("data-font", mode);
  document.getElementById("font-toggle").textContent = mode === "system" ? "🔤 系统字体" : "🔤 LXGW 字体";
}

function initFont() {
  const saved = localStorage.getItem("font-mode");
  const mode = saved === "system" ? "system" : "lxgw";
  applyFont(mode);
}

document.getElementById("font-toggle").addEventListener("click", () => {
  const curr = localStorage.getItem("font-mode") === "system" ? "system" : "lxgw";
  const next = curr === "lxgw" ? "system" : "lxgw";
  localStorage.setItem("font-mode", next);
  document.body.classList.add("font-switching");
  setTimeout(() => {
    applyFont(next);
    requestAnimationFrame(() => document.body.classList.remove("font-switching"));
  }, 110);
});

function formatSize(bytes) {
  if (bytes === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(1024));
  return (bytes / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 2) + " " + units[i];
}

function formatTime(unixSec) {
  const d = new Date(unixSec * 1000);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function encodePath(p) {
  return p.split("/").map(encodeURIComponent).join("/");
}

function normPath(p) {
  const t = p.replace(/\/+$/, "");
  if (t === "") return "/";
  return t.startsWith("/") ? t : "/" + t;
}

function isMarkdown(name) {
  return MD_RE.test(name);
}

function isText(name) {
  const lower = name.toLowerCase();
  if (TEXT_NAMES.has(lower)) return true;
  const dot = lower.lastIndexOf(".");
  return dot >= 0 && TEXT_EXTS.has(lower.slice(dot + 1));
}

function isPreviewable(name) {
  return isMarkdown(name) || isText(name);
}

function dirOf(absPath) {
  const idx = absPath.lastIndexOf("/");
  return idx <= 0 ? "/" : absPath.slice(0, idx + 1);
}

function previewHref(absPath) {
  const dir = dirOf(absPath);
  return encodePath(dir) + "?file=" + encodeURIComponent(absPath.slice(dir.length));
}

function resolveAbs(rel, baseDir) {
  try {
    const u = new URL(rel, window.location.origin + encodePath(baseDir));
    return decodeURIComponent(u.pathname);
  } catch {
    return null;
  }
}

function slugify(text) {
  return text
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, "")
    .replace(/\s+/g, "-");
}

function showToast(msg) {
  const el = document.getElementById("toast");
  el.textContent = msg;
  el.classList.add("show");
  clearTimeout(el._t);
  el._t = setTimeout(() => el.classList.remove("show"), 1600);
}

function escapeHTML(str) {
  return str.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function renderBreadcrumbs() {
  const nav = document.getElementById("breadcrumbs");
  const parts = state.path.split("/").filter(Boolean);
  let html = `<a class="crumb ${parts.length === 0 ? "current" : ""}" data-path="/">根目录</a>`;
  let acc = "";
  parts.forEach((part, idx) => {
    acc += "/" + part;
    const isLast = idx === parts.length - 1;
    html += `<span class="crumb-sep">/</span>`;
    html += `<a class="crumb ${isLast ? "current" : ""}" data-path="${acc}">${escapeHTML(part)}</a>`;
  });
  nav.innerHTML = html;
  nav.querySelectorAll(".crumb:not(.current)").forEach((a) => {
    a.addEventListener("click", (e) => {
      e.preventDefault();
      navigate(a.getAttribute("data-path"), true);
    });
  });
}

function renderList() {
  const tbody = document.getElementById("file-list");
  const q = state.query.trim().toLowerCase();
  const list = state.items.filter((it) => !q || it.name.toLowerCase().includes(q));

  list.sort((a, b) => {
    if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
    let cmp = 0;
    if (state.sortBy === "name") {
      cmp = a.name.localeCompare(b.name, "zh-CN", { numeric: true, sensitivity: "base" });
    } else if (state.sortBy === "size") {
      cmp = a.size - b.size;
    } else if (state.sortBy === "time") {
      cmp = a.modTime - b.modTime;
    }
    return state.sortOrder === "asc" ? cmp : -cmp;
  });

  ["name", "size", "time"].forEach((k) => {
    const el = document.getElementById("ind-" + k);
    el.textContent = state.sortBy === k ? (state.sortOrder === "asc" ? "↑" : "↓") : "";
  });

  document.getElementById("item-count").textContent = `${list.length} 项`;

  if (list.length === 0) {
    tbody.innerHTML = `<tr><td colspan="4" class="empty">当前目录为空或无匹配项</td></tr>`;
    return;
  }

  const base = state.path === "/" ? "" : state.path;
  tbody.innerHTML = list.map((item) => {
    const fullPath = base + "/" + item.name;
    const href = encodePath(fullPath) + (item.isDir ? "/" : "");
    const icon = item.isDir ? folderSVG : fileSVG;
    const sizeText = item.isDir ? "-" : formatSize(item.size);
    const timeText = formatTime(item.modTime);
    return `
      <tr>
        <td class="col-name">
          <a class="item-link" href="${href}" data-dir="${item.isDir}" data-path="${escapeHTML(fullPath)}">
            ${icon}<span>${escapeHTML(item.name)}${item.isDir ? "/" : ""}</span>
          </a>
        </td>
        <td class="col-size">${sizeText}</td>
        <td class="col-time">${timeText}</td>
        <td class="col-act">
          ${
            item.isDir
              ? ""
              : (isPreviewable(item.name)
                  ? `<a class="preview-btn" href="${previewHref(fullPath)}" data-path="${escapeHTML(fullPath)}">预览</a>`
                  : "") +
                `<button class="copy-btn" type="button" data-url="${href}" data-name="${escapeHTML(item.name)}">复制</button>`
          }
        </td>
      </tr>
    `;
  }).join("");

  tbody.querySelectorAll('a[data-dir="true"]').forEach((a) => {
    a.addEventListener("click", (e) => {
      e.preventDefault();
      navigate(a.getAttribute("data-path"), true);
    });
  });

  tbody.querySelectorAll(".copy-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const url = new URL(btn.getAttribute("data-url"), window.location.origin).href;
      const name = btn.getAttribute("data-name");
      const cmd = `wget -O "${name}" ${url}`;
      try {
        await navigator.clipboard.writeText(cmd);
        showToast("已复制 wget 指令");
      } catch {
        showToast("复制失败");
      }
    });
  });
}

async function loadDir(targetPath) {
  const tbody = document.getElementById("file-list");
  tbody.innerHTML = `<tr><td colspan="4" class="empty">加载中...</td></tr>`;
  try {
    const resp = await fetch(`/api/list?path=${encodeURIComponent(targetPath)}`);
    if (!resp.ok) throw new Error(resp.statusText);
    const data = await resp.json();
    state.path = data.path || "/";
    state.items = data.items || [];
    const t = data.title || "go-http-file-server";
    document.title = t;
    const titleEl = document.getElementById("page-title");
    if (t === "go-http-file-server") {
      titleEl.innerHTML = '<span class="go-blue">g</span>o-<span class="go-blue">h</span>ttp-<span class="go-blue">f</span>ile-<span class="go-blue">s</span>erver';
    } else {
      titleEl.textContent = t;
    }
    renderBreadcrumbs();
    renderList();
  } catch (err) {
    tbody.innerHTML = `<tr><td colspan="4" class="empty">加载失败: ${escapeHTML(err.message)}</td></tr>`;
  }
}

function addCopyButton(pre) {
  const wrap = document.createElement("div");
  wrap.className = "md-pre-wrap";
  pre.parentNode.insertBefore(wrap, pre);
  wrap.appendChild(pre);
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "code-copy-btn";
  btn.textContent = "复制";
  wrap.appendChild(btn);
}

function buildMarkdownTemplate(absPath, raw) {
  const dirty = marked.parse(raw, { gfm: true });
  const clean = DOMPurify.sanitize(dirty, { USE_PROFILES: { html: true } });
  const tpl = document.createElement("template");
  tpl.innerHTML = clean;
  const baseURL = new URL(encodePath(absPath), window.location.origin);

  const used = new Set();
  tpl.content.querySelectorAll("h1,h2,h3,h4,h5,h6").forEach((h) => {
    const base = slugify(h.textContent) || "section";
    let id = base;
    for (let i = 1; used.has(id); i++) id = `${base}-${i}`;
    used.add(id);
    h.id = id;
  });

  tpl.content.querySelectorAll("img").forEach((img) => {
    const src = img.getAttribute("src");
    if (src) {
      try {
        img.setAttribute("src", new URL(src, baseURL).href);
      } catch {}
    }
    img.setAttribute("loading", "lazy");
    img.setAttribute("decoding", "async");
  });

  tpl.content.querySelectorAll("a").forEach((a) => {
    const href = a.getAttribute("href");
    if (!href || href.charAt(0) === "#") return;
    let u;
    try {
      u = new URL(href, baseURL);
    } catch {
      return;
    }
    a.setAttribute("href", u.href);
    if (u.origin !== window.location.origin) {
      a.setAttribute("target", "_blank");
      a.setAttribute("rel", "noopener noreferrer");
    }
  });

  tpl.content.querySelectorAll("pre").forEach(addCopyButton);

  return tpl;
}

function buildPlainTemplate(raw) {
  const tpl = document.createElement("template");
  const pre = document.createElement("pre");
  pre.className = "md-source";
  pre.textContent = raw;
  tpl.content.appendChild(pre);
  addCopyButton(pre);
  return tpl;
}

function paintPreview() {
  const p = state.preview;
  if (!p) return;
  const article = document.getElementById("md-content");
  if (p.source) {
    const pre = document.createElement("pre");
    pre.className = "md-source";
    pre.textContent = p.raw;
    article.replaceChildren(pre);
  } else {
    article.replaceChildren(p.template.content.cloneNode(true));
  }
}

function showPreviewUI(absPath) {
  const dir = dirOf(absPath);
  const name = absPath.slice(dir.length);
  document.getElementById("list-view").hidden = true;
  document.getElementById("preview-view").hidden = false;
  document.getElementById("search").hidden = true;
  document.getElementById("item-count").hidden = true;
  document.getElementById("preview-name").textContent = name;
  document.getElementById("preview-name").title = name;
  document.getElementById("preview-back").setAttribute("href", encodePath(dir));
  const rawHref = encodePath(absPath);
  document.getElementById("raw-link").setAttribute("href", rawHref);
  const dl = document.getElementById("download-link");
  dl.setAttribute("href", rawHref);
  dl.setAttribute("download", name);
  document.title = name;
}

function hidePreviewUI() {
  document.getElementById("list-view").hidden = false;
  document.getElementById("preview-view").hidden = true;
  document.getElementById("search").hidden = false;
  document.getElementById("item-count").hidden = false;
}

async function openPreview(absPath, push) {
  const token = ++previewToken;
  const dir = dirOf(absPath);
  const name = absPath.slice(dir.length);
  const markdown = isMarkdown(name);

  if (push) {
    history.pushState({ path: normPath(dir), file: name }, "", previewHref(absPath));
  }
  state.preview = null;
  showPreviewUI(absPath);
  window.scrollTo({ top: 0 });

  const article = document.getElementById("md-content");
  const toggleBtn = document.getElementById("md-mode-toggle");
  toggleBtn.hidden = !markdown;
  toggleBtn.disabled = true;
  toggleBtn.textContent = "源码";
  article.innerHTML = '<div class="md-status">加载中...</div>';

  if (normPath(dir) !== state.path) {
    await loadDir(normPath(dir));
    if (token !== previewToken) return;
  }
  document.title = name;

  try {
    const resp = await fetch(encodePath(absPath), { cache: "no-store" });
    if (token !== previewToken) return;
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    const len = Number(resp.headers.get("content-length") || 0);
    if (len > MAX_PREVIEW_BYTES) throw new Error("文件超过 5 MB，请直接下载");
    const raw = await resp.text();
    if (token !== previewToken) return;
    if (raw.length > MAX_PREVIEW_BYTES) throw new Error("文件超过 5 MB，请直接下载");
    if (raw.includes("\u0000")) throw new Error("疑似二进制文件，请直接下载");

    state.preview = {
      absPath,
      raw,
      template: markdown ? buildMarkdownTemplate(absPath, raw) : buildPlainTemplate(raw),
      source: false
    };
    toggleBtn.disabled = !markdown;
    paintPreview();
  } catch (err) {
    if (token !== previewToken) return;
    article.innerHTML = `<div class="md-status md-error">预览失败：${escapeHTML(err.message)}</div>`;
  }
}

function navigate(targetPath, push) {
  previewToken++;
  state.preview = null;
  hidePreviewUI();
  const norm = normPath(targetPath);
  if (push) {
    const url = norm === "/" ? "/" : encodePath(norm) + "/";
    history.pushState({ path: norm }, "", url);
  }
  return loadDir(norm);
}

document.querySelectorAll("thead th[data-sort]").forEach((th) => {
  th.addEventListener("click", () => {
    const key = th.getAttribute("data-sort");
    if (state.sortBy === key) {
      state.sortOrder = state.sortOrder === "asc" ? "desc" : "asc";
    } else {
      state.sortBy = key;
      state.sortOrder = key === "name" ? "asc" : "desc";
    }
    renderList();
  });
});

document.getElementById("file-list").addEventListener("click", (e) => {
  const a = e.target.closest(".preview-btn");
  if (!a) return;
  if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  openPreview(a.getAttribute("data-path"), true);
});

document.getElementById("md-mode-toggle").addEventListener("click", () => {
  if (!state.preview) return;
  state.preview.source = !state.preview.source;
  document.getElementById("md-mode-toggle").textContent = state.preview.source ? "渲染" : "源码";
  paintPreview();
});

document.getElementById("copy-md-link").addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(window.location.href);
    showToast("已复制预览链接");
  } catch {
    showToast("复制失败");
  }
});

document.getElementById("preview-back").addEventListener("click", (e) => {
  if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  navigate(state.path, true);
});

document.getElementById("md-content").addEventListener("click", (e) => {
  const a = e.target.closest("a");
  if (!a) return;
  const href = a.getAttribute("href") || "";
  if (!href || href.charAt(0) === "#") return;
  if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  let u;
  try {
    u = new URL(a.href, window.location.href);
  } catch {
    return;
  }
  if (u.origin !== window.location.origin) return;
  let pathname;
  try {
    pathname = decodeURIComponent(u.pathname);
  } catch {
    pathname = u.pathname;
  }
  if (isPreviewable(pathname)) {
    e.preventDefault();
    openPreview(pathname, true);
  } else if (pathname.endsWith("/")) {
    e.preventDefault();
    navigate(pathname, true);
  }
});

document.getElementById("md-content").addEventListener("click", async (e) => {
  const btn = e.target.closest(".code-copy-btn");
  if (!btn) return;
  const pre = btn.parentElement && btn.parentElement.querySelector("pre");
  if (!pre) return;
  try {
    await navigator.clipboard.writeText(pre.textContent);
    showToast("已复制代码");
  } catch {
    showToast("复制失败");
  }
});

document.getElementById("search").addEventListener("input", (e) => {
  state.query = e.target.value;
  renderList();
});

window.addEventListener("popstate", () => {
  let p;
  try {
    p = decodeURIComponent(window.location.pathname);
  } catch {
    p = window.location.pathname;
  }
  p = normPath(p);
  const file = new URLSearchParams(window.location.search).get("file");
  if (file) {
    const abs = resolveAbs(file, p === "/" ? "/" : p + "/");
    if (abs) {
      openPreview(abs, false);
      return;
    }
  }
  navigate(p, false);
});

initTheme();
initFont();
const initPath = normPath(decodeURIComponent(window.location.pathname));
const initialFile = new URLSearchParams(window.location.search).get("file");
loadDir(initPath).then(() => {
  if (!initialFile) return;
  const abs = resolveAbs(initialFile, initPath === "/" ? "/" : initPath + "/");
  if (abs) openPreview(abs, false);
});
