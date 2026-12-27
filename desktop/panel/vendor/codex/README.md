# specrune-codex

此包提供 Codex 项目安装器和本地市场插件导出工具。两种方式共用同一套 Goal 技能和 Go 程序。每个项目只启用一套 Hook。安装器不写全局 `~/.codex/config.toml`，在 Codex 的 `/hooks` 中审阅并信任实际使用的处理器。

## 通过 Codex 本地市场使用

已有全局 SpecRune 工作流技能和子代理的环境，可以在本地市场目录导出适用于本机的插件。输出目录必须尚不存在，父目录须已创建。

```sh
npx specrune-codex bundle --out ./plugins/specrune --cli "$(command -v specrune)"
```

导出结果含三个原有会话 Hook、一个 Bash `PreToolUse` 处理器、SpecRune 羽翼图标、Goal 技能及本机可执行文件。市场的 `.agents/plugins/marketplace.json` 应将插件 `specrune` 指向 `./plugins/specrune`。通过 Codex 注册本地市场并安装插件，在新会话中显式调用 `$specrune:specrune-goal`。导出命令不注册市场、不替换现有目录，也不安装共享技能及子代理。以下 `install`、`status` 和 `uninstall` 命令只管理项目安装。市场版通过 Codex 查看和管理。

## 一次安装宿主和 Goal

原有 `specrune-codex` 包同时提供子代理、会话 Hook、工作流技能和 Codex 专用的 [specrune-goal](goal/specrune-goal/SKILL.md)。在项目中执行一次安装即可。再次安装会更新受管文件，也会接管此前单独安装的 Goal 清单。

```sh
npx specrune-codex install --developer 你的名字
npx specrune-codex status --json
npx specrune-codex uninstall --dry-run
```

- `install` 在 macOS 和 Linux 的 arm64、x64 上安装预编译的 Go 程序，写入项目 `.codex/skills/specrune-goal/` 并合入 Bash `PreToolUse`。升级会核验旧清单及文件，移除受管的旧 Python 脚本。其他平台（含 Windows）仍可安装原有宿主组件。运行 Goal 无需安装 Go 或 Python，需要 Git、支持目录锁的本地文件系统和可信的 SpecRune。可用绝对路径 `SPECRUNE_BIN` 固定 CLI。
- `status --json` 返回 `goal.installed`（清单和文件完整）、`goal.hook`（已登记）、`goal.supported`（有本机程序）及 `goal.runtime`（新版为 `go`）。发现文件冲突时检查 `goal.error`。安装不会启动任务。
- `uninstall` 同时移除宿主和受管 Goal，保留用户自定义 Hook。移动项目目录前请先卸载，命令中包含项目的绝对路径。先处理活动记录和本地修改，`--force` 不绕过 Goal 保护。老版本的 `goal install` 与 `goal uninstall` 入口仍可用，常规安装无需再执行。保持宿主原生 `CODEX_THREAD_ID`，不要覆盖项目或会话环境变量。
- 在同一线程确认 Goal 或 Persistent 已激活，核实技能路径，然后显式调用。普通提问不会授权运行。在支持 Persistent 的桌面会话中无需另建 Goal。仅当用户明确授权在本地创建具体任务时，才从规划开始。项目要求的计划批准、评审、提交、归档和外部操作权限分别核对。

> 用 $specrune-goal 推进当前已批准的任务。先核对分支、绑定、验收条件和项目工作流。允许实现和验证，到核验完成为止。不要结束任务、提交、归档或写入外部系统。

### 执行与恢复

取所用技能目录下的 `scripts/specrune-goal` 为 `GUARD`，执行 `"$GUARD" <动作> --ref <完整任务引用>`。程序处理完请求即退出。没有常驻进程或监听端口。状态存在 Git 已忽略的 `.specrune/.runtime/codex-goal/`，每个工作树的受保护操作串行执行。不要把运行记录提交到 Git。

