# QuickSnap 轻截公开版 v1.0.9

Windows x64 本地截图工具。全局快捷键截取任意矩形区域，编辑后直接复制原图或压缩图；支持 GIF、标注、主题、离线可选 OCR。公开版为独立项目，不包含第三方 OCR 二进制安装包，也不会自动下载 OCR。

## 下载与安装

源码可按 LICENSE 下载、阅读与构建。由维护者另行确认公开二进制发行后，可从公开发行页 https://github.com/AgentCode996/quicksnap/releases 下载：
- 推荐双击 Setup.exe，当前用户中文向导，可选择桌面/开始菜单快捷方式。
- 便携 ZIP：完整解压，直接打开 QuickSnap.exe，无需安装。
- 下载前确认发行来源，通过 SHA256SUMS.txt 校验。程序与安装器暂无本项目代码签名。
- 公开版使用独立用户配置目录 QuickSnapPublic；安装路径为当前用户的 Programs/QuickSnapPublic，不覆盖其他安装。

## 使用

- Ctrl+Alt+A 框选截图，支持冻结右键菜单与多显示器；Esc 取消。
- 编辑器图标工具栏支持矩形、箭头、画笔、撤销、复制原图、压缩复制、压缩文件、保存 PNG、文字识别、动图与关闭。标注采用内存双缓冲。
- 压缩依据实际编码字节选择 PNG/JPEG，必要时调整质量/尺寸。粘贴的实际字节受目标应用影响；“压缩文件”用于粘贴压缩文件本身。
- Ctrl+Alt+G 框选录制 GIF，再按一次停止，最多 15 秒（约 5fps）。
- 浅色、深色、跟随系统主题与开机启动均为可选设置。公开 GitHub 默认更新源 https://github.com/AgentCode996/quicksnap；旧公开仓库别名会自动迁移，自定义或停用设置保持不变。公开 GitHub 更新通过匿名 HTTPS 检查，无需 GitHub 登录、不会读取 Git 凭据，用户确认下载并验证 SHA256 后自行运行升级。
- 截图、压缩、GIF、标注和 OCR 均在本机处理，不上传截图。

## 可选离线 OCR：自行安装第三方引擎

公开版不会再分发 Tesseract 或任何第三方 DLL/模型；未安装 OCR 不影响截图、标注、压缩及 GIF。

1. 从 Tesseract 项目官方安装说明 https://tesseract-ocr.github.io/tessdoc/Installation.html 和官方发行页 https://github.com/tesseract-ocr/tesseract/releases 获取 Windows OCR 引擎。自行阅读其许可、核对发布者并安装，不要从不明下载站获取。
2. 安装简体中文（chi_sim）和英文（eng）语言数据。如果安装器没有提供，可自行从官方 https://github.com/tesseract-ocr/tessdata_fast 获取对应的 chi_sim.traineddata、eng.traineddata，放入 tesseract.exe 同级的 tessdata 目录，遵守其许可。
3. QuickSnap 在常见安装路径检测已安装的 tesseract.exe。点击编辑工具栏“文字”时，如未找到可手动选择已安装的 tesseract.exe；程序会检查本地语言数据。每次识别仅将当前选区临时文件交给本地引擎，识别完成删除临时文件，不使用云端 OCR。
4. 文字识别结果可能有误，请人工核对工程数字、单位与关键内容。OCR 引擎及语言数据由用户独立安装、管理与更新。

## 许可与商业授权

本项目自有源码按 **PolyForm Noncommercial License 1.0.0** 提供，详见未经修改的官方 [LICENSE](LICENSE) 和 [NOTICE](NOTICE)。个人研究、学习、爱好及符合许可证条件的非商业、公益和教育用途可使用；具体权利义务以正式许可文本为准。

**任何许可证未授权的商业使用，须另行取得 SimpleAI / AgentCode996 的授权。** 请通过本项目 GitHub Issues 或 [GitHub 组织主页](https://github.com/AgentCode996) 联系权利人，未获得授权前不得将软件用于商业用途。不要在公开 Issue 中填写私人联系方式或商业机密。

本项目是源码公开、非商业许可软件，并非 OSI 定义的开放源代码许可证。第三方软件保留各自许可，不受本项目非商业许可的重新许可；详见 [THIRD-PARTY.txt](THIRD-PARTY.txt)。

## 云端构建与边界

使用官方 Go 1.23.12；Windows CI 默认仅执行核心测试、合成 GDI 测试、构建压缩包及正式安装器自检，不公开或上传二进制资产。只有维护者获得明确发布授权后，才能手动启用发布开关。简体中文源文件采用官方固定提交中经 SHA256 独立校验的社区翻译，异常时回退到官方签名默认资源与本项目原创中文提示。无 OCR DLL 或模型进入 Git 历史与发行包。真实 Windows 桌面交互、外部 OCR 引擎与特定 GPU/应用菜单兼容性须实机验证。安全桌面与受保护内容不保证可抓取。

## 托盘与原图文字选择（v1.0.9）
- 默认关闭主窗口只隐藏到系统通知区。截图/动图快捷键仍有效；通知区图标单击恢复，右键可打开、截图、GIF、设置或真正退出。可关闭“关闭到托盘”选项。开机自启动及开机隐藏均为可选设置，默认不开启。
- OCR 在原图编辑区域定位词块，拖选后按 Ctrl+C 复制选择，也可选择复制全文；按 Esc 或标注按钮退出 OCR 选择。OCR 区域以实际识别词块为粒度，不保证逐字选取。原图通过标准输入交给本地 OCR，不创建永久截图文件。识别结果及工程数字仍须人工核对。
- 安装更新前请通过托盘菜单选择“退出”，不要仅关闭主窗口。
