# Foldora O3（XRing O3 / Mali-G2-Ultra-NX 优化分支）

本仓库基于上游 [`tiann/iDroid`](https://github.com/tiann/iDroid) 的 `exp/iphone-duo`（`e52fbb82`）并合并至 `main`（`c265f1a5`），针对**小米 18 Fold / 玄戒 O3**（`Mali-G2-Ultra-NX MC16`，驱动 `v1.r56p0-15bet0`，Vulkan `1.4.341`，折叠屏外屏 `1398×2034` / 内屏 `2007×2853`）进行了 GPU、折叠屏大屏显示、网络与相机适配优化。

## O3 1536 · Duo 高刷新率、图标动画与折叠切屏

Foldora O3 · `dev.idroid.o3` · `0.13.0-1536-o3`（1536）。
下载链接：https://pan.quark.cn/s/cd4c97b7032d
- **高刷新率与滑动**　Duo 使用固定刷新节拍时关闭 APT，修复桌面和网页帧率减半的问题。「Duo 滑动节奏」保留 A 默认调度和 E 触摸大核调度，新增 G、H、I。G 取消宿主指定的显示时间，H 缩短内屏排队和展开等待，I 在 G 的基础上提前检查内屏积压帧和展开后的下一帧。切换后重启 Duo 生效。[#16](https://github.com/zygame/iDroid_o3/pull/16)
- **图标动画与热启动**　轻触图标前后提前调配 CPU 资源，优先处理启动动画和桌面合成，减少重复显示和过期帧积压。应用回到前台时不再同步等待 GPU 回复。[#14](https://github.com/zygame/iDroid_o3/pull/14) · [#15](https://github.com/zygame/iDroid_o3/pull/15)
- **GPU 资源复用**　分配大纹理时优先复用已释放的匹配内存块。内存压力较低时短暂保留可复用块，减少反复分配。回收映射内存期间允许合成服务继续提交画面。[#14](https://github.com/zygame/iDroid_o3/pull/14) · [#15](https://github.com/zygame/iDroid_o3/pull/15) · [#16](https://github.com/zygame/iDroid_o3/pull/16)
- **折叠切屏与性能浮层**　提前准备内屏显示缓冲，缩短切换分辨率后下一帧的等待，避免外屏迟到的电源事件干扰切屏。内屏刷新率持续回落时重新请求高刷。修复小屏竖屏浮层被遮挡的问题，区分客体提交帧率和实际上屏帧率，导出日志新增点击、切屏与合成停顿记录。[#16](https://github.com/zygame/iDroid_o3/pull/16)
- **视频与相机**　修复 Duo 的 H.264 软件解码绿屏问题。固件不匹配时清理失效补丁，继续执行 CarPlay 和容器维护。相机监听异常时在前台重建监听，保留已有连接，避免旧页面抢占新连接。[#12](https://github.com/zygame/iDroid_o3/pull/12) · [#13](https://github.com/zygame/iDroid_o3/pull/13)
- **旧版迁移与系统服务**　补全旧 Sileo 安装识别和卸载前检查，保留用户确认与客体启动参数。恢复 Rootless 正常启动时的软件包 IOKit 服务。iOS 和 tvOS 在新 Hook 与守护进程就绪后再清理旧服务。DNS 日志兼容统一守护进程和旧版独立服务，O3 发布包新增签名前的文件完整性与源码版本校验。[#13](https://github.com/zygame/iDroid_o3/pull/13)

## O3 1535 · Irisin、Duo 无线 CarPlay 与上游修复

Foldora O3 · `dev.idroid.o3` · `0.13.0-1535-o3`（1535）。

- **软件包环境**　Irisin 取代 Sileo，支持 RootHide 和 Rootless。旧 Sileo 环境保留到用户确认删除，旧软件包和设置需重新安装。设置入口在「设备」。
- **Duo 无线 CarPlay**　Android 16 及以上可在 `files/duo/ikernel.args` 添加 `--carplay` 后重启。连车仍待真机验证。
- **上游修复**　包括屏幕使用时间、相机监听器重启、GPU 退出恢复和固件写入同步。详见 [#10](https://github.com/zygame/iDroid_o3/pull/10) 和 [#11](https://github.com/zygame/iDroid_o3/pull/11)。

## O3 1534 · Duo 展开分栏、VPN 联网判断与 H.264 诊断

Foldora O3 · `dev.idroid.o3` · `0.12.0-1534-o3`（1534）。沿用 1533 签名，可覆盖升级。GPU、刷新率和内存回收策略保持不变。

- **展开分栏**　合入 [#8](https://github.com/zygame/iDroid_o3/pull/8)（[@zygame](https://github.com/zygame)）。内屏铰链角度达到 160° 时向 Duo 报告 180°，低于 155° 再退出展平状态。切屏时清除过期角速度，减少完全展开后分栏应用跳回对半布局的情况。半开仍传递折叠姿态。
- **VPN 联网判断**　合入 [#7](https://github.com/zygame/iDroid_o3/pull/7)（[@zygame](https://github.com/zygame)）。保留 VPN 底层网络类型，向 iOS 提供 TUN 对端网关信息，减少应用误报离线。实际流量仍由 Android 路由。
- **H.264 绿屏**　1533 的对照视频中仅 C 绿屏。参考 [tiann/iDroid #2892](https://github.com/tiann/iDroid/pull/2892)（[@TangYuanqing](https://github.com/TangYuanqing)），修正只读探针的分支偏移计算，记录上限从 6 处提高到 32 处，覆盖本次发现的 13 处候选。升级后自动重新采集。尚未修改解码器，C 仍可能绿屏。
- **构建测试**　补齐 IPC 和指令兼容性测试的进程及内存接口桩，修复主机测试链接失败。

## O3 1533 · Duo 内存压力、绘制等待与 H.264 绿屏核验

Foldora O3 · `dev.idroid.o3` · `0.12.0-1533-o3`（1533）。沿用 1532 的签名、A/E 选项、刷新率策略和 GPU Private 分配池。支持覆盖升级。

- **内存压力实验**　Duo 上 Android 的可用内存低于总量 12% 时，将 GPU 宿主中从未上屏且已经空闲的表面缓存上限从 4 个、56 MiB 降到 2 个、28 MiB。比例回升到 16% 时恢复。只在现有回收路径处理，保留正在使用和上过屏的缓冲。没有提高进程清退强度。1532 卡顿时观察到内存回收，尚未证实换页是主因。
- **核对卡顿时间**　`ikernel.log` 的 `Duo mem` 每约 5 秒采样，压力期约 2 秒。记录单调时间、可用内存、已用交换空间、系统累计换入换出页数与 PSI 部分和完全阻塞微秒数，以及 GPU 宿主、SpringBoard 和 backboardd 的 PID、RSS、VmSwap 和累计主缺页。无权读取时记为 -1。累计值需比较相邻样本，进程计数只在 PID 相同时比较。`device.txt` 中 `extra_idle_evictions` 统计压力策略多回收的缓冲个数。
- **绘制耗时**　新增按进程、显示器及交换 ID 配对的 `pair_wall` 和相邻配对结束到下次开始的 `pair_gap`。允许跨线程匹配经过时间，CPU 时间仍限同线程。已确认的画面复制分为提交到宿主收到复制回复的 `copy_reply`、回复到等待线程重新拿到锁的 `copy_wake`。
- **H.264 绿屏核验**　参考 [tiann/iDroid #2892](https://github.com/tiann/iDroid/pull/2892)（[TangYuanqing](https://github.com/TangYuanqing)）的重复帧号问题。启动时仅对已识别的 Duo 24B91034 缓存只读检查 H264SW 候选位置、邻近分支和上下文摘要，结果写入 `fwprep-job.log` 的 `Duo AVC probe`。另计双平面 YUV 表面布局请求，包含相机等其他来源。未将普通 iPhone 的地址或指令写入 Duo，尚未修复绿屏。需对照同一播放器中的测试片段并核实 Duo 固件。

## O3 1532 · Duo 滑动延迟、折叠后刷新率与 GPU 内存对照

Foldora O3 · `dev.idroid.o3` · `0.12.0-1532-o3`（1532）。沿用 1531 签名和安装 ID，支持覆盖升级。保留 A、E 选项和原有选择。用正常 GPU 启动和自动刷新率，切换模式后重启 Duo。

- **E 模式滑动**　1531 的一次内屏测试中，120 Hz 拖动期间有 1440 帧带显示时间目标，其中 1273 帧被安排额外等待至少三个刷新周期。1532 在接受 120 Hz、未受限的拖动和抬手后 240 ms 内，将调度器附加的等待限制在一个刷新周期。旧策略下的延迟反馈不参与新策略的升降判断。A 仍用原有等待策略。缩短等待可能增加错过显示时机的次数，实际帧率和功耗待实测。
- **E 模式刷新率**　折叠或 Surface 重建后合并复查请求，延迟 300 ms 采样。持续滑动也可触发限频复查。内屏请求 120 Hz 且连续四段 VSync 确认为 60 Hz 时，最多每 3 秒重新请求一次图层刷新率。保留省电、热限制、外接屏及画中画保护。
- **GPU 内存实验**　A、E 共用较小的分配池。暂时回退 [#5381](https://github.com/tiann/iDroid/pull/5381)，恢复 [#5372](https://github.com/tiann/iDroid/pull/5372) 的 Private 32 MiB 分配单元、单个备用单元及 1 秒空闲策略。保留 [#5382](https://github.com/tiann/iDroid/pull/5382)、[#5402](https://github.com/tiann/iDroid/pull/5402) 的缓存与预加载。上述 PR 作者均为 [weishu (@tiann)](https://github.com/tiann)。实际显存峰值与重新分配开销需跨版本对比。
- **日志**　`device.txt` 新增同线程匹配 SwapBegin 到 SwapEnd 的经过时间 `swap_wall`、线程 CPU 用时 `swap_cpu`、上次 SwapEnd 到下次 SwapBegin 的间隔 `inter_swap` 及入队至显示线程处理的 `queue_wait`。只统计有效交互窗口内的样本。相机摘要另计 `cameracaptured` 的 `signal11`。沿用 [#5](https://github.com/zygame/iDroid_o3/pull/5)（[@Huang-LM](https://github.com/Huang-LM)）的预览适配。1531 日志里相机服务出现过重复崩溃，此版增加计数，未修复崩溃或视频绿屏。

## O3 1531 · GPU 缓存、Duo 双摄预览与线程取消

Foldora O3 · `dev.idroid.o3` · `0.12.0-1531-o3`（1531）。沿用 1530 的安装 ID 和签名，可直接覆盖升级。保留 Sileo 和 A、E 两种模式，沿用 1530 的显示队列和刷新率策略。

- **GPU**　[weishu (@tiann)](https://github.com/tiann) 的 [#5372](https://github.com/tiann/iDroid/pull/5372)、[#5381](https://github.com/tiann/iDroid/pull/5381) 将 Private 画面资源池的分配单元分步提高到 64 MiB，活跃期保留两个备用单元，空闲回收等待延长至 10 秒。保留 O3 的内存压力回收逻辑。这样可以减少反复分配，但可能增加常驻内存。同一作者的 [#5382](https://github.com/tiann/iDroid/pull/5382)、[#5402](https://github.com/tiann/iDroid/pull/5402) 为解码后的翻译结果和渲染记录加入有容量上限的缓存，并在后台预载常用记录。需在同一模式下对比首次滑动、重复滑动和多次折叠后的帧间隔。
- **Duo 相机**　纳入本仓库 [#5](https://github.com/zygame/iDroid_o3/pull/5)（[@Huang-LM](https://github.com/Huang-LM)）。针对 `lhasa / 24B91034` 的常规 GPU 启动，准备成功后启用前后摄预览适配，调整前摄方向和内外屏取景裁切。本次验证范围为预览，拍摄和录像能力仍需真机确认。
- **内核**　[Lakr (@Lakr233)](https://github.com/Lakr233) 的 [#5351](https://github.com/tiann/iDroid/pull/5351)、[#5352](https://github.com/tiann/iDroid/pull/5352)、[#5353](https://github.com/tiann/iDroid/pull/5353)、[#5350](https://github.com/tiann/iDroid/pull/5350)、[#5348](https://github.com/tiann/iDroid/pull/5348) 改进文件描述符关闭、会话创建、套接字信号、线程取消和本地连接身份查询。[weishu (@tiann)](https://github.com/tiann) 的 [#5392](https://github.com/tiann/iDroid/pull/5392) 改用 Android 允许的 `accept4`。O3 另在复制 `iovec` 后、每次调用宿主 `preadv` 前重查取消请求，覆盖首次调用和故障恢复重试。
- **构建检查**　修正 GPU 补丁栈中间步骤的 Vulkan 参数类型，补齐相机合入后 AirDrop 环境测试需要的设备和 GPU 接口。

## O3 1530 · 桌面调度、Duo 相机加载与 GPU 呈现

Foldora O3 · `dev.idroid.o3` · `0.12.0-1530-o3`。沿用 1529 的签名和安装 ID，可直接覆盖升级。

优先复测连续拖动和取消、内外屏反复切换、相机首帧和视频播放。A、E 两种模式均保留。此版包含 GPU 呈现路径变更，帧率和功耗需在相同模式下对比。

### 上游同步

本次合并 [上游 78 个提交](https://github.com/tiann/iDroid/compare/61fc6a95...c265f1a5)。保留 Foldora O3 的安装 ID `dev.idroid.o3`、Java 包 `dev.foldora.o3`、Duo 双屏切换和滑动调度。

- **显示与 GPU**　引入有序共享内存调用、独立呈现队列、AHardwareBuffer 直出和共享显存池。折叠换屏后按新窗口尺寸创建缓冲区。O3 独立显存块和共享池仍通过套接字接收 dma-buf 文件描述符。
- **启动与内存**　合入应用冷启动预读、ADPF 提示和前台恢复预热。后台回收采用上游按内存与交换空间压力分级的策略，保留 O3 的进程优先级设置。
- **设备与应用**　合入相机闪光灯、按需定位、音轨音量设置失败后重连、AirDrop 转接 Android 快速分享等改动。Duo 铰链事件和切屏操作使用协议预留编号，避免与定位、GPU 单向调用冲突。iOS 和 macOS 客体预构建组件取自上游 beta（`fb7fa163`），包含 AirDrop 和定位服务。
- **验证范围**　上述改动仍需真机验证。上游 [#2892](https://github.com/tiann/iDroid/pull/2892)（TangYuanqing）已在此前的历史中，其视频补丁针对普通 iPhone 固件。未将该补丁的地址套用到 Duo `24B91034`，B 站绿屏仍待验证。

<details>
<summary>上游 PR 和作者（按 Git 署名）</summary>

保留 O3 网站的发布源，未启用 #5136 和 #5137 中的上游广告配置及其检查。#5020 沿用 O3 已有的同一补丁。

| 作者 | 上游 PR |
| --- | --- |
| weishu ([@tiann](https://github.com/tiann)) | [#5136](https://github.com/tiann/iDroid/pull/5136)、[#5129](https://github.com/tiann/iDroid/pull/5129)、[#5137](https://github.com/tiann/iDroid/pull/5137)、[#5139](https://github.com/tiann/iDroid/pull/5139)、[#5143](https://github.com/tiann/iDroid/pull/5143)、[#5146](https://github.com/tiann/iDroid/pull/5146)、[#5145](https://github.com/tiann/iDroid/pull/5145)、[#5150](https://github.com/tiann/iDroid/pull/5150)、[#5158](https://github.com/tiann/iDroid/pull/5158)、[#5168](https://github.com/tiann/iDroid/pull/5168)、[#5175](https://github.com/tiann/iDroid/pull/5175)、[#5182](https://github.com/tiann/iDroid/pull/5182)、[#5184](https://github.com/tiann/iDroid/pull/5184)、[#5186](https://github.com/tiann/iDroid/pull/5186)、[#5179](https://github.com/tiann/iDroid/pull/5179)、[#5192](https://github.com/tiann/iDroid/pull/5192)、[#5198](https://github.com/tiann/iDroid/pull/5198)、[#5199](https://github.com/tiann/iDroid/pull/5199)、[#5226](https://github.com/tiann/iDroid/pull/5226)、[#5233](https://github.com/tiann/iDroid/pull/5233)、[#5301](https://github.com/tiann/iDroid/pull/5301)、[#5318](https://github.com/tiann/iDroid/pull/5318)、[#5328](https://github.com/tiann/iDroid/pull/5328)、[#5334](https://github.com/tiann/iDroid/pull/5334)、[#5339](https://github.com/tiann/iDroid/pull/5339)、[#5340](https://github.com/tiann/iDroid/pull/5340)、[#5338](https://github.com/tiann/iDroid/pull/5338)、[#5365](https://github.com/tiann/iDroid/pull/5365)、[#5366](https://github.com/tiann/iDroid/pull/5366) |
| Ronald Baker ([@johnson020202](https://github.com/johnson020202)) | [#5001](https://github.com/tiann/iDroid/pull/5001)、[#4570](https://github.com/tiann/iDroid/pull/4570)、[#4643](https://github.com/tiann/iDroid/pull/4643)、[#5083](https://github.com/tiann/iDroid/pull/5083)、[#5087](https://github.com/tiann/iDroid/pull/5087)、[#5099](https://github.com/tiann/iDroid/pull/5099)、[#5062](https://github.com/tiann/iDroid/pull/5062)、[#5069](https://github.com/tiann/iDroid/pull/5069)、[#5126](https://github.com/tiann/iDroid/pull/5126)、[#5162](https://github.com/tiann/iDroid/pull/5162)、[#5122](https://github.com/tiann/iDroid/pull/5122)、[#5079](https://github.com/tiann/iDroid/pull/5079)、[#5224](https://github.com/tiann/iDroid/pull/5224)、[#5200](https://github.com/tiann/iDroid/pull/5200)、[#5033](https://github.com/tiann/iDroid/pull/5033)、[#5181](https://github.com/tiann/iDroid/pull/5181) |
| DuyKhang | [#4596](https://github.com/tiann/iDroid/pull/4596)、[#5031](https://github.com/tiann/iDroid/pull/5031)、[#5028](https://github.com/tiann/iDroid/pull/5028)、[#5030](https://github.com/tiann/iDroid/pull/5030)、[#5141](https://github.com/tiann/iDroid/pull/5141) |
| Ádám Hidegkuti | [#4640](https://github.com/tiann/iDroid/pull/4640)、[#5015](https://github.com/tiann/iDroid/pull/5015)、[#5053](https://github.com/tiann/iDroid/pull/5053)、[#5065](https://github.com/tiann/iDroid/pull/5065)、[#5077](https://github.com/tiann/iDroid/pull/5077) |
| marnekismann | [#5090](https://github.com/tiann/iDroid/pull/5090)、[#5081](https://github.com/tiann/iDroid/pull/5081)、[#5080](https://github.com/tiann/iDroid/pull/5080)、[#5088](https://github.com/tiann/iDroid/pull/5088)、[#5089](https://github.com/tiann/iDroid/pull/5089) |
| BaranBey1331 ([@BaranBey1331](https://github.com/BaranBey1331)) | [#3726](https://github.com/tiann/iDroid/pull/3726)、[#5007](https://github.com/tiann/iDroid/pull/5007)、[#5005](https://github.com/tiann/iDroid/pull/5005)、[#5040](https://github.com/tiann/iDroid/pull/5040) |
| Qiu Daomao | [#4994](https://github.com/tiann/iDroid/pull/4994)、[#4883](https://github.com/tiann/iDroid/pull/4883)、[#4877](https://github.com/tiann/iDroid/pull/4877) |
| TeslaZY | [#4777](https://github.com/tiann/iDroid/pull/4777)、[#4780](https://github.com/tiann/iDroid/pull/4780) |
| Jean Pierre | [#4671](https://github.com/tiann/iDroid/pull/4671) |
| Nick B ([@hadobedo](https://github.com/hadobedo)) | [#5043](https://github.com/tiann/iDroid/pull/5043) |
| tofu ([@eepytofu](https://github.com/eepytofu)) | [#5014](https://github.com/tiann/iDroid/pull/5014) |
| Leon Wüste ([@Mindstorms123](https://github.com/Mindstorms123)) | [#4026](https://github.com/tiann/iDroid/pull/4026) |
| 未央摩卡 ([@zzdwymk](https://github.com/zzdwymk)) | [#4901](https://github.com/tiann/iDroid/pull/4901) |
| Lê Đức ([@leduc2404](https://github.com/leduc2404)) | [#5132](https://github.com/tiann/iDroid/pull/5132) |
| Arlia Étoile ([@Arlia-Etoile](https://github.com/Arlia-Etoile)) | [#5020](https://github.com/tiann/iDroid/pull/5020) |
| Lancy | [#5207](https://github.com/tiann/iDroid/pull/5207) |
| Lakr ([@Lakr233](https://github.com/Lakr233)) | [#5336](https://github.com/tiann/iDroid/pull/5336) |

</details>

### Duo 修复

感谢 [@Huang-LM](https://github.com/Huang-LM) 提交的两项修复。

- [#3](https://github.com/zygame/iDroid_o3/pull/3) 在桌面连续拖动被取消时恢复原先的 CPU 亲和性，避免 SpringBoard 在等待下一次触控时仍被限制在大核上。保留其他组件主动设置的新亲和性。
- [#4](https://github.com/zygame/iDroid_o3/pull/4) 仅对 `iPhone19,4 / 24B91034` 的 `cameracaptured` 优先请求独立路径下的 ISP，避免标准路径可能命中系统共享缓存。Android 启动时要求本轮相机准备成功，内核还会比对两份 ISP 的完整内容。准备失败或副本不一致时跳过预加载。

相机仍需真机验证。按顺序查看 `fwprep-camera.log` 的准备结果、`ikernel.log` 的 `camera Duo provider requested` 或 `skipped`、`camera-provider open`（`copy=private`）和可执行映射、`camera-provider create`，最后核对 `iDroidCamera` 的 `guest stream connected` 与 `first frame sent to the guest`。预加载请求本身不能证明预览成功。

## O3 1529 · 启动扫光动画、Duo 音频缓冲调整与绿屏诊断

Foldora O3 · `dev.idroid.o3` · `0.12.0-1529-o3`。同签名可覆盖安装 1528，沿用 A 或 E 的选择。

- **启动动画**保留折屏展开动作，绿色亮线沿图标右侧的斜分界线从左下扫到右上，每 1.6 秒重复一次。沿用固定横屏窗口的方向校正。等待时降低重绘频率，桌面就绪后按原有时机淡出，无需等一轮动画结束。
- **Duo 声音**在 1528 的一次播放测试中，Android 音轨累计报告 119 次欠载，另有两次积压追赶。现在以 25 毫秒为初始缓冲目标。连续播放中两秒内反复耗尽时，临时提高到最多 40 毫秒，且不超过音轨缓冲区的一半。恢复时先计入已排队的音频，减少额外补静音。可能增加约 15 毫秒延迟，下一段播放恢复初始目标。日志增加 `empty_resumes` 和 `larger_target`。
- **绿屏排查**新增独立 YCbCr 图层统计。`yuv_layers` 是参与软件合成的这类图层次数，`zero_uv_grid` 是九处色度采样的两个分量均为零的次数，`yuv_over33` 是读取和合成耗时超过 33.33 毫秒的次数。只记录计数，不保存采样内容。由应用自行合成的画面可能不经过这条路径。本版未改解码和 GPU 格式处理，绿屏原因仍待确认。

复测时可使用同一视频和相同音频输出。若画面变绿或声音卡顿，请在问题出现后尽快导出日志，并记下发生时刻。

## O3 1528 · Duo 只保留 A 和 E，补充切屏与音频诊断

Foldora O3 · `dev.idroid.o3` · `0.12.0-1528-o3`。同签名可覆盖安装 1527。请在 **设置 → 显示与图形** 选择自动刷新率，使用正常 GPU 模式，修改选项后完整重启 Duo。

- **滑动节奏**只保留 A（默认调度）和 E（触摸期间为 backboardd 主线程请求大核，可能增加功耗）。旧 F 按 E 启动，旧 B、C、D 按 A 启动。移除客体 90 Hz 实验上限、120 → 90 Hz 提前释放、拖动缩短排帧、逐次交换线程绑核，以及单独的加强刷新率请求开关。正常的刷新率设置、低刷新率重试和切屏首帧等待策略保留。
- **折叠切屏**在 1527 的一次 F 测试中，导出时距最后一次上屏约 50 秒，客体画面排队计数也已停住。仅凭这一轮无法确定原因。新日志的 `mode_sent`、`mode_received`、`mode_locked`、`mode_returned` 分别统计切屏调用、主机接收、获取提交锁和调用返回，包含无需重建的请求，返回也可能失败。`last_age_ms` 分阶段记录最近一次时间戳距导出的毫秒数，`asked` 是目标时间。
- **视频与声音**保留现有解码、混音与缓冲参数。`device.txt` 新增 Android 应用进程内的客体音频启动次数、系统报告的欠载次数、积压追赶次数及无法读取计数的音轨数。只统计事件，不采集音频内容。绿屏、轻微杂音和长时间停帧均需真机复验。

建议先使用 E 连续开合，再播放同一段视频。出现停帧或杂音时尽快导出日志，记录操作时间。需要对照时切回 A 并重启 Duo。

## O3 1527 · Duo 原生内屏与合成调度测试

Foldora O3 · `dev.idroid.o3` · `0.12.0-1527-o3`。同签名可覆盖安装 1526。暂停内屏 85% 选项，普通 Duo 启动恢复 2007×2853，忽略之前保存的缩放开关。保留现有节奏选择。性能改善仍需真机验证。

- **F 模式**保留 E 的 backboardd 调度。在内屏触摸大核窗口内，针对 SwapEnd 提交和交换处理线程临时请求大核，每次处理结束恢复，跳过主线程及已受限情形。可能增加调度开销和功耗。`swap_boost` 两项依次统计两处成功切换次数。
- **停帧统计**保留原有 FPS 口径，另用最近 64 个手势窗口检测跨手势的停顿。`stalls_100_250_500_1000` 统计同一上屏间隔内从首次到末次手势覆盖的跨度超过对应毫秒数的次数，含多次尝试之间的时间，每个分组只计一次。`longest_us` 和 `overlap_us` 分别记录长间隔内最长跨度和实际手势覆盖总时长。`pending_motion_us` 单列导出时最后一帧之后的手势覆盖时间。这些数据不能单独证明系统卡死。
- **成图与切屏**新增从交换排队到主机准备加锁、等锁、提交、等待成图通知四段耗时。正常使用 50 ms 默认预算的 Duo 在重建显示尺寸后的首帧额外允许 50 ms 等待，后续恢复原值。观察 `resize_count`、`resize_late` 与 `resize_timeout`。首帧等待可能变长。
- **管线诊断**分别统计颜色附件格式 542 的翻译拒绝日志行数和 WidgetRenderer 的管线拒绝次数。一次失败可能产生多条日志。本版未修改 Vulkan 格式支持。

建议开启自动刷新率，关闭加强刷新率请求。用同一内屏桌面依次对比 E、F、E，每次切换后完整重启 Duo。等桌面稳定后连续左右划动十次，停留几秒并分别导出日志。折叠切屏另测。若 F 更卡，切回 E 并重启。

## O3 1526 · Duo 触摸调度与内屏渲染对照

Foldora O3 · `dev.idroid.o3` · `0.12.0-1526-o3`。同签名可覆盖安装 1525。保留上次选择，两个新实验均默认关闭。实际效果待真机验证。

- **E 模式**在 A 基础上，让 backboardd 主线程与 SpringBoard 共用触摸大核窗口，移动时续期，快速滑动抬手后最多延续 240 ms。仅在正常 GPU、自动刷新率、启用触摸调度时使用，可能增加功耗。保留原 GPU 调度和排帧。导出日志中 `backboard=1` 表示监听已启动，`placements` 是成功切换 CPU 亲和性的次数。
- **内屏 85% 渲染实验**独立使用 `--panel2 1707x2424`，目标像素数减少约 28%，不改外屏及固件身份。可能影响清晰度、桌面布局或触摸定位，遇到异常请关闭并完整重启 Duo。
- **内屏刷新率恢复**在请求 120 Hz 且系统允许时，若 Android 报低刷新率、连续四个 VSync 间隔也接近 60 Hz，重新请求 GPU 图层及窗口刷新率，两次至少相隔 10 秒。系统可能仍限制刷新率。
- **诊断**在 `device.txt` 按手势采样时客体显示的内外屏、拖动和抬手、接受刷新率分组。切屏过渡时样本可能跨屏。额外汇总 GPU 日志尾部的 Vulkan 图形管线信号 11、创建失败记录和颜色格式，驱动保持不变。

在 **设置 → 显示与图形** 选择自动刷新率，关闭加强刷新率请求。先用内屏原尺寸对比 A 和 E，再用 A 单独开启 85%。每组完全重启 Duo，在相同桌面页连续左右拖动十次并单独导出日志。对照 `panel=inner drag` 的 `begin`、`glass` 和长帧比例。恢复基线请选择 A 并关闭 85%。

## O3 1525 · Duo 120 Hz 拖动排帧实验

Foldora O3 · `dev.idroid.o3` · `0.12.0-1525-o3`。同签名覆盖安装 1524，保留原有选择。1524 四组测试中 A 组拖动上屏约 43 fps，C 组提前释放未触发。各组手势和测试时长不同，实际收益需用同一屏幕复测。

- 新增 **D**。仅在 Duo 客体和显示链路均为 120 Hz、未受省电或温控限制、当前屏幕从排队至计算目标仍在同一次拖动期间时，将目标显示时间相对客体请求的额外延后限制为一个刷新周期。原先最多三个周期，目标最多可提前约 16.7 ms。实际显示仍取决于帧就绪和系统合成。
- 保留交付耗时采样、同步栅栏和原有队列准入。抬手后继续使用原自适应策略。未改动 CPU 调度、分辨率和 GPU 驱动。
- 在 **设置 → 显示与图形** 选择自动刷新率、关闭加强 Duo 刷新率请求，正常 GPU 模式分别测 **A、D、A**。每次切换后完全重启 Duo，在同一块屏幕的相同桌面页左右连续拖动十次，分别导出日志。若拖动或抬手更卡，切回 A 并重启。
- 对照 `device.txt` 的 `drag accepted_hz=120`。看 `glass` 帧间隔和超过 33.33 ms 比例，兼看 `fling240`。新增 `depth_0_1_2_3plus` 为限制前额外周期数分布，`shortened` 为实际调早目标的次数，`untimed` 为没有有效请求时间的次数。若 D 的 `shortened=0`，该轮没有改变目标。
- `desired_ahead` 记录监听线程决定保留定时帧时距目标还有多久，过期记零。`ready_to_latch` 和 `latch_to_glass` 分别记录帧就绪到系统锁存、锁存到上屏的时间，仅计时间戳顺序有效的样本。各项独立采样。

## O3 1524 · Duo 滑动节奏对照测试

Foldora O3 · `dev.idroid.o3` · `0.12.0-1524-o3`。同签名可覆盖安装 1523。保留 1523 的触摸调度和分辨率，实际帧率收益待真机验证。

在 Android 13 及以上使用 Duo 正常 GPU 启动，进入 **设置 → 显示与图形**，将刷新率设为 **自动**。每次更改选项后完全关闭并重新启动 Duo。

| Duo 滑动节奏 | 验证目的 |
| --- | --- |
| A（默认） | 保持原有自动节奏，作为对照 |
| B | 客体启动刷新率最高 90 Hz，测试与宿主 90 Hz 匹配时的表现 |
| C | 客体 120 Hz、宿主接受 90 Hz 时，拖动与甩动初期将已排队的释放信号最多提前 2.78 ms，保留原周期和先后顺序。省电或温控受限时停用提前释放 |

建议先保持 **加强 Duo 刷新率请求** 关闭，依次测 A、B、C。每轮用同一块屏幕在普通桌面页连续左右划动十次，切换下一组前导出日志。加强请求可单独配合 A 测试，切屏或回前台时可能短暂闪烁。恢复原策略请选择 A 并关闭加强请求。

- `device.txt` 按拖动和甩动前 240 ms、显示链路接受的刷新率汇总数据。该刷新率可能和面板实际刷新率不同，可对照应用 VSync 采样。每项四个数字依次为样本数、累计微秒、超过 22.5 ms 和 33.33 ms 的次数。
- `begin / asked / queued / host / submit / glass` 分别统计客体开始交换、请求显示时间、排队、GPU 主机送帧、Android 提交和实际上屏的间隔。仅对间隔项用样本数 × 1000000 ÷ 累计微秒估算帧率。各阶段独立采样。
- `swap_to_picture / defer / acquire / ready_to_glass / listener` 记录交换到出图、延迟释放、提交到缓冲就绪、就绪到上屏及监听线程调度决策的耗时。`advanced` 是提前释放次数，若为零，说明该组未实际提前释放。
- 更新 ADB 测试脚本，支持新 Activity 与 Duo 日志路径。固定横屏下可按翻页方向使用 `gpu/perf/app-drag.sh home up duo` 或 `home down duo`。

## O3 1523 · Duo 滑动抬手后的调度实验

Foldora O3 · `dev.idroid.o3` · `0.12.0-1523-o3`。可覆盖 1521 和 1522，完全关闭再启动 Duo 后生效。

- 1521 日志中连续短划时三次 VSync 采样约 90 Hz。相邻统计窗口包含手势间的停顿，无法直接推算滑动帧率。
- Duo 启用 `--home-cores` 时，主指移动达到归一化距离 0.02、最后一次满足条件的移动距抬手不超过 40 ms，SpringBoard 主线程的大核窗口从抬手后 80 ms 延至 240 ms。轻点仍为 80 ms，取消立即结束。可能增加功耗，帧率收益待实测。保留现有刷新率、分辨率和 GPU 策略。
- 日志 `device.txt` 分别在 Layer submit 和 Present fence 下记录拖动（drag）与系统识别为甩动后前 240 ms（fling240）的帧间隔。只统计起止都在同一窗口的间隔，短手势可能没有样本。可用 `sum_us / intervals` 比较平均间隔，并检查超过 22.5 和 33.33 ms 的占比。请在同一屏幕连续左右划动十次后导出。

## O3 1522 · Foldora O3 独立标识与横屏方向修正

- Android 应用名改为 **Foldora O3**。安装 ID 保留 `dev.idroid.o3`，版本 `0.12.0-1522-o3`，可覆盖 1521。Java、JNI 和应用组件迁至 `dev.foldora.o3`，ADB 启动组件为 `dev.idroid.o3/dev.foldora.o3.MainActivity`。
- 使用蓝紫与薄荷青折屏标志，更新桌面图标、单色图标、应用内启动动画与 SVG。固定横屏的 Duo 窗口中，启动图、状态文字和性能浮窗按实际握持方向显示。平放时保留最近的稳定朝向。保持访客画面和触控坐标变换不变。
- Foldora O3 是基于 iDroid 的独立分支。iOS 和 iPhone 是 Apple Inc. 的商标，Android 是 Google LLC 的商标。本项目与上游、Apple 和 Google 无隶属关系，也未获其背书。上游商标声明见 [TRADEMARKS.md](TRADEMARKS.md)。

## O3 1521 · Duo 连续滑动调度和内核稳定性

`dev.idroid.o3` · `0.12.0-1521-o3`（1521）。可覆盖安装 1520，完全关闭并重启 Duo 后生效。

- **滑动调度实验**。Duo 启用 `--home-cores` 时，SpringBoard 主线程的 80 ms 大核窗口不再被首帧 SwapBegin 结束。主指移动时剩余时间不超过 40 ms 才续期，取消立即结束，抬手后最多再保持 80 ms。可能增加功耗。未改变系统刷新率上限、GPU 库或后台进程回收策略。
- **内核**。移植 tiann/iDroid [#5028](https://github.com/tiann/iDroid/pull/5028)、[#5030](https://github.com/tiann/iDroid/pull/5030)、[#5031](https://github.com/tiann/iDroid/pull/5031)（@duykhang020806），修复新线程暂停、线程销毁和端口复用竞态，将 Mach 大消息头的访客内存写入移到 IPC 锁外。保留 O3 相机 IPC 诊断。
- **内存与包管理**。移植 [#5099](https://github.com/tiann/iDroid/pull/5099)、[#5087](https://github.com/tiann/iDroid/pull/5087)（@johnson020202），避免重叠写时复制保护覆盖原权限，兼容 launchctl 包状态字段不紧跟包名的情况。保留 1520 的 Sileo 容器修复。

## O3 1520 · Sileo 工具启动修复与 Duo 滑动复测

`dev.idroid.o3` · `0.12.0-1520-o3`（1520）。可覆盖安装 1519，完全关闭并重新启动 Duo 后复测。

- **Sileo**。1519 日志中 apt-get、mv 等工具共 29 次因 `_container_init()` 错误 76 退出。移植 [tiann/iDroid#5043](https://github.com/tiann/iDroid/pull/5043)（Nick B [@hadobedo](https://github.com/hadobedo)），避免把从父应用继承的容器误报为工具自身需要的容器。保留应用容器与原有身份校验。
- **桌面**。取消 Duo 自动追加 `--adaptive-phase`，保留触控大核调度和手动选项。请对比相同屏幕下连续左右滑动的流畅度。
- **蓝牙和相机**。Duo 蓝牙初始化日志限额改为同一次系统启动内共享，前两次记录详细命令，后续按会话次数摘要记录。未新增私有命令支持。相机仍未观察到 ISP Provider 打开，保留双后摄配置。这两项仍未解决。

## O3 1519 · Duo 蓝牙回退与相机加载追踪

包名 `dev.idroid.o3`，版本 `0.12.0-1519-o3`（1519），沿用 1518 签名。覆盖安装后请完全关闭并重新启动 Duo。本版用于定位故障，未确认蓝牙或相机已恢复。

- **蓝牙**。1518 日志中 `bluetoothd` 在同一地址触发 15 次断点。撤销对 18 步未知指令统一返回成功的实验，保留前三条已适配的启动命令。前两次会话最多各记录 128 条控制器命令的序号、操作码、长度、状态和应答大小，不记录载荷。
- **相机**。1518 单后摄配置生效后仍未打开 ISP Provider。恢复按可用镜头生成双后摄配置，给 CMCapture 框架及 MediaCapture 目录单独保留 64 条文件访问日志。未改动相机 Provider、GPU 或调度策略。

## O3 1518 · Duo 切屏调度、蓝牙初始化与单后摄验证

包名 `dev.idroid.o3`，版本 `0.12.0-1518-o3`（1518），沿用 1517 签名，可覆盖升级。以下为真机验证项，蓝牙、相机及流畅度改善仍待确认。

- **流畅度**。1517 展开内屏后实测应用垂直同步间隔多次达到约 16.6 ms。切屏后重新按当前物理分辨率选择窗口模式，同步图层、Surface 和视图请求，忽略过期请求。Android 13+ Duo 普通 GPU 启动、自动刷新率、无额外参数，且启动时未开启省电或达到中等温控时，启用 `--home-cores` 与 `--adaptive-phase`。前者在触控按下、抬起时为 SpringBoard 主线程申请最长 80 毫秒的大核窗口，可能增加耗电。后者根据呈现反馈调整帧时序。未强制锁定 120 Hz。
- **蓝牙**。1517 的 14 次初始化均在前三条指令成功后出现相同的 18 步未知命令序列（17 个操作码）。仅 Duo 指定固件完成三条启动指令并紧接 Reset 后，按已观测顺序和长度尝试仅返回成功状态。未知命令或长度不匹配即停止这组应答。私有命令语义未确认，不转发或记录载荷。增加序列完成和通道关闭摘要。
- **相机**。1517 读到了 V68 配置，但未记录到 ISP Provider 打开。V68 同时检测到两路后摄时试用一个后摄视频流（stream 5），保留原有麦克风配置和 Android 镜头清单。试验期间 iOS 不再单独列出超广角，前摄映射仍未解决。若主摄配置生成失败，回退完整清单。其他机型保持原有逻辑。

## O3 1517 · Duo 停帧排查、触摸队列唤醒与相机回退

包名 `dev.idroid.o3`，版本 `0.12.0-1517-o3`（1517）。沿用 1516 签名，支持覆盖升级。以下为预发布验证项，停帧根因及蓝牙、后摄可用性仍待真机确认。

- **停帧**。1516 出现过 Android 仍可操作、iOS 画面停住的情况。Duo 前台连接正常时，同一帧上至少四次主指按下、跨度至少 3 秒且每次间隔不超过 4 秒，重新发送当前铰链和方向状态，冷却 15 秒。若在按下时检测到触摸队列非空、读指针至少 1.2 秒未前进，仅补发一次通知，直至读取进度或接收端变化。不重放输入、不重启客体。
- **显示**。帧计数改为原子读取，增加提交与呈现距今时间。切屏在 Surface 尺寸稳定后重新投票，补充空值检查。交互时低刷新率复查间隔改为 3 秒，恢复后延至 8 秒，移除额外强制重绘。GPU 和 AFBC 策略保持不变。
- **蓝牙**。两次 1516 启动均在 `0xfc06 → 0xff0b` 后拒绝 `0xfe44`。只为指定 Duo 固件在上述顺序下紧接的 24 字节指令尝试成功应答，私有语义未确认，不记录或转发载荷。自定义 HCI 传输不再启用此路径。
- **相机**。两次启动最后均记录 selector 102，未见 1515 曾有的 V68 配置加载。撤回 1516 的零值查询和关闭应答，只保留已观测的 type 42、selector 3 无输出控制应答。保留超时线程诊断。
- **回归测试**。改为直接编译 Java 和 C++ 策略文件，覆盖停帧检测、触摸队列唤醒、刷新率和相机参数，补充 CI 触发路径。

## O3 1516 · Duo 蓝牙初始化和相机会话验证

包名 `dev.idroid.o3`，版本 `0.12.0-1516-o3`（1516），沿用 1515 签名。以下是针对 1515 真机日志的实验性兼容处理，开关、扫描和后摄画面仍需真机验证。

- **蓝牙启动**。当前日志的 192 次 `0xfc06` 均成功，随后 `0xff0b` 均返回未知命令。仅在 Duo 24B91034 成功处理六字节 `0xfc06` 后，允许紧接的一次十六字节 `0xff0b` 空成功应答。指令语义尚未确认，不记录或转发载荷。检查 `bt Duo setup` 后续状态和通道是否反复打开。
- **经典蓝牙**。恢复已配对连接时，若面板的路由确认和 HCI 命令同时排队，先处理确认，避免过早拒绝设置加密的请求。仍需通过原有的路由和密钥长度检查。
- **相机**。1515 的 selector 3 命中后出现 34、35、89 和 4，会话创建 `crea` 超时，Android 端未收到流。针对 Duo 虚拟 AppleCamera type 42，按观测参数分别返回零值或空应答。在 cameracaptured 断点崩溃时最多记录 16 个系统调用中线程的调用栈（`camera waiter`），用于定位阻塞位置。Provider 和前摄映射未变。

## O3 1515 · Duo 真机验证版

包名 `dev.idroid.o3`，版本 `0.12.0-1515-o3`（1515）。沿用 1514 签名和 GPU 组件。以下改动依据 1514 的一份真机日志，尚需在同一设备复测。

- **蓝牙**。虚拟 H4 通道已打开，`bluetoothd` 初始化期间有 59 次 `0xfc06 len=6` 被拒绝。只在 Duo 24B91034 上对该长度返回成功，保留原地址，不向物理控制器转发。观察 `bt Duo setup` 中后续指令的状态和通道是否仍反复打开。
- **显示**。Duo 在内外屏切换时重新请求 Surface 刷新率。若 Android 报告低于请求值，交互时每秒最多检查一次，连续四个稳定的 vsync 间隔确认提速后再修正调度目标。保留温控、省电和显示模式上限。对照 `iDroidDisplay` 的采样与 GPU 日志中的 `live refresh` 和帧耗，单看请求值无法判断实际帧率。
- **后摄**。1514 的 `csrc` 请求超时，日志未记录到 Provider 打开或 Android 首帧。对 Duo 虚拟 AppleCamera 的 type 42、selector 3 同步探测尝试返回零值，并记录输出形状和 `probe` 命中情况。需验证 Provider 加载、相机流和首帧，前摄映射未变。

## O3 1514 · Duo 蓝牙启用、LTPO/ADPF 帧率稳定化（#4927）与 AFBC 带宽实验

包名 `dev.idroid.o3`，版本 `0.12.0-1514-o3`（1514），沿用 1513 签名，可直接覆盖升级。以下为预发布改动，Duo 真机效果待验证。

- **蓝牙**。在内核和 Android 端放开 6 处机型限制，允许 `iPhone19,4 / 24B91034` 使用虚拟 H4 通道。保留安全模式和附近设备权限检查，CarPlay 仍限原 PHONE。限量记录端点打开和未知 HCI 指令，不记录载荷。移植 [#4955](https://github.com/tiann/iDroid/pull/4955)（[@YUXIAOHUI0715](https://github.com/YUXIAOHUI0715)），待机手表、手环等连接下允许最长 6 秒的经典蓝牙扫描，记录跳过原因。保留 [#4968](https://github.com/tiann/iDroid/pull/4968)（[@TangYuanqing](https://github.com/TangYuanqing)）对缺少 RSSI 和名称延迟的处理。
- **帧率和触控**。移植 [#4927](https://github.com/tiann/iDroid/pull/4927)（[@MMMHT](https://github.com/MMMHT)），针对 HyperOS Mimotion2 下报告的 1513 低刷新率现象（约 89% 时间处于 60 Hz，ADPF 目标 12.50 ms）。Android 15+ 显式投票刷新率，过滤空闲 LTPO 降频，跳过已有后续帧替代的超时帧。Android 16+ 在恢复时通知 ADPF，编译线程 nice 从 4 调至 1。启用 `--home-cores` 时，抬手刷新最长 80 ms 的大核窗口。上述基线来自问题报告，实际改善需同场景测量。
- **AFBC 带宽实验**。以独立补丁暂撤 [#4580](https://github.com/tiann/iDroid/pull/4580)（[@TeslaZY](https://github.com/TeslaZY)）对 Mali r56p0 `v1.r56p0-15bet0.62068c9e2b6dab93feff4ddf773d9a12` 的 `OptimalColorAfbc` 禁用，恢复驱动默认压缩策略，`RUNTIME_VERSION` 从 2716 升至 2717。该驱动上的 macOS 也受影响，若复现黑条或花屏，下一版将回退此补丁。
- **相机**。Duo 的后摄帧率枚举、实际打开和变焦上限查询统一使用相同的超广角偏好。本版从上游 beta（`23102567`）同步 guest 组件和驱动，ISP Provider 只有 arm64e 切片。Duo 前摄映射及后摄黑屏仍待真机验证。

## O3 1513 · 浏览器性能优化、dma-buf 零拷贝、横屏锁定开关与相机诊断

- 包名仍为 `dev.idroid.o3`（`0.12.0-1513-o3` / `1513`），使用同一签名可直接覆盖升级 `1512`。
- 浏览器性能与内存优化（合入上游 `61fc6a95` 及以下未合入 PR，**不含 `#4927`**）：
  - **已合入上游的 PR**：
    - `#4870`（作者：Arlia Étoile / [`@Arlia-Etoile`](https://github.com/Arlia-Etoile)）：启动 WebKit 时不再提前缺页调入 512 MB JIT 内存。
    - `#4820`（作者：Xingjian Zhang / [`@THUzxj`](https://github.com/THUzxj)）：进程结束时及时归还其持有的 IOSurface 引用。
    - `#4928`（作者：[`@MMMHT`](https://github.com/MMMHT)）：在无 `feedback_loop` 时允许使用 coherent `VK_EXT_shader_tile_image`（消除 Mali r56p0 上大量 shadow copy）。
    - `#4797`（作者：Lancy / [`@lancy69`](https://github.com/lancy69)）：guest 区域满时回收空闲 command queue 缓冲区。
    - `#4580`（作者：[`@TeslaZY`](https://github.com/TeslaZY)）：规避某一 Mali r56p0 驱动版本上的黑条渲染问题。
    - `#4899`（作者：王克斌 / [`@wkbin`](https://github.com/wkbin)）：快速淘汰被取代的带事件交换帧，并将隐藏呈现节流至 100 ms。
    - `#4816`（作者：[`@KingBright`](https://github.com/KingBright)）：修复长时间前台会话后侧边返回手势失效。
    - `#4971`（作者：Arlia Étoile / [`@Arlia-Etoile`](https://github.com/Arlia-Etoile)）：让 iOS 画面自适应手机屏幕与挖孔区域。
    - `#4714`（作者：未央摩卡 / [`@zzdwymk`](https://github.com/zzdwymk)）：支持 60 fps Camera2 视频采集。
  - **移植的上游 Open PR**：
    - `#5020`（作者：Arlia Étoile / [`@Arlia-Etoile`](https://github.com/Arlia-Etoile)）：在 Arm 驱动上回收已满 command pool 的内存。
    - `#4871`（作者：Arlia Étoile / [`@Arlia-Etoile`](https://github.com/Arlia-Etoile)）：内存吃紧时优先回收已挂起应用，并设置 `/proc/<pid>/oom_score_adj`（保留 O3 的 `sample_camera` 诊断）。
    - `#4001` / `#4000`（作者：hiviki / [`@burugou05-wq`](https://github.com/burugou05-wq)）：改用 `vkCreateBuffer` + `vkGetBufferMemoryRequirements` 查询外部缓冲区需求、支持对齐填充的 dma-buf 导入，并由 `/dev/dma_heap/system` 为 GPU region block 分配 dma-buf。针对玄戒 O3 Mali r56p0 适配了 non-coherent cached dma-buf 导入与启动时双向 flush/invalidate 别名一致性探测（探测失败自动回退 memfd），并增加 `has_registered_dma_buf` 快路径绕过必败的 host-pointer 导入；`RUNTIME_VERSION` 升至 `2716`。
- Duo 固定横屏开关：在「显示」设置中新增「锁定宿主窗口为横屏」（`settings_duo_lock_landscape`，默认开启，支持实时切换），开启时维持 `1512` 的固定横屏窗口 + 重力单次旋转 + 左侧边缘手势转发；关闭时实时切回系统窗口旋转与 `displayQuarterTurns`。
- 相机黑屏定向诊断：[`tools/fwprep/camera.go`](tools/fwprep/camera.go) 输出 `System/Library/MediaCapture` 与板级 `CMCapture` 目录清单及跳过设备的顶层键；[`kernel/bsd.cpp`](kernel/bsd.cpp) 与 [`kernel/iokit.cpp`](kernel/iokit.cpp) 增加 `cameracaptured` 对相机相关路径（限额 64 条）及 `AppleCamera` 通知/属性/打开/方法的限量追踪。
- Guest 组件同步：iOS/macOS guest bundle 与守护进程已从上游 `beta`（`3b16fdf4`）同步。
- 说明：上游 PR 致谢名单依据 GitHub PR 记录核对；本版**未**包含 `#4927`。

## O3 1512 · Duo 固定横屏窗口与重力单次旋转

- 包名仍为 `dev.idroid.o3`（`0.12.0-1512-o3` / `1512`），使用同一签名可直接覆盖升级 `1511`。
- Duo 固定横屏宿主窗口：无论展开还是折叠，`Device.DUO` 的 Android `MainActivity` 一律固定在横屏（按 [`DuoTurns.prefersReverseLandscape`](app/src/dev/foldora/o3/DuoTurns.java) 选择反向横屏或标准横屏，避免小米 18 Fold 展开态额外 180° 翻转），且不再在 Duo 上设置 `portraitLocked`，消除 Android 窗口/SurfaceView 旋转动画与 `ASurfaceControl` 二次/三次旋转。
- Android 16/17 大屏方向豁免：[`app/AndroidManifest.xml`](app/AndroidManifest.xml) 在 `<application>` 上添加 `android:appCategory="game"`，豁免 `targetSdkVersion="37"` 在 `sw600dp+` 大屏上对固定 `screenOrientation`/`setRequestedOrientation()` 的强制忽略（若小米 Game Turbo 因此弹出侧边栏，可在游戏加速设置中为 iDroid O3 单独关闭）。
- 重力单次驱动 iOS 旋转：[`MotionAxes.physicalRotationFromGravity`](app/src/dev/foldora/o3/MotionAxes.java) 结合 [`DuoTurns.deviceTurnsForPhysical`](app/src/dev/foldora/o3/DuoTurns.java) 在 [`MotionSensors`](app/src/dev/foldora/o3/MotionSensors.java) 中以 50–60 ms 采样（约 16–20 Hz、1.5:1 迟滞防抖、保留平放面朝上/面朝下）直接驱动 iOS `UIDeviceOrientation`，并忽略固定横屏窗口触发的 `setDisplayQuarterTurns`；切换时输出 `duo gravity orientation=...` 单行日志便于真机核对传感器轴向。
- 四边边缘手势适配：[`RimTouch`](app/src/dev/foldora/o3/RimTouch.java) 支持 X/Y 二维边缘吸附（保留 7 参兼容重载），[`PanelView.atRimX`](app/src/dev/foldora/o3/PanelView.java) 为 Duo 补充左右边缘手势带，确保固定横屏下处于屏幕左右侧的 iOS 顶部控制中心/通知中心与底部主屏幕横条仍可正常滑动；[`MainActivity.rightEdgeForwardsToIos`](app/src/dev/foldora/o3/MainActivity.java) 在折叠态固定横屏下始终将 Android 右侧手势转发给 iOS，避免物理顶部下拉控制中心被系统返回误判为 Home。

## O3 1511 · 上游合并、大屏零拷贝动态分辨率与相机/崩溃修复

- 包名仍为 `dev.idroid.o3`（`0.12.0-1511-o3` / `1511`），使用同一签名可直接覆盖升级 `1510`。
- 上游合并：合并 `tiann/iDroid` `main`（`873056e7`，77 个提交），重放 9 个 `metal2vulkan` 与 7 个 `reims-vgpu` O3 补丁；移植上游 PR `#4777`（`NetworkLink` 默认网络回调竞态修复）。iOS/macOS guest bundle、守护进程及 Mesa/PanVK 驱动 `.so` 已从上游 `beta`（`873056e7`）同步。
- 方案 A · 折叠屏大屏零拷贝动态分辨率（消除闪烁）：Duo 启用 `DisplayLink`（`--display`、`kDisplayMode = 21`、`DisplayOut::resize`、按显示器拆分 `FrameInfo`、`app/jni/display.c` 按尺寸 LRU 回收、`DuoDisplay`/`DuoTurns` Z Fold 8 回退与竖屏锁定）；回退位图路径扩至 4 槽环形缓冲（`PanelView.FRAME_RING = 4`）。
- 相机 ISP 预热跳过：依据 `1510` `fwprep-job.log` 确认的调用点摘要，在 Duo 缓存中将 `0x1B074E658` 改为 `NOP`（`keep: true`，补丁版本升至 `duo-7`）。
- 崩溃治理：在 `tools/fwprep/launchd.go` 中禁用 `com.apple.ap.promotedcontentd`（`p1-2-v42`），避免 `APFoundation` 中 7 次 `SIGILL` 崩溃循环。
- 地图“无互联网连接”说明：`device.txt` 显示 `Saved IPv4 default route: direct`（`gateway == 0`，典型 Android 全隧道 TUN VPN 场景）。`kernel/bsd_if.cpp` 按 XNU 语义不设置 `RTF_GATEWAY`（`AF_LINK`），`NetworkLink.java` 清除 `TRANSPORT_VPN` 标记，因此 `configd` 不选举 `PrimaryService` 导致地图横幅提示离线；但 `Network.framework` 与 `DNSAgent` 仍可正常加载瓦片。为保持与 XNU 及测试不变量一致，本版不伪造默认网关或 VPN 类型。

## O3 1510 · 代码审查修复与包名清理

- 包名仍为 `dev.idroid.o3`（`0.12.0-1510-o3` / `1510`），使用同一签名可直接覆盖升级 `1509`。
- `tools/fwprep`：修正 dyld export trie `exportFlagReexport` 位掩码（`0x2` → `0x8`）与 terminal 边界校验，拒绝 re-export / absolute / stub+resolver 非普通符号；Duo 缓存 ISP 调用点改为优先探测 `retPC - 4`（必要时回退 `retPC`）；`replayDuoPrewarm` 改用 `io.ReadAll` + `LimitReader` 并跳过空内容；补丁版本升至 `duo-6`。
- `kernel`：`provider_fd` 改为每进程 8 槽原子追踪表（溢出回退 `readlink`），消除 `cameracaptured` 每次文件 `mmap`/`close` 上的热路径 `readlink`；`log_camera_stdio` 先确认 `copy_in` 且内容非空再消耗 256 次配额；`log_crash_images` 的帧名缓冲区改为栈局部数组并增加 `uint64_t` 回绕检查。
- Android 日志统计：[`NetworkSummary.daemonEvidence`](app/src/dev/foldora/o3/NetworkSummary.java) 修正 `] idroid-dns:` 截取偏移并跳过截断首行；[`LogShare.cameraDaemonCounts`](app/src/dev/foldora/o3/LogShare.java) 跳过截断首行；[`CameraEvidence.summarize`](app/src/dev/foldora/o3/CameraEvidence.java) 去除行尾 `\r`。
- 包名隔离遗漏修复：[`scripts/demo.sh`](scripts/demo.sh) `am start` 显式指定 `$PKG/dev.foldora.o3.MainActivity`，[`gpu/perf/app-drag.sh`](gpu/perf/app-drag.sh) 焦点正则与 [`tests/host/test_ipa_preflight.py`](tests/host/test_ipa_preflight.py) mock `run-as` 同步改为 `dev.idroid.o3`。
- GPU 补丁：`metal2vulkan` 3 个与 `reims-vgpu` 4 个新增补丁补齐 `Upstream-Status: Pending`；`places.rs` 的 `take_from` 不可达失败分支改为归还块后回退到新分配，并重新构建 `gpu-host` / `libreims_vgpu.so`。
- 已知限制：相机黑屏/预览仍待真机验证（`duo-6` 将在真机记录 `retPC - 4` 的实际 ISP `BL` 调用目标）。

## O3 1509 · 独立安装包

- 应用名 iDroid O3，包名 `dev.idroid.o3`。与上游及 1508 并存，保留旧应用直到数据备份完成。首次启动需单独配置固件和权限，不会自动迁移旧数据。
- 分离文件、日志、权限服务和快捷方式，更新检查指向 O3。保留 1508 的双位图显示改动，用户反馈输入闪烁已消失。相机预览仍待解决。

## O3 1508 · 相机诊断与输入闪烁测试版

- “提交问题”的预填表单和模板选择均转到 zygame/iDroid_o3，需仓库管理员开启 Issues。
- 1507 日志显示相机服务收到请求，但没有打开视频流。1508 在指定 Duo 缓存上记录 ISP 调用目标，不跳过未经确认的函数。
- 备用显示路径交替使用两张位图，增加一帧内存开销。复现输入闪烁后请在同一进程导出日志，对照 device.txt 中的 Panel bitmap draws 和 Layer submit。
- 黑屏和闪烁均需真机验证。请勿公开完整日志。

## O3 1507 · 网络与线程调度预览版

[查看 1507 发布说明与源码](https://github.com/zygame/iDroid_o3/releases/tag/o3-1507) · [1507 源码](https://github.com/zygame/iDroid_o3/tree/fix/xring-o3-1507)

小米 18 Fold（玄戒 O3）测试版，版本号 0.12.0-1507-o3，可覆盖安装同签名的 1505 和 1506。请先备份重要数据。

- 为 iOS 网络路径补充 DNSAgent，修正 Wi-Fi 配置残留和导出日志时的 DNS 锁检查。
- 修正线程栈提示、互斥锁策略及辅助线程优先级。导出的 device.txt 包含提交与呈现间隔统计。
- 增加 ISP 调用栈和相机设备查询记录。应用内“源代码”指向 O3 仓库。

**已知限制** 1506 真机仍出现相机会话创建超时。1507 的相机预览、Apple 应用内容加载和流畅度改善均待真机确认。请勿公开上传含个人信息的完整日志。

APK 在提交前构建，内置版本标识为 df7916bc-dirty（完整哈希加 dirty 后缀），沿用 1505 的 GPU 和 guest 组件。请按下列 SHA-256 核对文件。

`896fc1951d55d94a5f119bdc8dd3cf6a9e1804ae9ba7879b013bb30d92eb8fcd`

本轮移植上游 tiann/iDroid 的 #4766、#4702、#4779 和 #3513。测试时请分别检查 App Store 首页、Safari 网页和相机首帧，并在安卓设置中运行“网络诊断”。

## O3 1506 · 相机与显示诊断

分支 `fix/xring-o3-1506` 基于 1505（`df7916bc`）。新增相机会话 IPC 记录、启动后 3、8、15 秒的线程采样、ISP 模块映射结果和显示帧间隔统计。固件准备工具会保留预热扫描结果。

复现时打开相机至少 30 秒，再从安卓端导出日志。重点检查 `fwprep-job.log` 与本次启动的 `ikernel.log`。分享前请检查日志中的个人信息。

## O3 1505 · 相机 Provider 证据与 Duo ISP 预热尝试

分支 `fix/xring-o3-1505`（`df7916bc`）：在 `ikernel` 记录相机 provider 加载证据（`92f64ed3`）；在 Duo 缓存按符号名定位并尝试跳过 ISP shader prewarm（`54345b29`）。

## O3 1504 · DNS 分层定位与崩溃模块统计

分支 `fix/xring-o3-1504`（`eb38a0f8`）：证明失效的 DNS 层并解除发布者锁卡死（`f22c03b4`）；在 `ikernel` 记录 guest 崩溃所在模块名并统计 `cameracaptured` 启停（`50d8dfcd`）。

## O3 1503 · 上游合并、镜头筛选与无网络分层诊断

分支 `fix/xring-o3-1503-full`（`9ff144c6`）：合并上游 `tiann/iDroid` `main`（`1c8632da`）；`fwprep` 按 board profile 仅配置匹配镜头并跳过不匹配镜头（`3cc840dd`）；无网络时按 en0 / libc / TCP / HTTPS 分层输出诊断（`4d246c40`）。

## O3 1502 · GPU Whole-out 归因与 DNS/相机边界收敛

提交 `b542c8f8`：新增 `reims-vgpu` whole-out 字节按阻塞原因与下次访问归因补丁；收紧 DNS 迁移边界（`a2df0471`）；相机显式选择 board profile 并记录全链路日志（`dbe4af3b`）。

## O3 1501 · Duo 相机切片与独立 DNS 任务

提交 `cfa58f34`：Duo 相机黑屏诊断并支持 `arm64e_x1` provider 切片（`68fb0d34`）；不依赖 `mDNSResponder` 注册 DNS 任务并记录 DNS 活动（`0e329177`）。

## O3 1500 · Duo iPhone 入口补全与 GPU 补丁增补

分支 `fix/xring-o3-1500`（`149514a9` / `32044396`）：赋予 iPhone Duo 完整 iPhone 硬件、面板、Sileo 与安全启动入口，按 root board profile 配置相机；GPU 新增跨 fence-update 延迟 whole-out 与队列内松散 image block 复用。

## O3 1498 – 1499 · 真机诊断探针与池压力回收

提交 `7203d79d`、`83801aee`：`1498` 新增 `diag1498` 诊断补丁定性 XRing O3 host import 内存类型不交；`1499` 新增跨 fence-wait 延迟 whole-out、池内存压力下回收 image reserves、大块优先排空松散块队列与 import usage 探针。

## O3 1497 · 首批 GPU 优化与独立 O3 架构

分支 `opt/xring-o3-perf`（`79f27c02`，基于 `fix/xring-o3-disjoint-image-memory-v2` `8ff203a2` 与 `bd568cee`）：适配分离图像/缓冲区内存类型与 program-scope 纹理/采样器参数绑定，并落地首批 7 个 XRing O3 GPU 优化补丁。

- **基线分支**：`origin/exp/iphone-duo`（`e52fbb82`）→ 已合并至上游 `main`（`873056e7`）

## 优化补丁汇总（共 16 个：`metal2vulkan` 9 个、`reims-vgpu` 7 个）

### `metal2vulkan`（[`gpu/patches/metal2vulkan/series`](gpu/patches/metal2vulkan/series)）

| 补丁 | 轮次 | 解决的问题与改动 |
| --- | --- | --- |
| [`Runtime-support-disjoint-image-and-buffer-memory-typ.patch`](gpu/patches/metal2vulkan/Runtime-support-disjoint-image-and-buffer-memory-typ.patch) | 基线 | 支持图像与缓冲区内存类型不交：回退 `Source::HeapOwn` 并为无法使用 buffer Private 类型的 `Bind::Pooled` 图像引入纯 `VkDeviceMemory` 16 MiB image-only 块池（含热备用块与延迟释放）。 |
| [`AIR-bind-program-scope-textures-and-samplers-as-para.patch`](gpu/patches/metal2vulkan/AIR-bind-program-scope-textures-and-samplers-as-para.patch) | 基线 | 将 program-scope 纹理与采样器作为参数绑定。 |
| [`Runtime-accept-verified-physical-page-aliases-for-no.patch`](gpu/patches/metal2vulkan/Runtime-accept-verified-physical-page-aliases-for-no.patch) | 1497 | 启动时用私有匿名页做双向 flush/invalidate 探测，确认物理页别名一致性后允许非一致 `HOST_ALLOCATION_EXT` 导入返回不同虚拟地址。注：真机定性（1498/1499 探针）显示此驱动上 region buffer 的 host import 因内存类型不交（offered `0x2` 与 listed `0x4100`）结构性不可能，`rt-imports-refused` 仍全量拒绝、走拷贝回退；探针保留作回归监测。 |
| [`Runtime-accept-VK_ARM_rasterization_order_attachment.patch`](gpu/patches/metal2vulkan/Runtime-accept-VK_ARM_rasterization_order_attachment.patch) | 1497 | 在 `floor.rs` 缺失 `EXT` 扩展名时回退到 `VK_ARM_rasterization_order_attachment_access`（映射至 `ExtRasterizationOrderAttachmentAccess` 复用翻译器），减少无序 attachment fetch 降级与 pass 内 barrier。 |
| [`Runtime-tier-image-only-pools-reclaim-idle-blocks-an.patch`](gpu/patches/metal2vulkan/Runtime-tier-image-only-pools-reclaim-idle-blocks-an.patch) | 1497 | image-only 池按 `Small`（2 MiB）/ `Medium`（8 MiB）/ `Large`（> 4 MiB 精确独占、0 预留）分档并串行化慢路径分配，空闲阶段回收空闲 block，同时允许 `StorageMode::Memoryless` 的 `Source::HeapOwn` 纹理使用 `Bind::Transient`，缓解 Jetsam 内存压力。 |
| [`Runtime-keep-cross-pass-shadow_clean-across-over-buf.patch`](gpu/patches/metal2vulkan/Runtime-keep-cross-pass-shadow_clean-across-over-buf.patch) | 1497 | over-buffer 拷贝不再清空跨 pass 的 `shadow_clean`，减少重复上传与 invalidation。 |
| [`Runtime-diag1498-diagnostics-for-XRing-O3-import-poo.patch`](gpu/patches/metal2vulkan/Runtime-diag1498-diagnostics-for-XRing-O3-import-poo.patch) | 1498 | 输出 import-gate（驱动、内存类型位图、别名探测原因）、raster-order 扩展选择（EXT vs ARM）与 image pool 分档快照（每 10s 或增长 64 MiB）。 |
| [`Runtime-reclaim-image-reserves-under-held-pressure-d.patch`](gpu/patches/metal2vulkan/Runtime-reclaim-image-reserves-under-held-pressure-d.patch) | 1499 | 在 held 内存压力下立即回收空闲 image reserves（释放时不再保留新热备用），排空 `Loose::ImageBlock` 队列时优先释放大块并探测 import usage。 |
| [`Runtime-reuse-queued-loose-image-blocks-for-placemen.patch`](gpu/patches/metal2vulkan/Runtime-reuse-queued-loose-image-blocks-for-placemen.patch) | 1500 | 分配前优先整块复用队列内同内存类型且冗余不超过 1/16（上限 1 MiB）的 `Loose::ImageBlock`，并统计 `large_reuse_*` 与 `loose_delay_*` 指标。 |
| [`Runtime-release-a-full-command-pool-s-memory-on-Arm-.patch`](gpu/patches/metal2vulkan/Runtime-release-a-full-command-pool-s-memory-on-Arm-.patch) | 1513 | 上游 PR `#5020`（作者：Arlia Étoile / `@Arlia-Etoile`）：在 Arm 驱动上释放已满 command pool 的内存。 |
| [`Runtime-query-external-buffer-requirements-via-vkCre.patch`](gpu/patches/metal2vulkan/Runtime-query-external-buffer-requirements-via-vkCre.patch) | 1513 | 改编自上游 PR `#4001` / `#4000`（作者：hiviki / `@burugou05-wq`）：改用 `vkCreateBuffer` 查询外部缓冲区需求、支持对齐填充的 dma-buf 导入，补充 O3 Mali r56p0 non-coherent cached dma-buf 导入与别名探测，`RUNTIME_VERSION` 升至 `2716`。 |

### `reims-vgpu`（[`gpu/patches/reims-vgpu/series`](gpu/patches/reims-vgpu/series)）

| 补丁 | 轮次 | 解决的问题与改动 |
| --- | --- | --- |
| [`rt_platform-warn-once-on-first-host-pointer-import-r.patch`](gpu/patches/reims-vgpu/rt_platform-warn-once-on-first-host-pointer-import-r.patch) | 1497 | 首次遇到非 `Quiesced` 的 host-pointer 导入拒绝时输出一次 `warn` 日志，便于真机排查残留拒绝原因。 |
| [`surface_cache-keep-shapes-clean-after-whole-out-into.patch`](gpu/patches/reims-vgpu/surface_cache-keep-shapes-clean-after-whole-out-into.patch) | 1497 | `reconcile_shapes` 将 shape 完整拷回 cache buffer 后记录 `(block, shape_id)`（后续再次写入则在 `note_shape` 中移除），在 `shapes_written` 中跳过冗余 `mark_dirty`，保留 `cache.written` / `cache.changed` 供下载使用。 |
| [`decode-coalesce-consecutive-render-whole-outs-for-un.patch`](gpu/patches/reims-vgpu/decode-coalesce-consecutive-render-whole-outs-for-un.patch) | 1497 | 通过保守前瞻 `next_render_exempt_from_whole_out` 合并同一 command buffer 内连续豁免 render encoder 的 `unshaped_out` 全量回写；在非豁免 encoder、event、`split_here` 与 `walk()` 结束前自动 flush。 |
| [`diag1498-count-import-refusal-paths-and-whole-out-bl.patch`](gpu/patches/reims-vgpu/diag1498-count-import-refusal-paths-and-whole-out-bl.patch) | 1498 | 统计 host-pointer 导入拒绝路径与 whole-out 阻塞原因计数。 |
| [`decode-defer-whole-out-across-fence-waits-narrow-blo.patch`](gpu/patches/reims-vgpu/decode-defer-whole-out-across-fence-waits-narrow-blo.patch) | 1499 | 跨 fence wait 延迟 whole-out 回写，并按 block 收窄阻塞范围。 |
| [`decode-defer-whole-out-across-fence-updates.patch`](gpu/patches/reims-vgpu/decode-defer-whole-out-across-fence-updates.patch) | 1500 | 跨 fence update 继续延迟 whole-out 回写，减少中间全量回传。 |
| [`diag1498-attribute-whole-out-bytes-by-blocking-reaso.patch`](gpu/patches/reims-vgpu/diag1498-attribute-whole-out-bytes-by-blocking-reaso.patch) | 1502 | 按阻塞原因与下一次访问类型归因 whole-out 回写字节数。 |
| [`os-graphics-c-support-direct-dma-buf-backing-for-reg.patch`](gpu/patches/reims-vgpu/os-graphics-c-support-direct-dma-buf-backing-for-reg.patch) | 1513 | 上游 PR `#4001`（作者：hiviki / `@burugou05-wq`）：支持为 region block 直接注册 dma-buf 并绕过 `/dev/udmabuf`。 |
| [`os-graphics-c-vulkan-probe-dma-buf-import-fast-path-.patch`](gpu/patches/reims-vgpu/os-graphics-c-vulkan-probe-dma-buf-import-fast-path-.patch) | 1513 | 配合 O3 补充 `rvg_graphics_device_probe_dma_buf`、`has_registered_dma_buf` 快路径与 `made_import` 非一致导入追踪。 |

## 真机验证关注指标（`gpu-host.log`）

- `rt-imports-refused`（及 `rt-shared-flushes` / `rt-shared-invalidates` 与额外 RAM 占用；若仍有拒绝，查看一次性 `warn` 日志）
- `rt-texture-block-held-bytes-most` 与 Jetsam 杀进程次数
- `metal2vulkan-degrade-unordered-fetch-within-draw`、`rt-in-pass-barriers`、`rt-attachment-read-copies`
- `rt-shape-whole-outs` 与 `rt-shape-written-back`

## 测试 APK 打包说明

- 本分支包含 Android host 端 GPU 补丁（`metal2vulkan-runtime`、`reims-vgpu`、`reims-vgpu-vulkan`）以及 `kernel/`、`app/`、`tools/fwprep/` 改动；iOS/macOS guest bundle 与守护进程同步自上游 `beta`（`3b16fdf4`），Mesa/PanVK 驱动 `.so` 保持自上游 `beta`（`873056e7`）。
- 打包时请显式传入递增的 `VERSION_CODE` 与 `VERSION_NAME`（此版本为 `1535`）：
  ```sh
  VERSION_NAME="0.13.0-1535-o3" VERSION_CODE=1535 scripts/build-apk.sh
  ```
- 如需与上一版测试包无损覆盖安装，请复用同一份 `build/debug.keystore`（alias: `debug`，SHA-256 指纹 `B7:72:C7:4D:FF:56:83:37:9B:BB:DF:00:1C:56:28:8F:75:B2:DC:7E:91:7E:27:CC:F6:DB:2B:1E:25:08:64:78`）。

---

<details>
<summary>原始 iDroid README（点击展开）</summary>

<p align="center">
  <img src="assets/idroid-logo.svg" alt="iDroid" width="96" height="96">
</p>

<h1 align="center">iDroid</h1>

<p align="center">
  Run unmodified iOS natively on Android, inside an ordinary app.<br>
  Or iPadOS, macOS, watchOS, tvOS.<br>
  No flashing. No root. No CPU emulation.
</p>

<p align="center">
  <a href="https://idroid.run/">Website</a> ·
  <a href="https://github.com/zygame/iDroid_o3/releases/latest">Download APK</a> ·
  <a href="https://youtube.com/shorts/Af5EwiU-crM">Demo Video</a> ·
  <a href="KNOWN-ISSUES.md">Known Issues</a> ·
  <a href="https://github.com/tiann/iDroid/discussions">Discussions</a>
</p>

---

iDroid runs an unmodified iOS system on Android — up to the Home Screen and apps — natively
on your phone's arm64 CPU, inside an ordinary app, without root or flashing. There is no CPU
emulation and no hypervisor: a small program, `ikernel`, stands in for Apple's XNU kernel.
Apple's other systems are built on the same kernel, so iDroid runs them too: see
[Supported systems](#supported-systems).

> **Work in progress.** Expect rough edges and missing features. iDroid contains no Apple
> software: the app downloads the firmware directly from Apple's servers onto your device.

## Demo

<p align="center">
  <a href="https://youtube.com/shorts/Af5EwiU-crM">
    <img src="https://img.youtube.com/vi/Af5EwiU-crM/maxresdefault.jpg" alt="iOS 27.2 running on Android in an ordinary app" width="600">
  </a>
</p>

<p align="center">
  <a href="https://youtube.com/shorts/Af5EwiU-crM">Watch on YouTube Shorts: iOS 27.2 running on Android in an ordinary app</a>
  · Interactive preview at <a href="https://idroid.run/">idroid.run</a>
</p>

## Supported systems

| System | Device | Status | Download | Free storage |
| --- | --- | --- | --- | --- |
| **iOS 27.2.1** | iPhone 14 | Default, the most complete | 11 GB | 50 GB |
| **iPadOS 27.2.1** | iPad mini (6th generation) | Supported | 10.5 GB | 50 GB |
| **macOS 27.2.1** | MacBook Air (M1) | Experimental | 14 GB | 65 GB |
| **watchOS 27.2** | Apple Watch Series 9 | Experimental | 5 GB | 24 GB |
| **tvOS 27.3** ([guide](docs/tvos.md)) | Apple TV 4K | Experimental | 5 GB | 26 GB |
| **HomeView Software 27.3** ([guide](docs/homeview.md)) | Apple HomeView | Experimental | 7.4 GB | 29 GB |

Choose one on the welcome screen, and add others later in **Settings → Device**. The app
downloads and prepares each of them on the phone. They are installed side by side, each with
its own apps and data, and one runs at a time. In the experimental ones, some system services
and apps do not work yet.

## What it can do

This list is about iOS; the other systems share the kernel, the graphics and the network.

- **Ordinary app, no flashing or root.** Your Android system and data stay untouched.
  Switching away keeps iOS running in the background; force-stopping or uninstalling the app
  shuts it down cleanly.
- **Native speed.** iOS code runs directly on your phone's CPU with no instruction
  translation. After initial setup, iOS boots to the Home Screen in under a minute.
- **Hardware-accelerated graphics (up to 120 FPS).** Metal runs on your phone's GPU via
  Vulkan at up to your screen's refresh rate. Devices without a supported GPU are not
  supported; CPU rendering can be chosen there, and is slow.
- **Full-screen touch, gestures, keys, and sound.** Displays edge-to-edge around camera
  cutouts, supports iOS edge swipes (Home, Control Center) and Android volume keys, and
  plays iOS audio through your speaker.
- **Internet access.** iOS apps share your Android device's outbound network connection,
  while internal listening services stay confined to loopback.
- **Install `.ipa` apps.** Share an `.ipa` file to iDroid or open it with *"Install in
  iOS"* to install unencrypted builds onto the Home Screen. (App Store downloads are
  encrypted and will not run.) The same installer accepts IPA-format `.tipa` files.
  For downloads inside iOS, install **iDroid Assistant** in Android settings
  within iDroid, then share a file from Files to iDroid and confirm in iOS.
  This does not provide TrollStore privileges.
- **Browse an Android folder in Files (experimental).** Choose *Shared Android folder*
  in iDroid settings and grant read access to one folder. In the iOS assistant, tap
  *Connect or refresh Android folder*, then enable *iDroid* in *Files → Browse → … → Edit*.
  Update the assistant in iDroid settings after upgrading the bundled provider.
  Refresh from the assistant after changes. Stopping sharing blocks new reads but
  does not erase copies already downloaded to iOS.

## How it works

Android phones and Apple's devices share the arm64 architecture, so iDroid replaces only the
kernel. iOS is the example here; the other systems run the same way:

- **`ikernel` plays XNU.** Every system call iOS makes is intercepted via `seccomp` and
  answered by `ikernel` (BSD calls, Mach IPC, IOKit, and more).
- **Real processes.** Each iOS process runs as a Linux process inside the app's sandbox,
  sharing kernel state through shared memory.
- **Metal on your GPU.** On supported GPUs, Metal is translated to Vulkan through
  [reims-vgpu](https://github.com/steelbrain/reims-vgpu) and `metal2vulkan`, with CPU
  rendering as fallback.
- **Hardware described, not emulated.** The display, touch, volume keys, speaker, and motion
  sensors (accelerometer, gyroscope, magnetometer, with device motion and which way up the
  phone is held, so the screen turns with it), and the ambient light sensor (for True Tone)
  are exposed directly to iOS as its own devices.

For technical details, see [docs/architecture.md](docs/architecture.md) and
[gpu/README.md](gpu/README.md).

## Requirements

The in-app setup guide checks your device automatically. See
[KNOWN-ISSUES.md](KNOWN-ISSUES.md) for current device and GPU compatibility.

| Requirement | Details |
| --- | --- |
| **Processor** | arm64 with LSE atomics |
| **Kernel** | Linux 4.19+ without pointer authentication. With it, Linux 5.13+ or a kernel with PAC key control backported (e.g. Android 5.10 GKI). |
| **Memory** | 6 GB RAM for iOS, 8 GB recommended. Support for 4 GB is experimental. Enable memory expansion if available. |
| **Free storage** | 50 GB free for iOS (less when using a local IPSW file), 24 to 65 GB for [the other systems](#supported-systems) |
| **GPU** | Android 11 or later and a supported GPU ([KNOWN-ISSUES.md](KNOWN-ISSUES.md#gpu)). Other devices are not supported: iOS starts there only once you choose CPU rendering, which is slow. |
| **Firmware** | iOS 27.2.1 for iPhone 14, or [another system's](#supported-systems), downloaded from Apple's servers during setup (Apple's software, under Apple's license; complying with that license is up to you) |

## Getting started

1. Download the latest `iDroid-*.apk` from
   [Releases](https://github.com/zygame/iDroid_o3/releases/latest), install it, and open it.
   Untested builds of the latest code, made at every change, are the
   [beta](https://github.com/zygame/iDroid_o3/releases/tag/beta) pre-release; turn on
   **Settings → About and updates → Beta builds** to be offered them in the app.
2. Choose a system (iOS unless you pick another) and follow the first-run setup guide:
   - **Check device:** checks processor, kernel, memory, storage, and GPU.
   - **Allow processes:** lifts Android's child-process ("phantom process") limit
     (Developer options on Android 13+, ADB on Android 12) and allows background running.
   - **Get firmware:** downloads the required firmware (~11 GB for iOS, resumable) from
     Apple's servers, or lets you pick a firmware file already on your phone.
   - **Prepare:** unpacks and prepares the firmware on the phone (about two minutes).
3. **Boot.** The first boot of iOS takes a few minutes at the Apple logo, like setting up a
   newly restored iPhone. Later boots take under a minute and go straight to the Home Screen
   (by default there is no lock screen, and the side button does not lock; Settings → Display and graphics → Lock Screen turns the guest's own Lock Screen on, locking iOS when you leave iDroid and waking it to the Cover Sheet when you return — swipe up to unlock, with no guest passcode, so Android's lock remains the protection). macOS starts at its login
   window instead: sign in as `darwin` with the password `darwin`.
4. **Add another system** (optional) in **Settings → Device**, and switch between the
   installed ones there. Switching shuts down the one that is running.

### Getting back to Android

Leave iDroid the way you leave any app, with the Android home gesture or the recents button, then long press the iDroid icon on your home screen, open Settings, and scroll to the bottom of the first page. **Shut down all instances** stops the running systems, the GPU host and the background service, then closes the app, and you are back on Android. Apps and data stay where they are.

The Android back button will not do it. On iPhone it sends the iOS home command, which keeps you inside.

Swiping the app away is not the same thing either. iOS keeps running in the background until you shut it down, unless you turn on **Shut down iOS on swipe** under Settings, Navigation and input.

If you want the space back rather than a way out, delete the system instead: Settings, Device, **Delete a system**.

### External keyboards

Connect a physical keyboard to Android before boot or while iOS is running. The phone
accepts up to eight keyboards independently, including standalone keypads that
Android identifies by their ten numeric keypad keys. To select a layout in iOS, open
**Settings → General → Keyboard → Hardware Keyboard**. Android forwards key presses.
iOS handles input methods and key repeat. Leaving the panel releases held keys.
Unplugging the last keyboard removes it from iOS and restores software input.
Android can reserve system shortcuts and some keyboards handle Fn internally. Lock lights
can follow iOS only when Android exposes them as individually controllable lights.

### External mice

Connect a mouse to Android before or while iOS is running. iOS receives up to eight
independent mice with relative movement, horizontal and vertical scrolling and up to
eight buttons when Android delivers the extra buttons as distinct keys. Apps can
use `GCMouse` directly. iDroid does not draw a cursor or turn clicks into touches.
If a typing keyboard also advertises a mouse, its pointer appears only after actual
movement, a mouse button press or scrolling. Typing alone does not capture the pointer.

For the iPhone system pointer, enable **Settings → Accessibility → Touch → AssistiveTouch**
in iOS. **Pointer Style** controls automatic hiding. **Always Show Menu** controls the
floating menu button.

### Stylus

An Android stylus such as the S Pen is an Apple Pencil on the iPad, with pressure, tilt,
hovering and the eraser. A click of the pen's button is the Pencil's double-tap (in Notes,
for example, it switches to the eraser and back). The iPhone and the Mac take no Apple Pencil,
so there the pen is a mouse: hovering moves the pointer, the tip taps (the Mac's left
button), and a click of the pen's button, or the tip with the button held, is a right click. The iPhone shows its
pointer only with AssistiveTouch on, as for a mouse.

### Game controllers

Connect up to four controllers to Android before boot or while iOS is running.
Each has its own sticks, triggers, buttons, player indicator and vibration output.
Disconnecting one releases its controls without resetting the others. Games use the
system Game Controller framework. Controller-specific features depend on what Android
exposes. Player lights and independent motors require support from the controller and
Android. Nintendo player assignment stays in iOS because Android's Switch LED driver can
block input across the entire phone. iDroid never opens a light session on these
controllers or drives raw brightness LEDs as player indicators. Rumble needs Android
to expose a controller vibrator. For instance, a Switch-compatible controller can
provide motion but not vibration on a kernel built without Nintendo force feedback.

A left and right Joy-Con automatically share one slot. Existing pairs stay together.
Disconnect either half to use the other separately. With several unmatched
halves, Android device order decides the pairs.

On Android 12 or later, controllers can supply their own accelerometer and gyroscope
and receive RGB light commands. DualShock 4 and DualSense touchpads need absolute
Android touchpad events. Elite paddles and M1–M4 need distinct key codes. Buttons
that firmware maps to the same codes as face buttons remain indistinguishable.
An unambiguously matched USB controller headset can play the guest's audio. Other
audio routes stay with Android. There is no controller microphone input, programmable
DualSense trigger resistance, HD audio haptics or vendor configuration editor.

For local builds, run `scripts/build-gamepad.sh` before `scripts/build-apk.sh` to include
the feedback plug-in. No USB takeover or root is needed.

### Running in Docker

You can also run iOS with iDroid on an `arm64` Linux host (Linux 5.13+) or an Apple Silicon Mac
(via OrbStack, Docker Desktop, or Colima) with at least 8 GB of RAM available to Docker
(on macOS, allocate at least 8 GB to the Docker VM) and ~40 GB free disk:

```sh
docker run --rm -it \
  --platform linux/arm64 \
  --security-opt seccomp=unconfined \
  -p 127.0.0.1:8080:8080 \
  -v idroid-data:/data \
  ghcr.io/tiann/idroid:latest
```

The image contains no Apple firmware: on first start, it downloads the required iOS
firmware (~11 GB) from Apple's servers into the `idroid-data` volume and prepares the
rootfs; subsequent runs reuse that volume. Once booted, open http://127.0.0.1:8080 for the
interactive web viewer. See [Dockerfile](Dockerfile) and
[docker-compose.yml](docker-compose.yml) to build locally or mount optional guest
components.

### Troubleshooting & bug reports

Read [KNOWN-ISSUES.md](KNOWN-ISSUES.md) before opening an issue. Right after the problem,
before reopening the app (each boot overwrites the log), long-press iDroid's icon →
**Settings** → **Feedback and diagnostics** → **Share logs**. Attach the ZIP to a
[bug report](https://github.com/tiann/iDroid/issues/new/choose).

## Documentation

Want to build iDroid from source, inspect how it works, or contribute?

| Document | Contents |
| --- | --- |
| [docs/building.md](docs/building.md) | Building from source, deploying from a computer, and host-side firmware setup |
| [docs/development.md](docs/development.md) | Running tests, `ikernel` options, remote panel/audio tools, and debugging |
| [docs/tvos.md](docs/tvos.md), [docs/homeview.md](docs/homeview.md) | Using the Apple TV and HomeView systems, and how their firmware is prepared |
| [docs/visionos.md](docs/visionos.md) | Running visionOS on one display, requirements, and controls |
| [docs/layers.md](docs/layers.md) | Layered architecture and the contracts in `docs/contracts/` |
| [docs/pacga.md](docs/pacga.md) | Rewriting trapping `pacga` instructions to stubs on cores without PAuth |
| [docs/settings-and-translations.md](docs/settings-and-translations.md) | Android Settings layout and translation guidelines |
| [docs/architecture.md](docs/architecture.md) | System internals, Android app details, host links, and repository layout |
| [gpu/README.md](gpu/README.md) | Hardware rendering, GPU build, tests, and frame-rate benchmarks |
| [docs/gpu/README.md](docs/gpu/README.md) | GPU engineering notes and driver workarounds |
| [KNOWN-ISSUES.md](KNOWN-ISSUES.md) | Known issues, device requirements, and GPU support status |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Licensing rules, DCO sign-off, and clean-room policy |

## Legal

iDroid is an independent project, not affiliated with or endorsed by Apple or Google.
iOS, iPhone, iPad, iPadOS, Mac, macOS, Apple Watch, watchOS, Apple TV and tvOS are trademarks
of Apple Inc.; Android is a trademark of Google LLC.

This repository contains no firmware and no code of Apple's. `kernel/gen/` holds names of
system calls and MIG routines taken from the tables in Apple's open-source XNU;
`gpu/bundle/compat/` declares a few calls and records as those sources give them, and names
one class of the firmware's IOGPU framework, for the link.

The Android robot in the app's icon and boot picture is reproduced or modified from work
created and shared by Google and used according to terms described in the
[Creative Commons 3.0 Attribution License](https://creativecommons.org/licenses/by/3.0/).
The apple is the project's own drawing.

## License

Copyright (C) 2026 the iDroid authors (each commit's author, in the git history).

iDroid is free software: you can redistribute it and/or modify it under the terms of the
GNU General Public License as published by the Free Software Foundation, either version 3
of the License, or (at your option) any later version ([LICENSE](LICENSE)). It is
distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the
implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. Each source file
names its license on its first line (`SPDX-License-Identifier`).

As section 7(e) of the GPL allows, the license grants no rights under trademark law to the
name "iDroid" or to the project's picture: a changed version takes a name and an icon of its
own ([TRADEMARKS.md](TRADEMARKS.md)).

Other people's work in the repository and in the app stays under its own license:

- `gpu/patches/` holds changes to `reims-vgpu` and `metal2vulkan`, which are their authors'
  under the GNU GPL (version 2 or later) or LGPL (version 3 or later); the patches, and
  `gpu/bundle/compat/` that the bundle's build uses, carry those licenses
  (`GPL-2.0-or-later OR LGPL-3.0-or-later`). The app carries the two built from their
  sources at the commits `gpu/sources.lock` pins, with these patches.
- `tools/fwprep/aea/` is blacktop's, under the MIT license
  ([its LICENSE](tools/fwprep/aea/LICENSE)).

Contributions are under the license of the files they change, signed off under the
Developer Certificate of Origin: [CONTRIBUTING.md](CONTRIBUTING.md).

</details>
