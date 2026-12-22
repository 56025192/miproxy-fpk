<div align="center">
  <img src="ICON_256.PNG" width="88" alt="MiProxy">
  <h1>MiProxy 3.1.2 · 标准版</h1>
  飞牛 fnOS 上的 mihomo 管理应用<br>
  开发者 陈先生　·　QQ 56025192　·　<a href="https://gx3.cn">官网 gx3.cn</a>
</div>

MiProxy 为 NAS 和局域网设备提供 HTTP / SOCKS5 代理。通过飞牛管理员账号即可管理订阅、选择节点、查看分流规则和运行日志。内置 Zashboard 和 MetaCubeXD。

[查看 3.0.1 发布说明](https://github.com/56025192/miproxy-fpk/releases/tag/v3.0.1) · [升级注意事项](#升级注意事项) · [数据和排障](#数据和排障)

## 添加和切换订阅

> 当前源码 3.1.2 标准版支持多订阅和本地自动转换。下方已发布的 3.0.1 安装包仅支持单订阅。

1. 打开「订阅 → 添加订阅」，填写名称并输入远程订阅地址，或选择「上传订阅文件」「粘贴节点或订阅内容」。首次添加会自动启用。之后添加默认只保存，勾选「保存后立即切换到这个订阅」即可直接使用。
2. 在「概览 → 快捷管理」选择要使用的订阅，也可以点击订阅列表中的「切换」。同一时间只使用一份配置。切换会同步更换节点、策略组和分流规则，保留代理端口、认证与代理模式。
3. 每个订阅都有独立的 YAML 缓存。切换前会校验缓存，不必重新下载订阅文件。节点可用性和外部 provider 仍取决于网络。只有当前远程订阅会定时刷新，备用订阅也可以手动刷新。校验失败时保留原配置，热重载失败时尝试回滚。
4. 点击「编辑」可改名、修改刷新周期、更换远程地址或上传新快照。留空地址或未选择新文件会沿用原值。要删除正在使用的订阅，请先切换或停用。停用会保留列表，恢复默认直连配置。删除不会改动 NAS 上的源文件，历史备份仍可能含有旧凭据。

### 订阅自动转换

使用「远程订阅」粘贴服务商的 HTTP(S) 订阅地址。每次添加和刷新时，MiProxy 都会在 NAS 上识别内容，无需选择格式或使用第三方转换服务。支持包含 HTTP(S) 地址的 Clash、sing-box 导入链接，以及常见的 `sub://` 编码地址。

| 输入内容 | 导入方式 |
| --- | --- |
| Clash / Mihomo YAML 或 JSON | 保留原有节点、策略组、规则和 provider，管理端口、认证等仍由 MiProxy 控制 |
| 通用订阅 | 识别明文和标准或 URL 安全的 Base64。支持 SS、SSR、VMess、VLESS、Trojan、Hysteria、Hysteria2、TUIC、AnyTLS、SOCKS5 和 HTTP(S) 等常见节点链接 |
| JSON | 支持节点数组、SIP008 以及常见 sing-box 出站节点。仅导入节点，忽略其他客户端的路由和入站设置 |
| Surge / Quantumult X | 支持常见 SS、VMess、Trojan、HTTP(S)、SOCKS5 节点行，完整文件仅读取 `[Proxy]` 或 `[server_local]` |

- 只有节点时会生成 `PROXY` 选择组，默认规则为国内 IP 直连，其余交给该组。在「代理节点」确认当前选择。转换成功代表配置通过内核校验，实际连通性还要通过测速或访问测试确认。
- 单个非 HTTP(S) 节点可直接填入地址栏。多个节点请用「粘贴节点或订阅内容」，每行一个。HTTP(S) 代理节点也用粘贴方式，避免被当作远程订阅下载。上传和粘贴均保存为快照，不会自动刷新。
- 转换后在「订阅」查看格式、节点数和跳过项数，在「诊断与日志」查看转换事件。输入和转换后文件各限 16 MiB，节点列表转换最多 10,000 项。订阅地址和节点包含凭据，请勿公开粘贴到问题反馈中。
- 登录页、过期提示、加密私有格式和部分扩展参数无法自动转换。混合列表会跳过无法识别的项，没有可导入的节点或内核校验失败时保留上次可用配置。遇到不兼容时，可尝试服务商提供的通用或 Clash 订阅。

## 已发布版本 3.0.1 下载

下方为已发布的旧版。当前源码构建的标准包提供多订阅和本地转换，最新构建的下载方式见[开发和测试](#开发和测试)。

| NAS 处理器 | 标准版安装包 |
| --- | --- |
| Intel / AMD（x86_64） | [下载 standard-x86_64.fpk](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/miproxy-3.0.1-standard-x86_64.fpk) |
| 64 位 ARM（aarch64） | [下载 standard-arm64.fpk](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/miproxy-3.0.1-standard-arm64.fpk) |

请使用对应架构的 FPK 文件，在本地核对 [SHA256SUMS](https://github.com/56025192/miproxy-fpk/releases/download/v3.0.1/SHA256SUMS)。GitHub 自动生成的源码压缩包不能直接安装。

## 首次安装

1. 在飞牛「应用中心」选择手动安装，上传与 NAS 架构对应的 FPK。建议设置独立的代理用户名和密码。
2. 启动后用飞牛管理员账号从桌面打开 MiProxy，也可以在飞牛访问地址后加上 `/app/miproxy/`。系统需支持[飞牛统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration/)。
3. 在「订阅」导入可信订阅（3.0.1 需 Clash YAML），在「代理节点」选择线路。局域网客户端使用 NAS 的 IP 地址和混合端口，默认端口为 `7890`。请勿将代理端口直接暴露到公网。

## 升级注意事项

**请先确认当前版本及文件权限。** 本版仅为手动配置 HTTP 或 SOCKS5 的客户端提供代理，不接管 NAS 系统路由。若以前启用过系统级网络接管，请先在原版中关闭，确认网络恢复后再升级。

1. 在飞牛应用中心停止旧版，备份 `/var/apps/miproxy/etc` 和 `/var/apps/miproxy/var` 指向的实际目录。订阅、缓存和备份可能包含密钥。
2. 3.x 标准版可在应用中心上传同架构的 FPK 进行更新。原单订阅可自动导入，已有多订阅配置和缓存继续使用。直接替换二进制会跳过迁移。
3. 2.x 等旧版文件若由 root 持有，普通应用账号可能没有读写权限。本版不执行提权或文件所有权移交。请先确认权限，无法确认时保留旧版和独立备份，勿直接覆盖或开放所有人写入权限。
4. 从飞牛桌面重新打开应用，核对代理端口、认证、订阅和节点。若需对外提供 DNS，请使用有权限的端口，如 1053。进入恢复模式时请保留数据和 `var/before-3.1.2/`，按管理页提示恢复。

## 权限边界

- 安装、升级、管理服务及内核均使用普通应用账号，不申请网络管理权限。管理服务拒绝以 root 身份或持有网络管理能力运行。
- 飞牛统一网关校验管理员身份，内核控制接口通过本机 Unix 套接字访问。局域网代理认证与飞牛管理登录相互独立。
- 高级面板只允许修改受支持的参数。第三方界面可能显示内核的通用选项，修改网络监听、认证及系统路由的请求会被网关拒绝。

## 日常使用

1. 启动后，在「订阅」添加可信的 HTTPS 地址、上传文件或粘贴节点。需要持续读取 NAS 上的文件时，使用应用中心的配置向导填写绝对路径。
2. 在「代理节点」选择线路，在「概览」切换规则、全局或直连模式。无订阅时提供 DIRECT 和 REJECT。确认「整组测速」后，内核会经组内节点访问 `www.gstatic.com/generate_204`。可按延迟排序，测速不会替你切换手动策略。可在「连接」按来源、规则、节点搜索，暂停刷新、断开单条连接或查阅分流规则。远程订阅可立即刷新或每 1、6、12、24 小时自动刷新。
3. 将客户端的 HTTP 或 SOCKS5 代理指向 NAS 的混合端口，默认 7890。在「设置」可更改端口、认证和 DNS 监听。留空密码和用户名可保持现有认证，清除认证需要明确确认。
4. Zashboard 与 MetaCubeXD 保留在侧边栏和「设置」的高级面板区。内核 API 和 WebSocket 共用 `/app/miproxy/api/`。网络配置由 MiProxy 统一管理，高级面板支持切换模式和节点，不能直接修改监听端口或认证。

## 配置迁移与卸载

- 首次安装复制离线 GEO 数据并使用 `mihomo -t` 校验配置。管理服务和内核分别报告状态。飞牛显示运行中代表管理服务已启动，代理状态以管理页为准。
- 升级时检查旧进程身份，在 `var/before-3.1.2/` 中保存首次升级到本版之前的配置、设置和当前订阅缓存，保留以前版本的备份。兼容 2.7 的 `settings.conf` 和 2.8、2.9 的 `settings.json`。默认升级后启动，可在向导中选择暂不主动启动。
- 优先使用缓存。缓存损坏时尝试重新获取或从上次配置恢复。旧设置不可读且无法安全迁移时，只启动管理页。在「设置」确认新认证后可恢复直连，再导入订阅。请保留升级前的独立备份。
- 配置更新先校验，随后逐个原子替换文件，热重载失败时尝试恢复原文件和内核配置。断电时多个文件之间无法保证同时提交。订阅不能覆盖管理接口、额外监听器、认证、DNS 监听端口。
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
npm install --prefix /tmp/miproxy-ui --ignore-scripts --no-audit --no-fund jsdom@26.1.0
NODE_PATH=/tmp/miproxy-ui/node_modules node tests/console.cjs
python3 tests/lifecycle.py
scripts/build.sh x86_64
scripts/build.sh arm64
tests/package.sh dist/*3.1.2-standard-*.fpk
```

必须使用构建脚本准备架构对应的内核和管理程序。输出在 `dist/`。提供 `FNPACK_KEY` 和 `FNPACK_CERT` 的绝对路径可使用开发者证书签名，缺省生成未签名本地调试包。GitHub Actions 在 PR、main、feature、refactor 和 fix 分支推送以及手动构建时运行测试。两个架构的标准包分开上传，并附 SHA-256。仅 v 开头的版本标签或手动选择才创建草稿发布。

可在 [GitHub Actions](https://github.com/56025192/miproxy-fpk/actions/workflows/build-release.yml) 选择 main 分支最近一次成功的构建，下载对应架构的 `miproxy-standard-*` 附件。解压后使用 FPK 和校验文件。

以下升级测试仅在隔离 Linux 环境中运行，需 Python 3.12+、可用的代理端口和可信的历史标准包。

```bash
python3 tests/upgrade.py dist/miproxy-3.1.2-standard-x86_64.fpk --from-301 /path/to/miproxy-3.0.1-standard-x86_64.fpk
python3 tests/upgrade.py dist/miproxy-3.1.2-standard-x86_64.fpk --from-311 /path/to/miproxy-3.1.1-standard-x86_64.fpk
```

## 更新日志

### v3.1.2 标准版

- 仅构建两个架构的标准安装包，移除系统路由接管功能和特权安装步骤。
- 概览展示局域网连接方法与认证状态，诊断页显示网关、内核、订阅及代理认证状态。

### v3.1.1（测试版）

- 远程订阅、NAS 文件、上传与粘贴统一支持本地格式转换。自动刷新时可识别服务商切换后的格式。
- 新增转换摘要、跳过项数和诊断日志。生成的 YAML 经内核校验后写入独立缓存，可离线切换。

### v3.1.0（测试版）

- 新增多个独立订阅、概览快捷切换和单独刷新，支持原有单订阅迁移及重启恢复。
- 在管理页中只显示订阅名称、类型、主机名、刷新周期与缓存更新时间。订阅 URL 和文件正文不会随订阅列表返回。

### v3.0.1 及更早版本

- 新增整组测速、连接管理、分流规则查询、网关认证和升级备份。管理页提供开发者联系方式。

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
