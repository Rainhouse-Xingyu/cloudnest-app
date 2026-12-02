# PDF 原生失败的安全诊断

6dadcd9 的 Linux 完整后端在单元阶段失败：`TestPDFRealRenderPropagatesOCRFailure`（0.05s）返回 `invalid or unsupported PDF`，OCR calls=0。同一日志确认AI取消修复所在包通过（3.648s）；后续完整集成、网络、AI与末尾检查没有执行。因此不能把6dadcd9记为全绿，也不能将这一PDF失败称为模型故障。

旧错误不足以区分源文件检查、Poppler子进程退出、元数据/页分隔或PNG校验。当前只补充诊断和重复测试，**没有宣称根因已修复**。它与此前未定位的Linux PDF失败是否同源，也尚未证实。

## 诊断边界

公开错误消息保持原常量，通过Unwrap保留errors.Is。内部记录代码定义的阶段、退出码/信号、stdout/stderr长度和已知运行时内存错误标志；不保留或打印原始stderr、工具/文档路径或PDF正文。内存标志只用于排查，不改变成功接受、重试或资源策略，不能从不可信解析器输出推导授权或放宽限制。

真实渲染失败用例仅在失败时输出这些安全字段；增加原生脚本向stderr写入合成canary后退出7的隐私回归，断言公开错误不变且安全诊断中没有canary。Reader还标记头、元数据、文本编码/分页、PNG与OCR结果校验，避免将所有ErrInvalid都猜作同一个子进程错误。

新增独立Linux `pdf-native` CI：安装实际Poppler，race下扫描PDF渲染连续50轮（3分钟watchdog），再运行完整PDF包（1分钟watchdog）。保留主后端原有单元和所有套件，没有接受额外错误或用重跑绿色清除失败。CPU15秒、地址空间/RSS768MiB、输出与原生调用期限保持原值。

## 本地证据

macOS私有Poppler26.11.0：真实渲染50轮通过，包8.921s；完整PDF九项顶层用例零跳过，包3.056s；完整Go单元race与vet/build通过。本地没有Linux执行环境；Linux amd64测试二进制仅交叉编译通过，不能写为Linux运行通过。最初该编译继承-race而CGO=0被工具链拒绝，改为明确的非race编译后成功；Mac的实际测试仍保留race。

602项源码/运行时指纹一致，[机器账本](PDF-NATIVE-DIAGNOSTICS-20261202.json)记录日志和源码SHA。新提交需要从Linux失败的实际阶段和退出信息继续定位；即使单轮通过，也不足以关闭这个间歇性问题。

6dadcd9九项CI原始日志已核对：[精确CI收据](AI-CANCEL-CI-20261202.json)。除完整后端PDF失败外，其余八项任务全部通过；两平台联调165.910s/239.121s、非UTC12.894s/14.563s及Release/严格签名/harness/打包完成。提高任务总预算后完整原生流程通过，不清除原15分钟取消记录，也不抵消当前PDF失败。

后续[Linux原生限制启动](PDF-NATIVE-LAUNCH.md)单独消除确认的Go限额后分配窗口。它不覆盖或改写本页诊断提交的范围，也不把未捕获的历史原生stderr猜作已复现根因。
