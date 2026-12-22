<div align="center">
  <img src="ICON_256.PNG" width="88" alt="MiProxy">
  <h1>MiProxy 3.1.1 · 测试版</h1>
  飞牛 fnOS 上的 mihomo 管理应用<br>
  开发者 陈先生　·　QQ 56025192　·　<a href="https://gx3.cn">官网 gx3.cn</a>
</div>

MiProxy 为 NAS 和局域网设备提供 HTTP / SOCKS5 代理。通过飞牛管理员账号即可管理订阅、选择节点、查看分流规则和诊断 TUN。内置 Zashboard 和 MetaCubeXD。

[查看 3.0.1 发布说明](https://github.com/56025192/miproxy-fpk/releases/tag/v3.0.1) · [升级注意事项](#升级注意事项) · [怎样判断 TUN 生效](#怎样判断-tun-生效) · [数据和排障](#数据和排障)

## 添加和切换订阅

> 本分支的 3.1.1 测试版支持多订阅和本地自动转换。下方已发布的 3.0.1 安装包仅支持单订阅。

1. 打开「订阅 → 添加订阅」，填写名称并输入远程订阅地址，或选择「上传订阅文件」「粘贴节点或订阅内容」。首次添加会自动启用。之后添加默认只保存，勾选「保存后立即切换到这个订阅」即可直接使用。
2. 在「概览 → 快捷管理」选择要使用的订阅，也可以点击订阅列表中的「切换」。同一时间只使用一份配置。切换会同步更换节点、策略组和分流规则，保留代理端口、认证、模式与 TUN 设置。
3. 每个订阅都有独立的 YAML 缓存。切换前会校验缓存，不必重新下载订阅文件。节点可用性和外部 provider 仍取决于网络。只有当前远程订阅会定时刷新，备用订阅也可以手动刷新。校验失败时保留原配置，热重载失败时尝试回滚。
4. 点击「编辑」可改名、修改刷新周期、更换远程地址或上传新快照。留空地址或未选择新文件会沿用原值。要删除正在使用的订阅，请先切换或停用。停用会保留列表，恢复默认直连配置。删除不会改动 NAS 上的源文件，历史备份仍可能含有旧凭据。

从 3.0.1 或 3.1.0 升级到本分支的测试包时，请先备份并停止应用，再通过飞牛应用中心安装同架构、同版本类型的 FPK。原有远程订阅、NAS 文件或快照会自动成为列表中的当前订阅，无需重新填写地址。

### 订阅自动转换（3.1.1 测试版）

使用「远程订阅」粘贴服务商的 HTTP(S) 订阅地址。每次添加和刷新时，MiProxy 都会在 NAS 上识别内容，无需选择格式或使用第三方转换服务。支持包含 HTTP(S) 地址的 Clash、sing-box 导入链接，以及常见的 `sub://` 编码地址。

| 输入内容 | 导入方式 |
| --- | --- |
| Clash / Mihomo YAML 或 JSON | 保留原有节点、策略组、规则和 provider，管理端口、认证、TUN 等仍由 MiProxy 控制 |
| 通用订阅 | 识别明文和标准或 URL 安全的 Base64。支持 SS、SSR、VMess、VLESS、Trojan、Hysteria、Hysteria2、TUIC、AnyTLS、SOCKS5 和 HTTP(S) 等常见节点链接 |
| JSON | 支持节点数组、SIP008 以及常见 sing-box 出站节点。仅导入节点，忽略其他客户端的路由和入站设置 |
| Surge / Quantumult X | 支持常见 SS、VMess、Trojan、HTTP(S)、SOCKS5 节点行，完整文件仅读取 `[Proxy]` 或 `[server_local]` |

- 只有节点时会生成 `PROXY` 选择组，默认规则为国内 IP 直连，其余交给该组。在「代理节点」确认当前选择。转换成功代表配置通过内核校验，实际连通性还要通过测速或访问测试确认。
- 单个非 HTTP(S) 节点可直接填入地址栏。多个节点请用「粘贴节点或订阅内容」，每行一个。HTTP(S) 代理节点也用粘贴方式，避免被当作远程订阅下载。上传和粘贴均保存为快照，不会自动刷新。
- 转换后在「订阅」查看格式、节点数和跳过项数，在「诊断与日志」查看转换事件。输入和转换后文件各限 16 MiB，节点列表转换最多 10,000 项。订阅地址和节点包含凭据，请勿公开粘贴到问题反馈中。
- 登录页、过期提示、加密私有格式和部分扩展参数无法自动转换。混合列表会跳过无法识别的项，没有可导入的节点或内核校验失败时保留上次可用配置。遇到不兼容时，可尝试服务商提供的通用或 Clash 订阅。

## 已发布版本 3.0.1 下载

**从 2.9.0 等使用 root 的旧版升级，请选本地 TUN 版。** 即使暂时不用 TUN，该版本也能在更新时移交旧文件的权限。全新安装且只需普通代理，建议选标准版。

| NAS 处理器 | 标准版 · 普通代理 | 本地 TUN 版 · 旧版迁移或 TUN |
| --- | --- | --- |
| Intel / AMD（x86_64） | [下载 standard-x86_64.fpk](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/miproxy-3.0.1-standard-x86_64.fpk) | [下载 tun-x86_64.fpk](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/miproxy-3.0.1-tun-x86_64.fpk) |
| 64 位 ARM（aarch64） | [下载 standard-arm64.fpk](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/miproxy-3.0.1-standard-arm64.fpk) | [下载 tun-arm64.fpk](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/miproxy-3.0.1-tun-arm64.fpk) |

四个 FPK 均为未签名本地安装包。两个版本共用应用 ID，只能安装其中一个。请从上表下载对应的 FPK，GitHub 自动生成的 Source code 压缩包不能直接安装。可下载 [SHA256SUMS](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/SHA256SUMS) 核对文件完整性。

## 首次安装

1. 在飞牛「应用中心」选择手动安装，上传与 NAS 架构对应的 FPK。建议设置代理用户名和密码，首次安装先关闭 TUN。
2. 启动后用飞牛管理员账号从桌面打开 MiProxy，也可以在飞牛访问地址后加上 `/app/miproxy/`。系统需支持[飞牛统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration/)。
3. 在「订阅」导入可信订阅（3.0.1 需 Clash YAML），在「代理节点」选择线路。局域网客户端使用 NAS 的 IP 地址和混合端口，默认端口为 `7890`。请勿将代理端口直接暴露到公网。

## 升级注意事项

> **2.9.0 可以直接更新到 3.0.1 本地 TUN 版，无需卸载或先安装 3.0.0。** 只替换程序文件会跳过权限移交和配置迁移。3.0.0 用户建议沿用当前版本类型和 CPU 架构。

1. **先备份。** 在局域网内操作，确保可以恢复 NAS 访问。建议关闭旧版 TUN，在应用中心停止 MiProxy，再备份 `/var/apps/miproxy/etc` 和 `/var/apps/miproxy/var` 指向的实际数据。备份含订阅和凭据，请妥善保管。
2. **在应用中心更新。** 上传同架构的 FPK 并按向导更新。2.7、2.8、2.9 等旧版使用 root 保存的文件可能无法由标准版接管。若提示旧服务仍在运行，请先停止旧版再重试，切勿把整个目录设为全员可写。
3. **核对配置。** 使用飞牛管理员账号重新打开 MiProxy。旧版 9090 管理入口和面板密钥已停用。检查认证、订阅、节点和代理端口。NAS 文件订阅需要包用户有读取权限，也可通过网页上传订阅文件。若原来对外提供 DNS，请检查 53 等低端口的权限，必要时改为 1053 并同步修改客户端。
4. **验证 TUN。** 如果升级前保留了开启状态，新版会尝试恢复。若恢复失败，应用会尝试退回普通代理并记录原因。先确认普通代理可用，再按下方说明检查 TUN。只剩远程连接时请勿切换 TUN，以免路由或 DNS 变化中断访问。

如果升级后进入恢复模式，请先保留现有文件，检查 `var/before-3.0.1/` 和独立备份，再按管理页提示恢复。请勿通过删除数据卸载来排障。

**验证范围**　2.9.0 直升、权限移交、TUN 开关和重启恢复已在 x86_64 隔离 Linux 虚拟机验证。ARM64 已检查构建和包内容。具体 fnOS 版本、网关身份、存储卷权限和外网分流仍需在实际设备确认。

## 怎样判断 TUN 生效

「概览」和「设置」共用一个 TUN 开关。操作会立即应用，开启前需要确认。开关表示保存的意图，诊断页同时检查实际内核和系统网卡。

| 看到的状态 | 如何判断 |
| --- | --- |
| 暂不可用 | 检查 mihomo 网络管理权限和 `/dev/net/tun` 设备。缺权限时普通代理仍能工作 |
| 未开启 | 内核没有启用 TUN，权限就绪也不会自动接管 |
| 尚未确认或状态未知 | 内核或网卡状态不一致，或暂时无法读取控制接口。查看 TUN 和内核日志 |
| 已开启 | mihomo 报告已启用指定的 TUN 设备，且系统中的 `miproxy` TUN 接口处于 UP 状态 |
| 已开启 · 有流量 | 虚拟网卡已记录字节。用 NAS 本机发起新请求，观察收发计数是否增加，在「连接」核对实际使用的线路 |

在「诊断与日志」点击「检测 10 秒流量」，同时在 NAS 发起请求。检测只比较同一网卡的收发计数，不向外发送测试数据。网卡有流量不代表所有请求都经过代理节点，规则仍可选择 DIRECT。其他设备使用 NAS 作为网关还需要相应的网络设置。TUN 会改变路由和 DNS，避免在只有远程连接的情况下切换。

「诊断与日志」支持按 TUN、内核、服务、订阅、设置或异常筛选，导出当前筛选结果。保留最近 150 条事件，记录网卡状态变化、首次检测到流量、权限不足、启用失败和回退等信息。仅显示应用生成的事件摘要，不把原始连接日志、订阅 URL 和账号密码写入该列表。日志时间按浏览器时区显示。

## 权限边界

标准版使用 `run-as=package`，不包含 root 初始化助手，通常无法开启 TUN。本地 TUN 版的生命周期脚本使用 root 准备权限，管理服务和 mihomo 均以普通应用用户运行。

飞牛[官方 FAQ](https://developer.fnnas.com/docs/faq/)规定，声明 `run-as=root` 或长期以 root 运行 Web 服务、后台监听进程的应用不能上架。[应用权限](https://developer.fnnas.com/docs/core-concepts/privilege/)目前公开了包用户和附加组配置，未给出向单一进程授予 `CAP_NET_ADMIN` 的上架接口。加入设备组不能替代网络管理能力。**本地 TUN 版不符合上架要求**。标准版解决了这项 root 限制，仍需按[正式上架流程](https://developer.fnnas.com/docs/quick-started/publish-application/)完成签名、真机验证和审核。[未签名 FPK](https://developer.fnnas.com/docs/quick-started/app-signing/)仅供本地调试。

- 管理进程启动时检查实际 UID 和有效的网络管理能力。拒绝以 root 或持有 `CAP_NET_ADMIN` 的身份提供管理服务。TUN 检查读取实际 mihomo 子进程的有效能力、内核配置和网卡状态。
- 本地版依赖 fnOS 提供独立的 `miproxy` 用户、组及 UID/GID，使用 `setpriv` 降权。安装和更新时校验打包内核的 SHA-256，把受保护的内核副本设为 root 所有、包组可执行，再尝试用 `setcap` 添加 `cap_net_admin=ep`。不授予 `CAP_NET_RAW` 或 `CAP_NET_BIND_SERVICE`。未能授权、挂载禁止文件能力或系统缺少驱动时，TUN 可能不可用。不能安全降权时拒绝启动。
- 本地版在应用启动时检查 Linux TUN 字符设备。设备原权限为 0600、0640 或 0660 且无额外 ACL 时，若需要，会使用 `getfacl` 和 `setfacl` 单独为包用户添加读写权限，在 `/run/miproxy-tun.acl` 记录设备身份。应用停止或卸载时检查记录和 ACL，再回收本次授权。设备身份或 ACL 经外部更改时跳过回收，请管理员复核。不会对所有用户开放设备。关闭页面上的 TUN 开关不会停止应用。
- 文件能力授权给可执行文件，关闭 TUN 后该能力仍在。网络管理权限可影响整台 NAS 的路由和防火墙，权限范围超出创建网卡本身。管理服务与内核共用包用户，管理服务可以通过受控接口配置内核。请只使用可信订阅。若完全不需要网络管理能力，优先使用标准版。
- 启用时会验证内核和网卡，失败会尝试回滚。启动时若无法恢复 TUN，程序会尝试关闭 TUN、保存普通代理配置并记录原因。排除问题后需手动重新开启。
- 如果旧版使用 53 等特权端口提供外部 DNS，请检查日志，根据系统的非特权端口范围改用 1053 等高端口，或在「设置 → 高级 DNS 设置」中留空。内部 DNS 与对外监听是独立的。

## 日常使用

1. 启动后，在「订阅」添加可信的 HTTPS 地址、上传文件或粘贴节点。需要持续读取 NAS 上的文件时，使用应用中心的配置向导填写绝对路径。
2. 在「代理节点」选择线路，在「概览」切换规则、全局或直连模式。无订阅时提供 DIRECT 和 REJECT。确认「整组测速」后，内核会经组内节点访问 `www.gstatic.com/generate_204`。可按延迟排序，测速不会替你切换手动策略。可在「连接」按来源、规则、节点搜索，暂停刷新、只看 TUN 流量、断开单条连接或查阅分流规则。远程订阅可立即刷新或每 1、6、12、24 小时自动刷新。
3. 将客户端的 HTTP 或 SOCKS5 代理指向 NAS 的混合端口，默认 7890。在「设置」可更改端口、认证、TUN 和 DNS 监听。留空密码和用户名可保持现有认证，清除认证需要明确确认。
4. Zashboard 与 MetaCubeXD 保留在侧边栏和「设置」的高级面板区。内核 API 和 WebSocket 共用 `/app/miproxy/api/`。网络配置由 MiProxy 统一管理，高级面板支持切换模式和节点，不能直接修改 TUN、监听端口或认证。

## 配置迁移与卸载

- 首次安装复制离线 GEO 数据并使用 `mihomo -t` 校验配置。管理服务和内核分别报告状态。飞牛显示运行中代表管理服务已启动，代理状态以管理页为准。
- 升级时检查旧进程身份，在 `var/before-3.1.1/` 中保存首次升级到本版之前的配置、设置和当前订阅缓存，保留以前版本的备份。兼容 2.7 的 `settings.conf` 和 2.8、2.9 的 `settings.json`。默认升级后启动，可在向导中选择暂不主动启动。
- 优先使用缓存。缓存损坏时尝试重新获取或从上次配置恢复。旧设置不可读且无法安全迁移时，只启动管理页。在「设置」确认新认证后可恢复直连，再导入订阅。请保留升级前的独立备份。
- 配置更新先校验，随后逐个原子替换文件，热重载失败时尝试恢复原文件和内核配置。断电时多个文件之间无法保证同时提交。订阅不能覆盖管理接口、额外监听器、认证、DNS 监听端口或 TUN。
- 卸载默认保留数据，重装优先使用保留的设置。选择删除时会清理托管的设置、备份、订阅缓存、内核缓存、GEO 文件和日志，保留外部订阅源和未知文件。应用包由 fnOS 清理。

## 数据和排障

目录对应飞牛 `/var/apps/miproxy/` 下的链接。配置及缓存可能包含账号和订阅凭据，分享日志前请脱敏。

| 文件 | 用途 |
| --- | --- |
| `etc/settings.json` | 当前设置、订阅列表、地址和启用状态 |
| `var/sources/*.yaml` | 各订阅独立缓存，备份或恢复时请与设置文件一起保留 |
| `var/config.yaml` | 内核运行配置 |
| `var/proxy_providers/subscription.yaml` | 上次成功应用的订阅 |
| `*.bak` | 对应文件最近一次替换前的内容，旧版设置另存为 `settings.conf.bak` |
| `var/run/events.json` | 管理页的事件摘要 |
| `var/manager.log`、`var/info.log` | 管理服务和内核日志 |
| `target/app.sock` | 飞牛网关入口，仅允许受信任本地进程连接 |
| `var/run/core.sock` | 内核私有控制接口，父目录权限 0700 |

如果遇到 403，请检查飞牛管理员身份和反向代理是否保留原始 Host。如果遇到 502，请确认服务状态及网关进程对 `target/app.sock` 的访问权限。套接字默认为 0600，若系统存在 www-data 用户会尝试通过 setfacl 单独为该用户授权。具体网关身份及权限需在 fnOS 真机验证。不要将套接字改成全员可写，网关转发的身份头需要可信来源。端口冲突时，在管理页更换混合端口，或释放原端口后点击「重试启动」。

## 开发和测试

管理程序为静态 Go 可执行文件，运行时无需另装 Go 或 Python。构建使用 Linux、Go 1.25+ 和 [fnpack 1.3.4](https://developer.fnnas.com/docs/cli/fnpack/)。集成测试额外需要 Python 3、空闲的 7890 端口及对应架构的 Linux 环境。

```bash
go vet ./...
go test ./...
tests/local-entry.sh
npm install --prefix /tmp/miproxy-ui --ignore-scripts --no-audit --no-fund jsdom@26.1.0
NODE_PATH=/tmp/miproxy-ui/node_modules node tests/console.cjs
python3 tests/lifecycle.py
scripts/build.sh x86_64
scripts/build.sh arm64
EDITION=tun scripts/build.sh x86_64
EDITION=tun scripts/build.sh arm64
tests/package.sh dist/*3.1.1*.fpk
```

必须使用构建脚本准备架构对应的内核和管理程序。输出在 `dist/`。提供 `FNPACK_KEY` 和 `FNPACK_CERT` 的绝对路径可使用开发者证书签名，缺省生成未签名本地调试包。GitHub Actions 在 PR、main、feature、refactor 和 fix 分支推送以及手动构建时运行测试。四个安装包分开上传，并附 SHA-256。仅 v 开头的版本标签或手动选择才创建草稿发布。

在隔离的 x86_64 Linux 测试机上，可用 Python 3.12+、旧版安装脚本所需的 PyYAML 和可信的历史 FPK 测试覆盖升级。测试会实际运行旧包并短暂监听 7890、9090 和 20597，2.8.0 和 2.9.0 两个参数可按顺序追加。

```bash
python3 tests/upgrade.py dist/miproxy-3.1.1-tun-x86_64.fpk --from-310 /path/to/3.1.0-tun.fpk
python3 tests/upgrade.py dist/miproxy-3.1.1-tun-x86_64.fpk --from-301 /path/to/3.0.1-tun.fpk
python3 tests/upgrade.py dist/miproxy-3.1.1-tun-x86_64.fpk /path/to/2.7.0.fpk /path/to/2.8.0.fpk /path/to/2.9.0.fpk
```

真机验收应覆盖管理员和普通用户访问、HTTPS 和 WebSocket、重启自动恢复、v2.7 升级、保留数据重装、删除数据卸载、TUN 开关及两种 CPU 架构。自动化测试使用临时目录、真实 mihomo 和模拟飞牛环境，在普通用户身份下运行，不执行系统提权、不改变主机路由。需在真机确认 root 文件移交、降权、授权和实际接管流量。

### 本地 TUN 版的权限回归

普通升级测试只验证同一用户下的配置与网关。另有 QEMU 测试在独立 Linux 客体内运行旧版 root 服务，用本地 TUN 包升级，核对实际进程 UID、有效能力、配置备份、网关套接字、启停、网卡流量增量和卸载回收。虚拟机没有外部网卡，不挂载宿主目录。它无法代替飞牛真机及公网分流验证。

在 GitHub Actions 的 Build FPK 中手动运行可勾选虚拟机测试。推送版本标签时自动执行。普通分支构建仅执行常规升级测试。自行测试时，在安装了构建工作流中所列 QEMU、Debian cloud 内核及工具的 Debian 13 x86_64 环境运行以下命令。仅使用可信安装包。不要在 NAS 上直接运行客体 init 脚本。

```bash
tests/tun-vm.sh dist/miproxy-2.9.0-x86_64.fpk dist/miproxy-3.1.1-tun-x86_64.fpk
```

## 更新日志

### v3.1.1（测试版）

- 远程订阅、NAS 文件、上传与粘贴统一支持本地格式转换。自动刷新时可识别服务商切换后的格式。
- 新增转换摘要、跳过项数和诊断日志。生成的 YAML 经内核校验后写入独立缓存，可离线切换。

### v3.1.0（测试版）

- 新增多个独立订阅、概览快捷切换和单独刷新，支持原有单订阅迁移及重启恢复。
- 在管理页中只显示订阅名称、类型、主机名、刷新周期与缓存更新时间。订阅 URL 和文件正文不会随订阅列表返回。

### v3.0.1

- 从 2.9.0 直接更新到本地 TUN 版时，检查旧服务、独立备份设置，按设备权限处理访问，给冷启动预留更多网卡初始化时间。
- 顶部显示开发者和联系方式。增加整组测速、连接操作、分流规则查询及 TUN 流量增量检测。
- 构建工作流覆盖两种架构及两种版本，增加 2.9.0 直升回归测试。同步任务检查内核架构和管理面板资源。

### v3.0.0

- 重做管理界面和图标，新增 TUN 状态与事件日志。管理服务使用普通应用用户，提供标准版和本地 TUN 版。

### v2.9.0

- 统一飞牛网关管理入口，更新配置迁移和内核监管。

### v2.7.0
- ⚡ **TUN 配置全面优化**：`strict-route` 防止 DNS 泄露、`gso` 吞吐性能提升、网卡名固定为 `miproxy`
- 🛡️ **新增升级日志文件**：`upgrade_init.log` / `upgrade_callback.log`，升级过程可独立追踪
- 🔧 **日志模块重构**：分离 mihomo 重启日志（写入 `info.log`）与订阅刷新记录（写入 `refresh_sub.log`），避免日志混杂
- 🐛 修复 mihomo 重启日志与订阅刷新日志混写问题
- 🐛 修复 echo 语句语法错误导致的日志记录失败
- 🐛 修复 `refresh_sub` 中重复定义 `MIHOMO_LOG` 变量问题
- 🔄 自动同步 mihomo / 前端最新二进制文件
- 📖 全面重写 README，突出 TUN 全局代理 + NAS 私有网关核心价值

### v2.6.39
- 🛡️ TUN 配置全面优化：新增 `strict-route` 防 DNS 泄露、`gso` 吞吐优化、网卡命名固定为 `miproxy`
- 🐛 修复订阅节点提取失败问题（heredoc bug）
- 🐛 修复 mihomo 二进制路径错误导致启动失败

### v2.6.38
- ✨ 新增控制面板选择页面，安装时自由选择 Zashboard 或 MetaCubeXD

[查看全部版本](https://github.com/56025192/miproxy-fpk/releases)


---

## 技术栈

- **代理内核**：[mihomo](https://github.com/MetaCubeX/mihomo) by MetaCubeX
- **控制面板**：[Zashboard](https://github.com/Zephyruso/zashboard) / [MetaCubeXD](https://github.com/MetaCubexD/MetaCubeXD)
- **运行环境**：飞牛 fnOS ≥ 1.1.0

---

## Star History

[![Star History Chart](https://api.star-history.com/svg?repos=56025192/miproxy-fpk&type=Date)](https://star-history.com/#56025192/miproxy-fpk&Date)

---

## 许可证

内核及本地订阅解析器来自 [MetaCubeX/mihomo v1.19.35](https://github.com/MetaCubeX/mihomo/tree/v1.19.35)，解析器使用其 [common/convert](https://github.com/MetaCubeX/mihomo/tree/v1.19.35/common/convert) 包。随包提供 [GNU GPL v3 许可证](app/MIHOMO-LICENSE)。

本项目仅供学习交流使用，请遵守当地法律法规。

---

<p align="center">
  <a href="https://github.com/56025192">👤 作者</a> ·
  <a href="https://github.com/56025192/miproxy-fpk/releases">📦 下载</a> ·
  <a href="https://github.com/56025192/miproxy-fpk/issues">🐛 问题反馈</a>
</p>
