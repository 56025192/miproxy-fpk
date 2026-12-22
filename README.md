# MiProxy

<div align="center">

![Logo](https://img.shields.io/badge/MiProxy-mihomo-blue?style=for-the-badge)
[![GitHub Release](https://img.shields.io/github/v/release/56025192/miproxy-fpk?style=for-the-badge)](https://github.com/56025192/miproxy-fpk/releases)
[![Download](https://img.shields.io/github/downloads/56025192/miproxy-fpk/total?style=for-the-badge)](https://github.com/56025192/miproxy-fpk/releases)
[![License](https://img.shields.io/github/license/56025192/miproxy-fpk?style=for-the-badge)](LICENSE)

**飞牛 NAS 上的 mihomo 代理管理应用**

</div>

## v2.8.0 测试版

此分支使用[飞牛统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration/)。安装前请确认系统支持 `gatewayPrefix` 和 `gatewaySocket`。当前尚未在 fnOS 真机上确认最低兼容版本。

**升级提醒**　原来的 `NAS_IP:9090` 和面板密钥登录方式已停用。需要直连该端口的外部客户端请先评估兼容性。建议在能通过局域网管理 NAS 时升级，并先备份应用的 `etc` 和 `var` 目录。

## 安装和使用

1. 按 NAS 架构选择 x86_64 或 ARM64 的 FPK，在飞牛应用中心进行本地安装。未签名包仅供开发调试。
2. 设置局域网代理用户名和密码。两项都留空会允许局域网设备免认证使用这个代理，请勿将代理端口转发到公网。
3. 选择远程 HTTP(S) 地址、本地 YAML 文件，或暂不配置。支持含 `proxies` 或 `proxy-providers` 的单份 Clash YAML，最大 16 MiB。只使用可信来源。
4. 从应用中心启动 MiProxy。用飞牛管理员账号点击桌面图标，在 Zashboard 与 MetaCubeXD 之间选择。也可打开飞牛访问地址下的 `/app/miproxy/`。
5. 将需要使用代理的客户端指向 NAS 的 7890 端口，支持 HTTP 和 SOCKS5。TUN 默认关闭，开启会改变 NAS 本机路由和 DNS 处理方式。其他设备还需正确配置网关和转发。

| 功能 | 位置 |
| --- | --- |
| 管理入口 | `/app/miproxy/`，仅限飞牛管理员 |
| 管理 API 和 WebSocket | `/app/miproxy/api/`，通过同一网关 |
| 代理认证、TUN、订阅 | 飞牛应用中心的 MiProxy 设置 |
| 手动刷新 | 重新保存远程订阅设置 |
| 定时刷新 | 关闭或每 1、6、12、24 小时刷新 |

配置向导中的空密码和空订阅地址会保留原值。要停用认证请选择“清除用户名和密码”，要停用订阅请选择“无订阅”。面板中临时修改的设置可能在下次重载时重置。

## 安装、更新和卸载

- **首次安装**会复制离线 GEO 数据，生成配置并运行 `mihomo -t`。无订阅时提供 DIRECT 和 REJECT。服务由飞牛通过 `cmd/main` 启停。
- **升级**会从 v2.7 的 `etc/settings.conf` 迁移设置，兼容分号连写的端口和刷新间隔。优先读取订阅缓存，切换到新包内的内核及面板。管理端口和密钥不再生效。系统已停止的应用由系统决定是否重新启动。
- **配置与刷新**共用一个生成器和文件锁。候选配置通过校验后逐个原子替换文件。热重载失败会恢复原文件并尝试再次加载。断电时多个文件之间无法保证同时提交。请勿直接修改生成的配置。订阅中的管理接口、认证、额外监听器、DNS 监听端口和 TUN 不会覆盖本地设置。
- **卸载**默认保留设置和数据，重装时已有数据优先于安装向导。选择删除时只清理 MiProxy 管理的设置、备份、订阅缓存、内核缓存、GEO 文件和日志，保留用户外部订阅文件和未知文件。应用包文件由 fnOS 管理。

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

如果遇到 403，请检查飞牛管理员身份和反向代理是否保留原始 Host。如果遇到 502，请确认服务状态及网关进程对 `target/app.sock` 的访问权限。套接字默认权限 0660，root 运行时优先使用 www-data 组。不要将套接字改成全员可写，网关转发的身份头需要可信来源。启动失败时先检查 7890 端口占用和日志。

## 开发和测试

管理程序为静态 Go 可执行文件，运行时无需另装 Go 或 Python。构建使用 Linux、Go 1.25+ 和 [fnpack 1.3.4](https://developer.fnnas.com/docs/cli/fnpack/)。集成测试额外需要 Python 3、空闲的 7890 端口及对应架构的 Linux 环境。

```bash
go vet ./manager
go test ./manager
python3 tests/lifecycle.py
scripts/build.sh x86_64
scripts/build.sh arm64
```

必须使用构建脚本准备架构对应的内核和管理程序。输出在 `dist/`。提供 `FNPACK_KEY` 和 `FNPACK_CERT` 的绝对路径可使用开发者证书签名，缺省生成未签名本地调试包。GitHub Actions 在 PR 和构建时运行测试，标签或手动选择才会创建草稿发布。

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
