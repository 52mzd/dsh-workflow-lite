---
status: VERIFIED
sources:
  - path: .specrune/spec/backend/index.md
    lines: 84-104
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 75-81
  - path: native/internal/hostkit/packages.json
    lines: 2-43
  - path: desktop/scripts/go-hosts.mjs
    lines: 18-108
  - path: desktop/scripts/go-hosts-prepare.mjs
    lines: 35-103
  - path: native/internal/hostkit/receipts.go
    lines: 11-103
  - path: native/internal/hostkit/kit.go
    lines: 24-294
  - path: native/internal/hostkit/extract.go
    lines: 20-165
  - path: native/internal/hostkit/dsh.go
    lines: 50-113
  - path: native/internal/hostkit/receipts_test.go
    lines: 53-121
  - path: native/internal/panel/hosts.go
    lines: 14-56
  - path: native/internal/panel/routing.go
    lines: 50-158
  - path: native/internal/panel/hosts_integration_test.go
    lines: 357-465
  - path: desktop/panel/README.md
    lines: 5-25
  - path: desktop/panel/subprocess.mjs
    lines: 243-276
  - path: desktop/panel/subprocess.mjs
    lines: 490-583
  - path: desktop/panel/installer.mjs
    lines: 25-157
  - path: desktop/panel/host-ownership.mjs
    lines: 45-110
  - path: desktop/panel/host-ownership.mjs
    lines: 218-254
  - path: native/BUILD.md
    lines: 19-33
  - path: native/BUILD.md
    lines: 146-154
  - path: SpecRune-goal-delivery-contract-local.18.zip
  - path: ../SpecRune/.worktrees/pr-goal-workflow/npm/stage.test.mjs
    lines: 373-431
  - path: ../SpecRune/.worktrees/pr-goal-workflow/plugins/dsh/package.json
    lines: 13-38
revision: 033cf34e6ebb4878cf757ac2aea9009c258bb2b7
---

# 桌面版的 local.18 交付边界

**只改 local.16 版本号不够。** 原锁对应的八个包在 local.18 全部改变了 SHA-512。即使更新这八项，现有打包清单仍缺 Codex、DSH 的共享入口及 DSH 依赖的主包。另有已装 local.16 的兼容问题。

## 交付包

只读核对 ZIP 的 `SHA256SUMS` 全部 59 项通过，其中第 17–27 行是 11 个归档。ZIP 的 SHA-256 为 `8323b3e1e9d163d23a0d4638fe907c82c9fe0b025255194e0635168713300b3a`。包内 `README.md:3,75-87,107` 标注源码 `f495d2f2ac90`，每平台离线示例用主包、一个平台包和四个插件。Windows 沿用手动流程。当前上游工作树 `ba56195631e4` 的 DSH 声明已到 `^0.4.0-rc.1`，交付包仍为 `^0.3.0-rc.3`。

四个插件均要求 Node ≥20，入口是 `bin/specrune-<宿主>-goal.mjs`。Pi、OpenCode、Codex 各含 `lib/goal-{runner,work,control,review,plan}.mjs`，与主包逐文件摘要一致。DSH 包名为 `specrune-dsh-host`，没有 `lib/`，精确依赖 `specrune@0.18.1-local.18`。平台包仅提供原生程序、清单与许可证。见各 TGZ 的 `package/package.json`，尤其 DSH 第 13–16、36–38、61–63 行，以及上游 `npm/stage.test.mjs:373-431`。

## 构建与信任

- `go-hosts.mjs:39-74` 优先取 `WL_SPECRUNE_RECEIPT_PACKAGES` 指定的归档目录，否则取 `native/.nsgo/hosts/<回执版本>/`。仅默认目录不存在才跳过。仅选 Pi、OpenCode 和目标平台三个原名 TGZ，检查普通文件、8 MiB 上限、锁定的 SHA-512，再写 `panel/hostkit/receipts/<包名>.tgz` 与 `receipt-version`。基础版 0.18.0 仍单独打包。自行重建按锁中提交取源码，插件仅选 Pi 和 OpenCode（`go-hosts-prepare.mjs:38-52,79-103`）。
- `receipts.go:15-51,67-102` 仅在本地请求 Pi 或 OpenCode 时选择回执安装器。标记和目录均缺失时安装走基础版，回执读取不可用。部分缺失、版本或摘要不符会失败。读取器先验证两个插件归档，再准备平台 CLI，不安装插件，不查 PATH 或网络。
- `kit.go:92-109,171-209,277-293` 与 `extract.go:20-165` 按应用内锁重验归档。程序保存在应用数据 `hosts/<版本>-<平台>/<包名>/`。只解普通文件，单包 20 MiB、512 文件以内，临时目录原子改名。已有缓存按归档生成的清单重验文件类型、大小、执行位与 SHA-256。Codex 桌面原生 Goal 另锁 `0.14.0-goal.1`，两套 DSH 桥均去掉 `bin`（`desktop/panel/README.md:17-25`、`dsh.go:70-75,105-113`）。

## 状态、安装与迁移

- `GET /specrune/hosts?host=…` 用本地资源，可准备缓存，调用安装器 `status --json`。本地、在线、已装版本分别来自资源、发布锁与安装清单。Pi 和 OpenCode 的 `receiptKit` 表示随包组件已校验，`receiptInstalled` 还要求版本、CLI、文件登记和内容匹配。插件实际按 `SPECRUNE_BIN`、PATH、备用 CLI 的顺序解析。全局注入路径，项目只存于本机 `.specrune/.state/plugins/`。加载、信任、当前绑定及有效心跳另验（`subprocess.mjs:490-540`、`native/BUILD.md:148-152`）。
- `POST /specrune/host` 仅全局安装可显式选在线，Pi 和 OpenCode 在线只取 0.18.0。传入的版本须与当次资源一致。预览不授权写入，正式安装前再跑预览。项目及全局安装均装全局共享技能，卸载保留共享技能。私有请求提供绝对路径，不从项目或 npx 解析（`routing.go:82-158`、`hosts.go:16-47`、`installer.mjs:118-157`）。
- **按代码推断，未运行迁移。** `host-ownership.mjs:45-68,218-252` 对已装 Pi 和 OpenCode 只接受当前适配器或 `published` 指向的 0.18.0 及对应 CLI。直接切换到 local.18 后，已有 local.16 清单会在状态、安装和卸载加载时触发其他来源错误。旧发布版还会排除 Goal 模板，不能直接套用到 local.16。现有 `TestDesktopReceiptUpgrade`（`hosts_integration_test.go:357-465`）覆盖 0.18.0 升当前回执版、拒绝降级及资源变更，未覆盖两个本地版之间升级。
