package main

// version 是当前二进制的版本号。🔖
//
// 📌 它既会出现在 `--version` 的输出里，也会显示在启动横幅中。
// 正式发布时，scripts/build.py 会通过
//
//	go build -ldflags "-X main.version=<tag>"
//
// 在链接阶段覆盖这个变量的值，因此源码中的数字只是本地构建的兜底默认值。
var version = "0.4.0"
