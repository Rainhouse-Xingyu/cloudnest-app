# 原生键盘与检查器辅助功能

2026-12-02在当前M2/8GiB、macOS27.2.1上，使用真实私有MySQL/Redis/回环TLS后端和复用发布版App/Core视图的独立入口验收。入口使用内存会话库及固定测试证书，不访问正式会话钥匙串；本轮没有钥匙串提示、模型推理或正式数据操作。

## 实际问题与修复

选择`Preview.txt`后，原检查器在辅助功能树中只有`名称 = Preview.txt txt 78 bytes 1`，类型、大小、版本标签丢失。单独使用原生`LabeledContent`不足以保留这些标签。

`FileInspector.field`现在为每个字段建立带名称和值的独立容器，保留可视原生Form布局和版本历史按钮。采用SwiftUI的[容器语义](https://developer.apple.com/documentation/swiftui/accessibilitychildbehavior/contain)和[标签/值修饰器](https://developer.apple.com/documentation/SwiftUI/View-Accessibility)。最终实际树的节选如下，角色为容器：

```text
名称 → Preview.txt
类型 → txt
大小 → 78 bytes
版本 → 1
版本历史… [button]
修改时间 → Dec 2, 2026 at 8:20 AM
```

切到`Version history.txt`后版本为2；按钮打开真实当前2/原始1的列表，Escape关闭。目录仅显示名称、类型和修改时间。方向键与Shift多选两个文件后，旧详情清除为“已选择2个项目”；重新单选恢复对应值。最终窗口截图也核对了Form字段和按钮完整可见。

保留中间未通过变体：只有显式label/value时角色未知；补静态文本角色后又被聚合；无名称容器仍聚合；只有容器名称时值没有暴露。最终在容器上明确名称和值后，两者均可读取。各变体文件SHA和观察分别记录，不用中间构建成功代替语义验收。

## 键盘实测

| 范围 | 实际结果 |
| --- | --- |
| 登录 | Tab依次输入服务器/用户名/密码，Return登录真实私有服务 |
| 文件夹 | ⌘⇧N打开命名表单且焦点位于名称；Return创建后列表显示新目录，后端POST200 |
| 选择 | 原生Table的方向键、Shift多选通过；检查器不会保留之前单选详情 |
| 检查器 | ⌘⌥I显示/隐藏，选中项目改变时名称/类型/版本等同步 |
| 预览 | 基线⌘Y、最终空格均打开系统Quick Look，显示后端实际测试文本；Escape返回 |
| 版本 | 有标签的按钮读取两版真实记录；Escape返回 |
| 筛选与导航 | 过滤测试目录/清除、侧栏方向键切换文件/照片/回收站/传输/AI；工具栏和AI输入具有标签 |
| 回收确认 | ⌘Delete打开对一次性测试目录的确认；Escape取消，目录保留 |
| 刷新/结束 | ⌘R触发真实列表请求；最终⌘Q后应用从运行清单消失，私有后端以stop标记正常结束 |

基线夹具442.02s（包445.007s），修复复验夹具706.09s（包709.050s），均正常通过。更早夹具在续跑间隔中达到20分钟时限、以及一次清单生成前启动构建的FileNotFoundError均保留，不算产品失败或成功。普通Swift注册113项，实际85项、28项opt-in跳过，0.139s；它覆盖未改变的Core，不含App辅助功能断言。最终同源码Universal Release（x86_64/arm64）及严格签名校验通过；签名仍为ad-hoc，不是公证分发。新提交CI另核对。

604项运行源码/工具链指纹在每次构建和观察期间固定；各变体相对基线仅`App/FileBrowserView.swift`变化。具体SHA、原观察和边界见[机器账本](MACOS-KEYBOARD-ACCESSIBILITY-20261202.json)。本轮不代表完整VoiceOver/Switch Control人工操作、多显示器、安装或公证发布验收；G10/G11继续。

5fa1a48十项CI及原始日志全部通过，含两平台Release/严格签名/harness/打包和完整后端；[精确收据](MACOS-KEYBOARD-CI-20261202.json)。CI编译检查器修复，实际AX观察仍来自上述本地验收，不宣称CI执行了VoiceOver或桌面操作。
