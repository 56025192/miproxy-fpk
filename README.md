# MiProxy

<div align="center">

![Logo](https://img.shields.io/badge/MiProxy-mihomo-blue?style=for-the-badge)
[![GitHub Release](https://img.shields.io/github/v/release/56025192/miproxy-fpk?style=for-the-badge)](https://github.com/56025192/miproxy-fpk/releases)
[![Download](https://img.shields.io/github/downloads/56025192/miproxy-fpk/total?style=for-the-badge)](https://github.com/56025192/miproxy-fpk/releases)
[![License](https://img.shields.io/github/license/56025192/miproxy-fpk?style=for-the-badge)](LICENSE)

**飞牛 NAS 上的 mihomo 代理管理应用**

</div>

## v2.9.0 本地测试版

通过[飞牛统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration/)登录。使用飞牛管理员账号，从桌面打开 MiProxy，或在飞牛访问地址后加上 `/app/miproxy/`。系统需支持 `gatewayPrefix` 和 `gatewaySocket`，最低可用 fnOS 版本尚待真机确认。

**从 2.7.0 或 2.8.0 升级**前，请先备份 `/var/apps/miproxy/etc` 和 `/var/apps/miproxy/var` 指向的实际数据。在局域网内使用应用中心的手动安装功能选择新版 FPK，按更新向导操作。无需先卸载。单独替换可执行文件会跳过迁移。旧的 9090 管理端口和面板密钥已停用，依赖该端口的客户端需要调整。

## 使用

1. 根据 NAS 架构选择 x86_64 或 ARM64 包。首次安装建议填写代理用户名和密码，先关闭 TUN。两项都留空会允许免认证使用局域网代理，请勿把代理端口转发到公网。
2. 启动后，在「订阅」添加可信的 HTTPS 地址或上传 Clash YAML。支持包含 `proxies` 或 `proxy-providers` 的单份 YAML，最大 16 MiB。上传的文件保存为快照。需要持续读取 NAS 上的文件时，使用应用中心的配置向导填写绝对路径。
3. 在「代理节点」选择线路，在「概览」切换规则、全局或直连模式。无订阅时提供 DIRECT 和 REJECT。可在「连接」搜索活动连接。远程订阅可立即刷新或每 1、6、12、24 小时自动刷新。
4. 将客户端的 HTTP 或 SOCKS5 代理指向 NAS 的混合端口，默认 7890。在「设置」可更改端口、认证、TUN 和 DNS 监听。留空密码和用户名可保持现有认证，清除认证需要明确确认。
5. Zashboard 与 MetaCubeXD 保留在「概览」的高级面板区。内核 API 和 WebSocket 共用 `/app/miproxy/api/`。网络配置由 MiProxy 统一管理，高级面板支持切换模式和节点，不能直接修改 TUN、监听端口或认证。

## TUN 权限与安全

这个分支保留 `config/privilege` 中的 `run-as=root`，管理服务和 mihomo 都继承运行身份。即使 TUN 关闭，进程也可能以 root 运行，漏洞会影响整台 NAS。仅在可信环境使用本地测试包，限制代理端口访问范围，只导入可信订阅。

飞牛[官方 FAQ](https://developer.fnnas.com/docs/faq/)明确规定，声明 `run-as=root` 或 Web 服务、后台监听进程长期以 root 运行的应用不能上架。[应用权限说明](https://developer.fnnas.com/docs/core-concepts/privilege/)保留了特权准备任务的 Root 模式，建议长期服务降权。[未签名包](https://developer.fnnas.com/docs/quick-started/app-signing/)仅供本地调试。具体系统能否授予权限需在本机确认。

- 在局域网内打开「设置」，检查是否具备 `CAP_NET_ADMIN` 和可读写的 `/dev/net/tun`。权限或设备不足时开关会提示原因。
- 确保有其他方式访问 NAS，再启用并保存。TUN 会改变本机路由和 DNS。看到「虚拟网卡已启用」表示系统已出现在线的 `miproxy` TUN 接口。还需从 NAS 发起连接并查看连接记录，以确认流量按预期分流。其他设备需另行配置网关和转发。
- 在线启用失败会尝试回滚。如果启动时 TUN 无法使用，程序会尝试关闭 TUN 并保存普通代理配置，首页会显示原因。正常后需手动重新开启。

## 安装、升级与卸载

- 首次安装复制离线 GEO 数据并使用 `mihomo -t` 校验配置。管理服务和内核分别报告状态。飞牛显示运行中代表管理服务已启动，代理状态以管理页为准。
- 升级时检查旧进程身份，在 `var/before-2.9/` 中保留首次升级前的配置、设置和订阅缓存。兼容 2.7 的 `settings.conf` 和 2.8 的 `settings.json`。默认升级后启动，可在向导中选择暂不主动启动。
- 优先使用缓存。缓存损坏时尝试重新获取或从上次配置恢复。旧设置不可读且无法安全迁移时，只启动管理页。在「设置」确认新认证后可恢复直连，再导入订阅。请保留升级前的独立备份。
- 配置更新先校验，随后逐个原子替换文件，热重载失败时尝试恢复原文件和内核配置。断电时多个文件之间无法保证同时提交。订阅不能覆盖管理接口、额外监听器、认证、DNS 监听端口或 TUN。
- 卸载默认保留数据，重装优先使用保留的设置。选择删除时会清理托管的设置、备份、订阅缓存、内核缓存、GEO 文件和日志，保留外部订阅源和未知文件。应用包由 fnOS 清理。

## 数据和排障

目录对应飞牛 `/var/apps/miproxy/` 下的链接。配置及缓存可能包含账号和订阅凭据，分享日志前请脱敏。

| 文件 | 用途 |
| --- | --- |
| `etc/settings.json` | 当前设置 |
| `var/config.yaml` | 内核运行配置 |
| `var/proxy_providers/subscription.yaml` | 上次成功应用的订阅 |
| `*.bak` | 对应文件最近一次替换前的内容，旧版设置另存为 `settings.conf.bak` |
| `var/manager.log`、`var/info.log` | 管理服务和内核日志 |
| `target/app.sock` | 飞牛网关入口，仅允许受信任本地进程连接 |
| `var/run/core.sock` | 内核私有控制接口，父目录权限 0700 |

如果遇到 403，请检查飞牛管理员身份和反向代理是否保留原始 Host。如果遇到 502，请确认服务状态及网关进程对 `target/app.sock` 的访问权限。套接字默认权限 0660，root 运行时优先使用 www-data 组。不要将套接字改成全员可写，网关转发的身份头需要可信来源。端口冲突时，在管理页更换混合端口，或释放原端口后点击「重试启动」。

## 开发和测试

管理程序为静态 Go 可执行文件，运行时无需另装 Go 或 Python。构建使用 Linux、Go 1.25+ 和 [fnpack 1.3.4](https://developer.fnnas.com/docs/cli/fnpack/)。集成测试额外需要 Python 3、空闲的 7890 端口及对应架构的 Linux 环境。

```bash
go vet ./manager
go test ./manager
python3 tests/lifecycle.py
scripts/build.sh x86_64
scripts/build.sh arm64
tests/package.sh dist/*2.9.0*.fpk
```

必须使用构建脚本准备架构对应的内核和管理程序。输出在 `dist/`。提供 `FNPACK_KEY` 和 `FNPACK_CERT` 的绝对路径可使用开发者证书签名，缺省生成未签名本地调试包。GitHub Actions 在 PR 和构建时运行测试，标签或手动选择才会创建草稿发布。

在隔离的 x86_64 Linux 测试机上，可用 Python 3.12+、旧版安装脚本所需的 PyYAML 和可信的历史 FPK 测试覆盖升级。测试会实际运行旧包并短暂监听 7890、9090 和 20597，最后一个 2.8.0 参数可选。

```bash
python3 tests/upgrade.py dist/miproxy-2.9.0-x86_64.fpk /path/to/2.7.0.fpk /path/to/2.8.0.fpk
```

真机验收应覆盖管理员和普通用户访问、HTTPS 和 WebSocket、重启自动恢复、v2.7 升级、保留数据重装、删除数据卸载、TUN 开关及两种 CPU 架构。自动化测试使用临时目录、真实 mihomo 和模拟飞牛环境，未改变主机 TUN 或路由。

## 更新日志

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

本项目仅供学习交流使用，请遵守当地法律法规。

---

<p align="center">
  <a href="https://github.com/56025192">👤 作者</a> ·
  <a href="https://github.com/56025192/miproxy-fpk/releases">📦 下载</a> ·
  <a href="https://github.com/56025192/miproxy-fpk/issues">🐛 问题反馈</a>
</p>
