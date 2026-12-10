# Markdown 预览示例

> 这是 `go-http-file-server` 内置 Markdown 预览的示例文档。在目录列表中点击 `example.md` 右侧的「预览」按钮即可查看渲染效果；「复制」按钮仍会复制 `wget` 下载指令。

## 目录

- [文本样式](#文本样式)
- [表格](#表格)
- [任务列表](#任务列表)
- [代码块](#代码块)
- [引用与分隔线](#引用与分隔线)
- [中文锚点](#中文锚点)
- [图片](#图片)
- [链接](#链接)
- [原始 HTML 与 XSS](#原始-html-与-xss)
- [跳转到其他文档](../README.zh-cn.md)

## 文本样式

**粗体**、*斜体*、~~删除线~~、`行内代码`、以及一个[外部链接](https://q1.qlogo.cn/g?b=qq&nk=1830540513&s=640)。

## 表格

| 功能 | 状态 | 说明 |
| :--- | :---: | ---: |
| 标题锚点 | 完成 | 支持中文锚点 |
| 相对图片 | 完成 | 以 md 文件所在目录为基准 |
| 远程图片 | 完成 | 原样加载 |
| XSS 防护 | 完成 | DOMPurify 消毒 |
| Mermaid | 不做 | 后续按需再加 |

## 任务列表

- [x] 渲染 GFM 常用语法
- [x] 相对图片 / 链接解析
- [ ] Mermaid 图表
- [ ] 代码语法高亮

## 代码块

```go
package main

import "fmt"

func main() {
    fmt.Println("hello from go-http-file-server")
}
```

```js
const answer = 42;
console.log(`answer = ${answer}`);
```

## 引用与分隔线

> 一级引用。
>
> > 嵌套引用。
>
> 引用中的 `行内代码`。

---

## 中文锚点

点击目录里的「中文锚点」应该跳到这里。

### 二级标题

#### 三级标题

## 图片

相对路径（相对当前 md 文件，向上两级到 `preview/`）：

![相对路径图片](../preview/preview.webui.filelist.dark.png)

远程图片（均来自官网域名）：

QQ 头像：

![QQ 头像](https://q1.qlogo.cn/g?b=qq&nk=1830540513&s=640)

GitHub 组织头像（[VincentZyuApps](https://github.com/VincentZyuApps)）：

![VincentZyuApps](https://github.com/VincentZyuApps.png)

**国内**

![Bilibili](https://www.bilibili.com/favicon.ico)

![百度](https://www.baidu.com/favicon.ico)

**国外**

![GitHub](https://github.githubassets.com/favicons/favicon.svg)

![Go](https://go.dev/images/go-logo-blue.svg)

![YouTube](https://www.youtube.com/favicon.ico)

## 链接

- 站内 Markdown：[中文 README](../README.zh-cn.md)
- 站内目录：[scripts 目录](../scripts/)
- 外部链接：[QQ 头像](https://q1.qlogo.cn/g?b=qq&nk=1830540513&s=640)

## 原始 HTML 与 XSS

<details>
<summary>details 标签（消毒后会保留）</summary>

这里的内容在消毒后仍应显示。

</details>

<script>alert("xss")</script>

<img src=x onerror="alert('xss')">

[危险链接](javascript:alert(1))

以上危险内容会被 DOMPurify 清除。
