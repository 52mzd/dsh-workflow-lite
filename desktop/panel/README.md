# SpecRune 面板

`vendor/` 保留 [SpecRune](https://github.com/SpecRune/SpecRune) 的五个原文件。许可证来自仓库根目录，其余四个文件来自 `plugins/dsh/`，相对路径不变。桌面适配放在 `host.mjs`、`subprocess.mjs`、`installer.mjs` 和 `../src/panel/` 中。

项目和全局宿主安装都自动安装当前用户的共享 Skills。卸载宿主时只读取技能状态，保留已有的全局和项目 Skills。旧版请求省略 `skills` 时采用同一规则。宿主安装请求即使指定项目目录，也需要全局写锁和对应的确认提示。

`installer.mjs` 复用面板锁定版本的安装器和适配器，通过 `skillsArgs` 将技能安装目标固定为全局。NSGo 的「更新 Skills」直接调用 SpecRune CLI，可单独补装技能。更新上游时需核对适配器导出、技能步骤和预览结果。

### Codex 全局宿主

上游 `specrune-codex@0.14.0` 会把全局安装转为项目安装。NSGo 在查询时用 `codex=1` 请求额外的用户级状态，增删全局宿主时显式传入 `skills=global` 或 `skills=none`，省略项目目录和项目标记。面板从本机 CLI 确定安装器版本，沿用对应 npm 包的模板、Hooks 定义和文件校验。在上游原生支持全局范围前，使用桌面安装器管理这份配置。

桌面适配器在 `$CODEX_HOME`（默认 `~/.codex`）维护 `specrune-desktop-marketplace/`、`agents/specrune-*.toml` 和 `specrune-install.json`。插件 `specrune@specrune` 仅包含三个 Hooks。通过 Codex CLI 管理个人市场和插件，安装或修复会将旧版受管市场迁移到 `specrune`。安装器不复制旧版 Hook 的信任设置，迁移后请在 Codex 的 `/hooks` 中核对命令。检查返回的 `hookPlugin` 表示旧版全局条目、插件完整、需要修复或未安装，实际是否允许执行以 Codex 为准。

迁移前备份用户配置，先卸载各项目的副本。全局安装和预览会检查已登记项目。适配器通过安装清单核对旧版 `hooks.json`，只移除可识别的 SpecRune 条目，再注册插件。已有全局宿主时仍允许卸载项目副本。部署面板时必须一并分发 `installer.mjs`、`codex-host.mjs` 和 `codex-plugin.mjs`。

在 `desktop/` 执行以下命令。

| 命令 | 用途 |
| --- | --- |
| `npm run specrune` | 只读校验下方记录。若存在同级仓库 `../../SpecRune`，同时逐项比对。 |
| `npm run specrune -- --check /path/to/SpecRune` | 与指定仓库比对。找不到文件或内容不同会返回非零退出码。 |
| `npm run specrune -- --sync` | 从同级仓库更新五个文件及下方记录。可在末尾指定其他仓库路径。 |
| `WF_CODEX="$(command -v codex)" node --test panel/codex-plugin.test.mjs` | 在临时用户目录通过 Codex CLI 验证插件安装、修复、升级和卸载。 |
| `node --test panel/host.test.mjs` | 验证面板参数、安装器调用和预览。 |
| `WL_REAL_SPECRUNE=1 node --test panel/skills.integration.mjs` | 在临时用户目录和项目验证四种宿主安装、预览、卸载、共享技能保留和失败恢复。需要 npx 下载适配器，使用本机 SpecRune CLI，可通过 `WF_SPECRUNE` 指定。 |

CI 可直接执行 `node scripts/specrune.mjs --check`，无需安装依赖或下载 SpecRune。同步前请确认来源可信。同步后检查差异，运行 `npm run build` 和 `npm test`。记录中的版本来自面板所属插件包。五个文件与来源仓库的 HEAD 完全一致时才记录提交号。

<!-- specrune-lock -->
```json
{
  "version": "0.3.0",
  "commit": "15a8645c8dcc3e75c63647ed30a554cde41fff4c",
  "sha256": {
    "LICENSE": "f4ac6730bab3e5410ba6a78385973fcd8fcf296167b4f9cdf8062500daa7b462",
    "package.json": "3613f65c0025d7ab23e3a17b78c8f6d08b877963ffc2b3c448d7749830ad467d",
    "state-dir.mjs": "46a38441e6f983d62dc0e9445a3c588fd2ec99dba8f150d726c057405b533bcc",
    "panel/lib/client.js": "767f08fce031b529f3a421122ee9dc1a7a2a493309e70e57b02a4a68f2db844b",
    "panel/lib/index.js": "0c429964561bf05cacce0d47be51c50b64e2f50b183081b107f77d1dac46ce82"
  }
}
```
<!-- /specrune-lock -->
