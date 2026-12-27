# 构建

Go 1.23.12；源码不依赖第三方 Go 库。使用标准库及 Win32 GDI API。

```sh
go test -count=1 -v ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-H windowsgui" -o QuickSnap.exe .
```

Windows CI 推送 vX.Y.Z 标签后进行 Windows GDI 合成测试、版本/许可证检查、编译、ZIP 及 Setup.exe（固定官方 Inno Setup 6.7.4 签名验证、实际引擎版本核对）及隔离安装、升级、卸载验证。每个版本需要 releases/vX.Y.Z.md 中文说明，发布双资产及 SHA256SUMS.txt。
公开包不得包含任何 Tesseract 可执行程序、DLL、模型、OCR 安装器或 OCR 压缩包；OCR 用户另从官方来源安装。LICENSE 为官方纯文本未修改版本 SHA256 ffcca38841adb694b6f380647e15f17c446a4d1656fed51a1e2041d064c94cc8，发布必须保留 NOTICE 与 Go-LICENSE。
