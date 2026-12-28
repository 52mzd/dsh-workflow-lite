# SpecRune 面板

`vendor/` 的面板部分保留 [SpecRune](https://github.com/SpecRune/SpecRune) 的四个原文件。许可证来自仓库根目录，其余三个文件来自 `plugins/dsh/`，相对路径不变。桌面适配放在 `host.mjs`、`subprocess.mjs`、`installer.mjs` 和 `../src/panel/` 中。

项目和全局宿主安装都自动安装当前用户的共享 Skills。卸载宿主时只读取技能状态，保留已有的全局和项目共享 Skills。旧版请求省略 `skills` 时采用同一规则。宿主安装请求即使指定项目目录，也需要全局写锁和对应的确认提示。

`installer.mjs` 复用面板锁定版本的安装器和适配器，通过 `skillsArgs` 将技能安装目标固定为全局。NSGo 的「更新 Skills」直接调用随应用附带的 SpecRune CLI，可单独补装技能。更新上游时需核对适配器导出、技能步骤和预览结果。

NSGo 在全局安装时允许选择本地或在线来源。原生服务按[资源锁](../../native/internal/hostkit/packages.json)校验所选版本并传入本次请求。状态检查、项目宿主、卸载及单独更新 Skills 均使用随包资源。页面不能指定下载地址和可执行文件。

### Pi 与 OpenCode

带[离线回执包](../../native/BUILD.md#为-pi-与-opencode-准备回执包)的构建使用 `0.18.1-local.18` 安装这两个宿主，并用同一版 CLI 读取工作流回执。这个版本尚未发布。选择在线安装只会取得已发布的 `0.18.0`。仅带旧包的构建继续使用 `0.18.0`，可查看静态任务图并单独使用手动接力。缺件、校验失败或已有其他来源时，请核对原安装，不会自动切换来源或覆盖新版。

NSGo 在宿主行用 `localVersion`、`onlineVersion` 和 `installedVersion` 分别标识本地、在线和已登记的版本。安装预览和确认传入同一 `version`。`receiptKit` 表示已校验随包回执组件，`receiptInstalled` 表示已安装的文件、清单和备用 CLI 与本地回执组件匹配。对本应用管理的旧版 `0.18.1-local.16`，先按原 CLI 路径与旧模板核实清单，再用 `previousReceiptInstalled` 区分安装文件完整或有变动。其他来源及版本不返回此字段。卸载保留共享 Skills，移除受管的宿主专用 Goal。实际加载、客户端信任和当前任务的有效活动需[另行核实](../../native/README.md#在-pi-和-opencode-核对自动跟随)。

### Codex 本地安装

`vendor/codex/` 是单独锁定的 SpecRune Codex 插件快照。版本 `0.14.0-goal.1` 为项目模式和全局插件的 Goal 提供桌面扩展，无需发布到 npm。构建时校验 [文件摘要](specrune-codex.lock.json)，用 Go 在本机编译目标平台的 Goal 程序，沿用与 [App 图标](../icon.svg) 一致的上游 SVG。安装时由应用自带的 Node.js 加载同一份安装器和模板。预览和正式安装使用相同的安装范围、版本和共享技能策略。

NSGo 面板按宿主并发请求 `GET /specrune/hosts?host=codex`，另支持 `opencode` 和 `pi`。加上 `dir` 和 `pscope=1` 同时检查该项目。每行只准备本地资源，检查命令限时 6 秒，整行请求限时 9 秒。返回的 `localVersion` 标识内置适配器，`installedVersion` 取自安装清单，`pluginVersion` 取自已验证的 Codex 原生插件。旧查询参数 `codex=local`、`codex=1` 仍可单独使用。

项目模式使用上游安装器，写入项目的 `.codex/`。全局模式用 Codex CLI 注册 `specrune@specrune`，在 `$CODEX_HOME`（默认 `~/.codex`）管理 `specrune-desktop-marketplace/`、`agents/specrune-*.toml` 和 `specrune-install.json`。仅在市场、源目录和插件缓存都不存在时，单独的 `enabled = false` 可视为已卸载。安装或修复会将旧版受管市场迁移到 `specrune`。安装器不复制旧版 Hook 的信任设置，迁移后请在 Codex 的 `/hooks` 中核对命令。

全局注册前会检查已登记项目。迁移时仅移除受管理的旧版 Hooks。macOS 和 Linux 的 arm64 和 x64 版本包含 `specrune-goal` 及 Bash 的 `PreToolUse`，其他平台保留三个会话 Hooks。升级会同步替换旧月相图标。卸载时随宿主移除受管理的 Goal，保留共享技能。

在 `desktop/` 执行以下命令。

| 命令 | 用途 |
| --- | --- |
| `npm run specrune` | 只读校验随包服务与下方记录，独立于同级仓库。 |
| `npm run specrune -- --check /path/to/SpecRune` | 与指定的服务源码快照比对。缺少文件或内容不同时返回非零退出码。 |
| `npm run specrune -- --sync` | 从同级仓库更新四个文件及下方记录。可在末尾指定其他仓库路径。 |
| `npm run specrune:codex -- --check ../../SpecRune` | 校验独立的 Codex 快照。省略路径时只校验仓库内的文件。 |
| `npm run specrune:codex -- --sync` | 从同级 SpecRune 仓库更新 Codex 源码和摘要。同步后运行 `npm run build:host` 生成本机程序。 |
| `WF_CODEX="$(command -v codex)" node --test panel/codex-plugin.test.mjs` | 在临时用户目录通过 Codex CLI 验证插件安装、修复、升级和卸载。 |
| `node --test panel/host.test.mjs` | 验证面板参数、安装器调用和预览。 |
| `WL_REAL_SPECRUNE=1 node --test panel/skills.integration.mjs` | 在临时用户目录和项目验证四种宿主安装、预览、卸载、共享技能保留和失败恢复。需要 npx 下载适配器，使用本机 SpecRune CLI，可通过 `WF_SPECRUNE` 指定。 |

CI 可直接执行 `node scripts/specrune.mjs --check`，无需安装依赖或下载 SpecRune。面板服务已从新版 SpecRune 的 DSH 插件移出。比对或同步时使用包含 `plugins/dsh/panel/lib/index.js` 的源码版本，当前快照对应下方提交。同步前请确认来源可信。同步后检查差异，运行 `npm run build` 和 `npm test`。记录中的版本来自面板所属插件包。四个文件与来源仓库的 HEAD 完全一致时才记录提交号。

<!-- specrune-lock -->
```json
{
  "version": "0.3.0",
  "commit": "15a8645c8dcc3e75c63647ed30a554cde41fff4c",
  "sha256": {
    "LICENSE": "f4ac6730bab3e5410ba6a78385973fcd8fcf296167b4f9cdf8062500daa7b462",
    "package.json": "3613f65c0025d7ab23e3a17b78c8f6d08b877963ffc2b3c448d7749830ad467d",
    "state-dir.mjs": "46a38441e6f983d62dc0e9445a3c588fd2ec99dba8f150d726c057405b533bcc",
    "panel/lib/index.js": "0c429964561bf05cacce0d47be51c50b64e2f50b183081b107f77d1dac46ce82"
  }
}
```
<!-- /specrune-lock -->