| 动作 | 核查和副作用 |
|---|---|
| `pin` | 记录当前叶子任务、分支、线程、任务目录身份、PRD 和工作流，拒绝重复占用 |
| `status` | 核验相同任务和阶段，已归档时检查实际 Git 记录 |
| `finish` | 在专用的临时 Git 工作树中执行 CLI，重新核验来源、评审和会话后，向已核验目录写回完成状态 |
| `archive` | 要求完成凭证和已提交的任务资料。在临时工作树验证归档，再核对原件、移动目录、清理绑定和缓存，最后只提交任务移动并核对提交树 |
| `recover` | 根据原始任务摘要、完成凭证或 Git 历史恢复可证实的阶段，不重放写入 |
| `release` | 提前结束健康运行的本地保留状态，保留任务及绑定 |

使用有独立基线的工作分支。涉及其他写入者时，整个工作过程也应使用专属工作树。项目自定义 `after_finish`、`after_archive` 命令不能安全重定向到精简工作树，组件会拒绝相应自动操作。仅在允许本地 Git 提交且项目策略允许时归档。在线模式仅使用来源一致的现有缓存，依据项目要求检查时效。不要仅凭缓存存在、测试全绿或归档目录存在判断验收通过。

配置了 `session_auto_commit: false` 的项目会在移动前停止，保留人工提交策略。

若写入期间中断，在恢复前暂停同一工作树内所有提交，包括会话记录的自动提交。先检查 JSON 回执给出的文件、`git status --short`、`git diff --cached` 和归档目录。提交被拒时可能已移动且解绑。不得绕过 Git 钩子、自动清空索引或重新归档。已提交但缺回执时使用 `recover`。证据不全或身份有冲突时保留现场，人工核对。插件不能强制外部进程遵守锁，直接 shell 拦截也不能覆盖嵌套脚本、其他工具或任意系统写入。

### 本地复验

在源码目录运行。构建需要 Go 1.25 或更新版本。测试在一次性仓库中执行任务和 Git 提交，Python 只用于集成测试，后三项需要本机可用的 SpecRune。

```sh
node build-goal.mjs
(cd goal-runtime && go test -race ./...)
node --test
python3 -B test/goal/test_isolation.py
python3 -B test/goal/workflow.py .
TEST_MARKETPLACE=1 python3 -B test/goal/workflow.py .
```

最后两项还需要 Codex CLI 和 Python 3.14。分别经项目安装和临时本地市场安装，核验 Goal 和 Hook，再用本机回环服务提供固定模型响应和计划审批，核对原生 Goal、四个独立子线程、红绿评审、规范更新、会话记录及归档提交。首审与复审各自读取已安装的 `specrune-review/SKILL.md`，逐字比对工具返回的正文，检测宿主截断。真实桌面 Persistent 另行验证。

## 安装

```bash
cd <项目>
npx specrune-codex install --developer 你的名字
```

不带子命令等价 `install`，安装前会打印本次 scope 与目标目录。

项目安装时，缺 `.specrune/workflow.md` 时安装器会先自动调用
`specrune init --dir <项目根> --developer <名字>`，不需要手动初始化。

插件不带 CLI：整台机器共用**一份**全局 `specrune`，安装器把 `hooks.json` 里的
本工具命令改写成它的绝对路径（带引号）。机器上没有时安装器会当场
`npm i -g specrune@<本包版本>` 补上（非交互环境直接报错给手打命令），
也可以先自己装：`npm i -g specrune`。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包负责 Codex 的落点、模板、Goal 组件与 `hooks.json`
键级合并。用户入口是 `npx specrune-codex install`（安装器常驻后是 `specrune-codex install`）。

安装器不进 npm 全局，事后的状态与卸载同样经 npx 取用：`npx specrune-codex status`、
`npx specrune-codex uninstall`。想把安装器常驻时，
`npm i -g specrune-codex && specrune-codex install` 是等价做法，之后可以直接用 `specrune-codex`。整机一个 specrune 都找不到、又不在交互终端里时，安装器打印
`npm i -g specrune` 后以非 0 退出，**不落盘** agents、`hooks.json` 与状态文件——
半装状态比没装更难查。

### 安装模式与五宿主矩阵

同一宿主在同一台机器上只能选一种模式：两处同时启用会每轮重复注入，技能也会在两处同名出现。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**；技能 `--scope` 由 `specrune skills` 单独决定（Codex 的 install 仅支持 project，市场导出另见上文；DSH 技能与插件都只有 global）。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | —（自动纠正为 project） | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

本适配器的 `install` 只支持 project，传 `--scope global` 会被纠正为 project 并打印提示。技能与插件
都在项目内：`.specrune/`、`.agents/skills/`、`.codex/`。

