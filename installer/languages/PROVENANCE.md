# 简体中文安装语言文件来源

- ChineseSimplified.isl 原始文件未修改，从 Inno Setup 官方 jrsoftware/issrc 的 **is-6_7_4** 标签（commit **c2913c993858a781fcb455bac8b8949c1c366cb8**）下载；该发行的简体中文文件在 Unofficial 子目录，并未内置于 6.7.4 编译器安装包。
- 固定原始路径：https://raw.githubusercontent.com/jrsoftware/issrc/c2913c993858a781fcb455bac8b8949c1c366cb8/Files/Languages/Unofficial/ChineseSimplified.isl
- 实际下载来源为同一官方仓库固定标签 Contents API 原始响应：https://api.github.com/repos/jrsoftware/issrc/contents/Files/Languages/Unofficial/ChineseSimplified.isl?ref=is-6_7_4 ，Accept: application/vnd.github.raw+json。
- 已独立校验 SHA256：7d544b9bb1d142cfa11f2e5d3cc8abe2e55f8e066c5124e3772675aa236e1278；20,905 bytes / 418 行；UTF-8；LanguageID=$0804。Git 禁止此文件文本换行转换，构建再次验证原始哈希。
- 维护者 Zhenghan Yang / Kira；原作者项目及许可：https://github.com/kira-96/Inno-Setup-Chinese-Simplified-Translation 与其 LICENSE。保留原始文件 header 的版权/署名；Inno Setup 和 MIT 原许可文本见 third-party/。这些第三方许可不改变 QuickSnap 自有源码的许可。
- QuickSnapChineseFallback.isl 是本项目自行编写的简体中文常用安装提示；若经过校验的上游文件缺失或哈希不符，仅选用随已验证官方编译器提供的 Default.isl 加本项目中文提示。无网络依赖、无未知二进制。
