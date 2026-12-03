# Linux PDF 原生限制启动

已确认的结构问题：旧Linux路径先在Go helper中设置768MiB地址空间上限，再调用 `unix.Exec`。核对本次Go1.26.11及x/sys0.49源码可见，后者委托给 `syscall.Exec`，此时仍会构造C字符串和指针切片，存在受限后的Go内存分配窗口。race构建同样经过该路径。这里证明的是执行链路的脆弱点，**没有证明6dadcd9或更早PDF失败都由它造成**；原始故障缺少native stderr/阶段，新增诊断的Linux50轮也未复现。

## 运行行为

Linux现在由固定绝对路径 `/usr/bin/prlimit` 原生进程设置限制后exec实际Poppler，不再重新启动Go/race helper解析链路。固定参数设置CPU15秒、FD64、core0、普通文件增长0、AS768MiB；继承的更严格软/硬上限继续保留。`prlimit` 支持在运行命令前设置软/硬限额，单位和执行语义见[手册](https://man7.org/linux/man-pages/man1/prlimit.1.html)；其原生执行路径在设置限额后调用exec，见[util-linux源码](https://github.com/util-linux/util-linux/blob/master/sys-utils/prlimit.c)。

缺少该工具或无法构建受限命令时返回工具不可用，不回退到不受限解析。没有shell拼接，也不查运行时PATH。Linux部署需安装 `poppler-utils` 和 `util-linux`，AI_PDF_BIN_DIR仍指向实际Poppler目录。Python3仅用于CI的内核限制测试，服务运行不依赖它。

保持相同的源文件FD3、只读普通文件校验、独立进程组、最小LC_ALL/HOME/TMPDIR环境、20秒墙钟、输出上限及取消后等待退出。Linux的硬AS与macOS的RSS监测仍分别处理。macOS继续使用原Go helper设置CPU/FD/core/文件增长并监测RSS，不声称获得硬RSS保证；其限制也保留继承的更严格软值。两个PDF活动名额及OCR/文本/PNG/摘要校验不变。

## 验证

Mac私有Poppler26.11.0实际渲染50轮通过（包9.066s），完整九项PDF（3.165s）、全Go单元race/vet/build及Linux amd64交叉编译通过；603项源码/运行时指纹一致。[验证账本](PDF-NATIVE-LAUNCH-20261202.json)保存源码和日志SHA。Linux新用例由真正的原生子进程读取FD3，核对AS软硬上限，并申请超过上限的私有匿名虚拟映射，断言被拒绝；不写入这块大内存，避免用物理内存压力冒充限制测试。既有真实脚本继续核对CPU/FD/core/AS和环境秘密不继承。

Linux实际运行按本批精确提交CI核实，本地不能执行Linux二进制。父ad85b7f十项CI全绿：完整后端387.605s、网络97.594s、AI50项零跳过90.323s、末尾检查完成，PDF50轮及完整包和双平台Release/签名/harness/打包通过，见[CI收据](PDF-DIAGNOSTIC-CI-20261202.json)。父提交仍是诊断版本，不包含此原生启动调整；其绿色不替代新代码验收，也不关闭原始故障的历史根因不确定性。

50774c5精确提交十项CI与原始日志全部核对通过，见[原生启动CI收据](PDF-NATIVE-CI-20261202.json)：Linux实际内核AS/FD用例0.01s、渲染50轮包6.681s、完整PDF包1.402s；完整后端548.942s、网络98.855s、AI50项零跳过129.007s和末尾检查完成；双平台全部原生验证与其他任务通过。确认本实现实际运行，不将其倒推为所有历史错误的唯一根因。
