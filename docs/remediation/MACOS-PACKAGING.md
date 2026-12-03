# macOS发布包复核

G10新增`scripts/package-macos-app.py`。此前CI在构建/签名检查后只创建ZIP，没有解包后核对。现在只接受发布版`org.cloudnest.macos`、常规CloudNest可执行文件及arm64/x86_64双架构；归档前后分别执行严格签名校验，并比较完整bundle清单（相对路径、文件字节/长度、POSIX权限、目录和符号链接目标）。原App在打包期间变化或解包内容不同均拒绝完成。

使用系统ditto保留App归档结构，符合Apple的[Mac软件打包说明](https://developer.apple.com/documentation/xcode/packaging-mac-software-for-distribution)。输出必须是一个不存在的新目录，且不能在App内；已有输出不会覆盖。中间ZIP和JSON使用`.incomplete`名称，校验后发布ZIP、最后原子改名完成JSON。退出成功且同时存在ZIP和完成JSON才是完成记录，不提供断电持久性保证。

```sh
xcodebuild -project cloudnest_macos/CloudNest.xcodeproj -scheme CloudNest \
  -configuration Release -destination 'generic/platform=macOS' \
  -derivedDataPath /tmp/cloudnest-build build
python3 scripts/package-macos-app.py \
  /tmp/cloudnest-build/Build/Products/Release/CloudNest.app \
  /tmp/cloudnest-package-new
```

两个输出为`CloudNest.zip`和`CloudNest-package.json`。JSON包含应用ID/版本/最低系统、架构、可执行文件和bundle清单摘要、ZIP大小/摘要、原包及解包签名结果。打包时checkout SHA和dirty状态明确命名为`packaging_checkout_*`，不是任意输入二进制的构建来源证明。CI中应结合同一run的checkout、构建、打包步骤与artifact使用；本地调用必须自行关联相应构建记录，不能用当前checkout给旧二进制背书。

CI现在在macOS26和Xcode27上使用`scripts/test-macos-package.py`，对实际签名Universal产物执行正向归档复核和七类拒绝，并上传ZIP、包清单和检查结果。没有替换真实工具或使用假签名响应：

| 实际检查 | 本地结果 |
| --- | --- |
| 最终检查器批次的Universal App归档/解包 | 8项bundle清单一致；两端严格签名、双架构与可执行文件摘要通过 |
| 已有输出目录 | 拒绝，原ZIP/JSON摘要不变 |
| 输出目录在App内 | 拒绝，不创建路径，避免将正在写的归档包进自身 |
| 顶层App为符号链接 | 拒绝，不创建输出 |
| 复制品将可执行文件改成0644 | 严格签名仍有效；初版误接受已复现，增加执行权限检查后拒绝 |
| 复制品可执行文件翻转一个字节 | 真实codesign拒绝，不创建输出 |
| 复制品修改bundle ID后重新ad-hoc签名 | 签名有效但应用ID不符，拒绝 |
| 复制品用lipo裁成arm64后重新ad-hoc签名 | 签名有效但缺少x86_64，拒绝 |

新增0644用例在修复前实际失败：签名仍有效，初版生成了不可执行App的ZIP。现显式检查执行权限，同一用例和其余六类检查通过，原失败日志摘要保留。最终产品测试驱动退出0；原App字节不变，604项产品源码/工具链指纹与实际构建记录一致，脚本SHA单独记录。见[本地机器账本](MACOS-PACKAGING-20261202.json)。新CI结果按对应提交单独核实。首次本地包清单曾将checkout字段叫source_commit；在发布前修正命名与来源边界，并用最终脚本重新执行全部检查。

本批没有启动解包后的正式入口、安装到Applications或验证Gatekeeper。当前工程仍是ad-hoc本地/CI构建；[Apple公证流程](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)需要分发签名和公证步骤，不能由codesign完整性检查替代。未上传Apple公证服务、改系统安全设置或访问个人钥匙串；安装/分发及其余G10/G11工作继续。

90011dd十项CI与原始日志现已全部核实通过，包含macOS26与Xcode27的实际归档解包和七类拒绝、清单上传；[精确收据](MACOS-PACKAGING-CI-20261202.json)。后续Go服务端/Agent发布变更单独验证，不混用本批结果。


后续补充[只读DMG与安装复制验收](MACOS-DMG.md)：真实镜像checksum/挂载、严格签名/双架构、私有Applications复制及五项守卫通过，包含未挂载设备清理。它不代表正式入口启动或Apple公证，新CI按实际提交另核对。原ZIP流程和七项检查保留。
