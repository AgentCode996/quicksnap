# 构建

Go 1.23.12；源码不依赖第三方 Go 库。使用标准库及 Win32 GDI API。

```sh
go test -count=1 -v ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-H windowsgui" -o QuickSnap.exe .
```

Windows CI 推送 vX.Y.Z 标签后仅进行 Windows GDI 合成测试、版本/许可证检查、编译、ZIP 及 Setup.exe（固定官方 Inno Setup 6.7.4 签名验证、实际引擎版本核对）及隔离安装、升级、卸载验证。不自动发布或上传二进制。只有在维护者已明确授权公开发行后，才可在对应标签手动执行 workflow_dispatch 并设置 publish=true，公开双资产及 SHA256SUMS.txt。每个版本需 releases/vX.Y.Z.md 中文说明。
公开包不得包含任何 Tesseract 可执行程序、DLL、模型、OCR 安装器或 OCR 压缩包；OCR 用户另从官方来源安装。LICENSE 为官方纯文本未修改版本 SHA256 ffcca38841adb694b6f380647e15f17c446a4d1656fed51a1e2041d064c94cc8，发布必须保留 NOTICE 与 Go-LICENSE。

简体中文来自官方固定 commit c2913c993858a781fcb455bac8b8949c1c366cb8 的 Unofficial 语言文件，独立验证 SHA256 7d544b9bb1d142cfa11f2e5d3cc8abe2e55f8e066c5124e3772675aa236e1278，CI 再次核对。异常时回退签名 Default.isl 和自编中文常用提示。

版本资源或卸载注册可能含首尾空白/NUL；统一 Version-Check.ps1 只移除边界填充，严格验证确切 X.Y.Z 和可选第四段0。实际版本错误、内部空白、非零第四段被拒绝。
