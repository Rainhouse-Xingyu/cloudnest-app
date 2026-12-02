# 真实模型与HTTP/2传输混合负载

2026-12-02 在当前实际主机 Apple M2 / 8GiB / macOS27.2.1 / Go1.26.11 验证。硬件来自本轮sysctl读取，不沿用较早M1机器记录。本次使用已经安装的 `qwen3-vl:2b-instruct`，完整digest `afc393e3572c07db0bc84aa460d928a16c75f3fbb9ca9e0dccc4fbd2dafb573e`；没有下载、删除或强制卸载模型。全部编译在推理前完成。

## 执行链路

全新隔离MySQL/Redis及私有物理文件，两个合成用户各上传一个8MiB对象。真正TLS服务启用HTTP/2，四条下载以每流512KiB/s开始，收到四条流首批字节后发起真实摘要请求。一个下载在128KiB后取消，以同一强ETag和精确Range继续，必须206且拼接后SHA一致；其他三条完整下载必须成功。

连接追踪仅附在CloudNest请求上：四条流、摘要及续传实际只观察到一条TLS连接。Bob在负载中尝试Alice的下载和摘要均403；Alice真实摘要保留源中备份/恢复事实、文件/模型身份，数据库source_hash/OCR原文和唯一成功任务历史核对通过，结束后读取租约释放、模型digest不变。没有背景索引worker，也没有用模拟模型响应代替推理。

最终用例19.02s，包21.822s（race）。客户端摘要请求4.887s，开始时四条流均活跃；四条流各约16.03–16.05s、8,388,608字节，合计32MiB且逐流摘要相符；一条取消续传成功。进程峰值RSS246,497,280字节（235.08MiB）**包括同进程的测试驱动和TLS服务，不包括外部Ollama/MySQL/Redis**。它不能与此前独立非race服务RSS直接比较，也不是整机内存峰值或硬上限。

[原始收据](MODEL-TRANSFER-LOAD-20261202.json)和[验证账本](MODEL-TRANSFER-LOAD-VALIDATION-20261202.json)保存各流字节/摘要、模型、时间、源码及日志SHA；604项源码/运行时指纹前后相同，相关tagged vet、脚本/仓库检查通过。固定合成内容、刚上传的暖缓存、小并发和本机回环结果，不代表冷盘、长文模型质量、全局/跨实例公平带宽或大规模压力能力。实际并发窗口是摘要HTTP请求与四条数据流重叠，不推断GPU内部每个时刻的调度。

## 原始失败与复现

第一轮内容/模型/权限验证通过（19.05s，包21.789s），当时尚未加入连接追踪。加追踪后有一轮断言失败（18.99s，包20.658s）：把同一context用于最终Ollama元数据校验，计入第二条上游连接。后续把追踪限定到CloudNest请求，**保留严格单连接断言**再实际执行，得到上述最终结果；没有修改产品网络逻辑或隐藏失败记录。

```sh
CLOUDNEST_TEST_AI_MODEL=1 \
CLOUDNEST_TEST_MODEL_LOAD_REPORT=/absolute/new-model-load.json \
  ./scripts/test-model-transfer-load.sh
```

macOS沿用TESTING的私有MySQL/Redis环境，执行时启用GOFLAGS=-race。Linux脚本仅新建受守卫的测试容器，Go驱动在主机访问回环Ollama。报告路径必须是新的绝对路径，0600独占创建。不读取生产.env或写入真实数据。CI新增此标签的**编译验证**，没有Ollama的CI不执行实际模型；不能把编译步骤写成模型验收。