Windows 完整示例（PowerShell）：

```powershell
cd C:\path\to\project
npx specrune-codex install --developer "你的名字"   # 只能 project；缺 .specrune/ 会自动 init
```

跨宿主工作流技能由 CLI 统一安装：`specrune skills install --adapter codex --scope project`；
`specrune skills migrate --scope project` 可把全局技能收拢到当前项目。共享技能也可用 `--scope global` 安装。
项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由
用户显式调用（`agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`）。

安装器写入：

| 内容 | 位置 | 说明 |
|---|---|---|
| `agents/specrune-*.toml` | `<项目>/.codex/agents/` | implement / check / research 子代理 |
| `goal/specrune-goal/` | `<项目>/.codex/skills/specrune-goal/` | Codex 专用技能、Go 程序和文件清单 |
| `hooks.json` | `<项目>/.codex/hooks.json` | 只合并本工具的 hook 组 |

`hooks.json` 是混合所有权文件，安装器只增删本工具的条目。下面列出基础的三个事件，支持 Goal 时额外写入前述 `PreToolUse` 处理器。

```json
{
  "hooks": {
    "SessionStart": [
      { "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 3 }] }
    ],
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 3 }] }
    ],
    "SubagentStart": [
      {
        "matcher": "^specrune_(implement|check|research)$",
        "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 30 }]
      }
    ]
  }
}
```

用户自己的其它事件、分组与顶层键原样保留。同一事件里已经有本工具组且
matcher 与模板一致时只更新命令，不重复追加；升级（路径变化）也只会替换旧
命令。结构不可控或非法 JSON 时不动文件并告警。卸载只摘本工具的条目，组里只剩
我们的条目时删分组，事件数组空了删事件键，`hooks` 空了删 `hooks` 键，并删除
旧版留下的 `.codex/specrune/` 副本目录；顶层 `description` 只在仍是模板原文时删除。

状态写在 `<项目>/.specrune/.state/plugins/codex.json`，记录
`{ protocol, version, files: [{ path, sha256 }] }`。`hooks.json` 不进
`files`。它走键级擦除，不能按整文件哈希删除。Goal 的文件哈希沿用技能目录下的 `.install.json`，由同一次宿主安装管理。

## 命令

```bash
specrune-codex install   [-g | --scope project|global] [--dir <项目根>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-codex uninstall [-g | --scope project|global] [--dir <项目根>] [--dry-run] [--force]
specrune-codex status    [-g | --scope project|global] [--dir <项目根>] [--json]
specrune-codex --version
```

- `--scope` 默认 `project`；`-g` / `--scope global` 会纠正为 `project` 并打印提示（仅限项目安装器）。
- `--dir` 指定项目根；缺省按最近的 `.specrune/` 祖先 → git worktree 根 → 当前目录识别。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的 agents。
- `--tracker*` 只在 project 安装自动初始化 `.specrune/` 时生效，原样透传给 `specrune init`；online 需同时给 `--tracker-type` / `-owner` / `-project`。
- 没有 `upgrade` 子命令：npm 渠道下 `specrune upgrade` 在升完 CLI 后经 npx 重装本安装器；手动升级是带上版本号重跑安装命令（`npx specrune-codex@<版本> install`）。`--version` 打印本包版本。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从旧版 `init --codex` 迁移

旧版 `specrune init --codex` 会写 `<项目>/.codex/`，文件名为下划线形态
（`agents/specrune_implement.toml`）。新版安装器写连字符形态
（`agents/specrune-implement.toml`），两者靠 TOML 内的 `name` 字段区分身份，
两套同时存在会让 Codex 看到重复的子代理定义。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.codex/agents/specrune_*.toml`（下划线形态），并从
`.codex/hooks.json` 移除 `command` 为裸 `specrune codex-hook` 的旧分组（新版写的是
绝对路径 + `codex-hook`，不受影响）；用户自己的
hooks 与其它事件保留。已装新插件的项目（连字符 agents 或状态文件）不要动 hooks
里的新分组。内容已改过的文件先备份再删。

## 开发

```bash
npm test
```

包内 agents 与 `hooks.json` 是 Codex 适配的权威副本；CLI 不再 embed 平台资产。
