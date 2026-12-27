// SpecRune 工作区 —— 客户端半侧（浏览器 bundle，手写契约，零构建工具）。
window.__ModuleLoader__.load({
  id: "specrune-dsh-host",
  factory: (require) => {
    var module = { exports: {} };
    var exports = module.exports;
    Object.defineProperty(exports, Symbol.toStringTag, { value: "Module" });

    // require 只能在 factory 体内。
    const React = require("react");
    const h = React.createElement;
    const { useState, useEffect, useCallback, useRef, Fragment } = React;
    // 按钮不放正文里，全部上移到 pageHeading 右侧动作区，并且直接用官方
    // ui-primitives 的 Button / Pill / Modal / SegmentedControl / Input / Icon——
    // 与官方面板同一批原子组件，主题令牌（--dsw-alias-*）天然一致。
    const P = require("@deepseek-ai/dsh-client-ui-primitives");
    const {
      Button, Pill, Modal, SegmentedControl, Input, Menu, StateDot, MarkdownText,
      IconPlusOutlineRegular, IconChevronRightOutlineRegular,
      IconChevronLeftOutlineRegular,
      // 卡片/卡头/工作流栏用到的图标。漏一个就是
      // 整个面板白屏（React 渲染期 ReferenceError 被 slot 边界吞掉）。
      IconBranchOutlineRegular, IconArchiveOutlineRegular,
      IconFolderOpenOutlineRegular, IconWorkspaceTreeOutlineRegular,
      IconChecklistOutlineRegular,
      IconCodeOutlineRegular,
      // 悬停提示用官方 Tooltip（原生 title 是系统气泡，不是 app 里那种小黑框，
      // 和旁边归档/置顶按钮不一致）。
      Tooltip,
    } = P;

    // 任务产物标签与 Markdown chrome（模块级常量：MarkdownText 的 labels
    // 要求引用稳定，换新对象会丢弃它的增量渲染缓存）。
    // research.md 与四件套同权限同截断口径，宿主侧
    // DOC_FILES 同步加键；缺文件时 docs[key] 不存在，标签自动不出现。
    // review.md 是评审台账，与五件套同权限同截断口径。
    const DOC_ORDER = ["prd", "design", "implement", "record", "research", "review"];
    const DOC_LABEL = { prd: "PRD", design: "设计", implement: "实施", record: "记录", research: "调研", review: "审查" };
    const MD_LABELS = { code: { copyLabel: "复制", copiedLabel: "已复制" }, footnotes: "脚注" };

    const PANEL_ID = "specrune-dsh-host";
    // 稳定的空集合：用作「该 repo 还没动过折叠」的默认值，避免每次渲染新建。
    const EMPTY_SET = new Set();
    const join = (a, b) => (a ? a.replace(/\/$/, "") + "/" + b : b);

    // 接入平台：DSH 适配是机器级（中立目录已装），
    // 纯展示不可取消；其余四平台可勾选，勾了在 init 后由宿主半侧跑各安装器
    // 的项目级形态（specrune-<host> install --scope project）。
    const PLATFORMS = [
      { key: "dsh", label: "DSH", fixed: true, hint: "当前宿主，适配为机器级安装（已就绪）" },
      // 平台区：上游 init 无平台旗标，但 pi/opencode/claude
      // 支持项目模式（安装器 --scope project）——向导勾选即项目级装配；
      // 全局已装的会被后端互斥闸拒绝（两处并存重复加载）。全局装配的入口
      // 在宿主适配区，不在这里。
      { key: "pi", label: "Pi", hint: "项目级装配 .pi/（全局装配请去「宿主适配」区）" },
      { key: "opencode", label: "OpenCode", hint: "项目级装配 .opencode/（全局装配请去「宿主适配」区）" },
      { key: "claude", label: "Claude Code", hint: "项目级装配 .claude/（全局装配请去「宿主适配」区）" },
      { key: "codex", label: "Codex", hint: "仅项目级：勾选后向导会在 init 完成后安装 .codex/ 适配" },
    ];

    // 项目卡「平台接入」区：显示该项目当前注册了哪些平台，并就地装/卸项目级
    // 适配。口径与宿主半侧的 projects.platforms 一致（目录存在 = 已接入）；
    // dsh 是机器级适配（归 DSH 插件管理器），只展示、不给增删，与向导的
    // fixed 同口径。
    const PROJECT_PLATFORMS = [
      { key: "pi", label: "Pi" },
      { key: "opencode", label: "OpenCode" },
      { key: "claude", label: "Claude Code" },
      { key: "codex", label: "Codex" },
      { key: "dsh", label: "DSH", fixed: true },
    ];

    // ── 数据面（全部同源路由，宿主半侧调 specrune CLI / git）──
    const api = {
      async get(path) { return (await fetch(path)).json(); },
      post: (path) => fetch(path, { method: "POST" }).then((r) => r.json()),
      tasks: (repo) => api.get(`/specrune/tasks?repo=${encodeURIComponent(repo)}`),
      task: (repo, taskRef) => api.get(`/specrune/task?repo=${encodeURIComponent(repo)}&ref=${encodeURIComponent(taskRef)}`),
      spec: (repo, path) => api.get(`/specrune/spec?repo=${encodeURIComponent(repo)}&path=${encodeURIComponent(path)}`),
      open: (repo, path) => api.get(`/specrune/open?repo=${encodeURIComponent(repo)}&path=${encodeURIComponent(path)}`),
      projects: () => api.get(`/specrune/projects`),
      // 会话 → 任务指针：注入插件每轮写盘，这里按 sessionId 精确查。
      sessionTask: (repo, sessionId) => api.get(`/specrune/session-task?repo=${encodeURIComponent(repo)}&session=${encodeURIComponent(sessionId)}`),
      inspect: (dir) => api.get(`/specrune/project/inspect?dir=${encodeURIComponent(dir)}`),
      initProject: (dir, developer, platforms) => api.post(`/specrune/project/init?dir=${encodeURIComponent(dir)}&developer=${encodeURIComponent(developer)}${platforms ? `&platforms=${encodeURIComponent(platforms)}` : ""}`),
      importCommit: (dir) => api.post(`/specrune/project/import?dir=${encodeURIComponent(dir)}&step=commit`),
      gitinit: (dir) => api.post(`/specrune/project/gitinit?dir=${encodeURIComponent(dir)}`),
      cloneProject: (url_, parent) => api.post(`/specrune/project/clone?url=${encodeURIComponent(url_)}&parent=${encodeURIComponent(parent)}`),
      createProject: (parent, name, origin) => api.post(`/specrune/project/create?parent=${encodeURIComponent(parent)}&name=${encodeURIComponent(name)}${origin ? `&origin=${encodeURIComponent(origin)}` : ""}`),
      register: (dir) => api.post(`/specrune/project/register?dir=${encodeURIComponent(dir)}`),
      remove: (dir) => api.post(`/specrune/project/remove?dir=${encodeURIComponent(dir)}`),
      // 宿主管理：装宿主与升项目是两件事。状态一次取全，
      // 动作后宿主半侧会回新状态，前端不自己猜。
      hosts: (dir) => api.get(`/specrune/hosts${dir ? `?dir=${encodeURIComponent(dir)}` : ""}`),
      host: (host, verb, opts) => api.post(`/specrune/host?host=${encodeURIComponent(host)}&verb=${verb}`
        + `${opts?.dir ? `&dir=${encodeURIComponent(opts.dir)}` : ""}${opts?.dry ? "&dry=1" : ""}${opts?.force ? "&force=1" : ""}${opts?.pscope ? "&pscope=1" : ""}`),
      wtList: (repo) => api.get(`/specrune/worktrees?repo=${encodeURIComponent(repo)}`),
      wtRefs: (repo) => api.get(`/specrune/refs?repo=${encodeURIComponent(repo)}`),
      wtCreate: (repo, branch, base) => api.post(`/specrune/worktrees?repo=${encodeURIComponent(repo)}&branch=${encodeURIComponent(branch)}${base ? `&base=${encodeURIComponent(base)}` : ""}`),
      wtCheckout: (repo, branch) => api.post(`/specrune/worktrees/checkout?repo=${encodeURIComponent(repo)}&branch=${encodeURIComponent(branch)}`),
      wtMerge: (repo, path) => api.post(`/specrune/worktrees/merge?repo=${encodeURIComponent(repo)}&path=${encodeURIComponent(path)}`),
      wtDelete: (repo, path) => api.post(`/specrune/worktrees/delete?repo=${encodeURIComponent(repo)}&path=${encodeURIComponent(path)}`),
      wtSetBase: (repo, branch, base) => api.post(`/specrune/worktrees/base?repo=${encodeURIComponent(repo)}&branch=${encodeURIComponent(branch)}&base=${encodeURIComponent(base)}`),
      // 版本升级：真检走 dry-run（文件内容 vs 当前 CLI 模板，不经
      // .version 标记——标记滞后会产生幽灵提示）；迁移由新版 update 默认执行。
      updateCheck: (repo) => api.get(`/specrune/project/update-check?repo=${encodeURIComponent(repo)}`),
      runUpdate: (repo) => api.post(`/specrune/project/update?repo=${encodeURIComponent(repo)}`),
    };

    // 路径等值判定（任务 worktreePath ↔ worktree 行 path）：仅剥尾斜杠——
    // 两侧都来自宿主半侧的绝对路径，不做 canonicalize（浏览器侧没有 fs）。
    const samePath = (a, b) =>
      String(a || "").replace(/\/+$/, "") === String(b || "").replace(/\/+$/, "");

    // ── 样式：一次性注入，随插件卸载回收（模块系统按 data-plugin 认领）──
    //
    // 排版纪律（apple-design）：大标题 -0.015em / 500 weight，正文 0 tracking，
    // 小标签 +0.01em / 550 weight——层级靠 weight 与 tracking 的组合，不靠字号硬拉。
    // 动效纪律：按压反馈即时（:active 立刻 scale .98 + 100ms ease-out），
    // 折叠转轴 .2s；reduced-motion 全量降级。材料纪律：页面本体不叠毛玻璃，
    // 弹层材料由官方 Modal 提供（自带 backdropBlur），不叠层。
    // 样式版本戳：改样式后如果页面还是旧的，先在 DevTools 里查
    // document.getElementById('specrune-panel-style').dataset.rev——对不上就说明
    // 浏览器/宿主缓存了旧 bundle，而不是样式没生效。
    // bump 判据：**只改下面 STYLE 模板字符串里的内容才 bump**。
    // 只改 JSX、只改注释、只改组件逻辑都不算——空 bump 会给缓存发假信号，
    // 将来真出缓存问题时 rev 变化就不再能证明样式真的变了。
    // 提交前用 `git diff` 看一眼 STYLE 段有没有变。
    const STYLE_REV = "2026-12-20.1";
    const STYLE_ID = "specrune-panel-style";
    if (typeof document !== "undefined" && !document.getElementById(STYLE_ID)) {
      const st = document.createElement("style");
      st.id = STYLE_ID;
      st.setAttribute("data-plugin", PANEL_ID);
      st.dataset.rev = STYLE_REV;
      st.textContent = `
.sp-page{width:100%;min-width:0;height:100%;min-height:0;color:var(--dsw-alias-label-primary,#e8e8ea);background:var(--dsw-alias-bg-base,transparent);font-size:14px;line-height:1.6;display:flex;overflow:hidden;container-type:inline-size}
.sp-pageScroll{flex:1;min-height:0;overflow:auto;scrollbar-gutter:stable;--dsh-scrollbar-width:9px;--dsh-scrollbar-thumb-border:2px}
/* 1080：卡片内两栏（左 320 + 分隔线 + 右栏）在 960 下右栏只剩 580，任务标题
   常被截断；卡片化后放宽一档，窄于 720 由容器查询把两栏改上下。 */
/* 内容列自适应（10-19 用户反馈：卡片大小锁死、窗口变大不跟着变）：
   不设 max-width，宽度随主区走，只保留左右呼吸边距。卡片是「一屏一列」的
   容器；文档卡片（.sp-docBody）同样铺满，宽度跟着窗口走。 */
.sp-pageContent{width:100%;margin:0;padding:0 clamp(16px,2.2vw,40px) 48px;box-sizing:border-box}
.sp-pageHeading{display:flex;justify-content:space-between;align-items:center;gap:16px;margin-bottom:20px;padding-top:calc(28px + var(--dsh-frame-top-clearance,0px))}
.sp-pageHeading h1{flex:1;min-width:0;margin:0;font-size:20px;font-weight:500;line-height:28px;letter-spacing:-.015em;display:flex;align-items:center;gap:10px}
.sp-actions{flex:none;display:flex;align-items:center;gap:8px}
.sp-group+.sp-group{margin-top:4px}
.sp-ghead{display:flex;align-items:center;gap:7px;height:32px;padding:0 8px;border-radius:var(--dsw-radius-sm,7px);cursor:pointer;color:var(--dsw-alias-label-secondary,#a0a0a6);font-weight:600;font-size:12.5px;letter-spacing:.01em;transition:background .15s var(--ds-ease-in-out,ease-out),color .15s}
.sp-ghead:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08));color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-ghead:active{transform:scale(.995)}
.sp-ghead.on{color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-chevron{flex:none;display:inline-flex;color:var(--dsw-alias-label-tertiary,#78787f);transition:transform .2s var(--ds-ease-in-out,ease-out)}
.sp-ghead[data-open] .sp-chevron{transform:rotate(90deg)}
.sp-gtitle{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-gcount{font-size:11px;font-weight:500;color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-rows{margin:1px 0 6px 7px;padding-left:8px;border-left:.5px solid var(--dsw-alias-border-l4,rgba(255,255,255,.12))}
.sp-row{display:flex;align-items:center;gap:8px;height:30px;padding:0 8px;border-radius:var(--dsw-radius-sm,7px);cursor:pointer;transition:background .15s var(--ds-ease-in-out,ease-out)}
.sp-row:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08))}
.sp-row:active{background:var(--dsw-alias-interactive-bg-active,rgba(255,255,255,.14));transform:scale(.995)}
.sp-dot{flex:none;width:6px;height:6px;border-radius:50%;background:var(--dsw-alias-label-tertiary,#78787f)}
.sp-dot.in_progress{background:var(--dsw-alias-state-business-primary,#0a84ff)}
.sp-dot.completed{background:var(--dsw-alias-state-success-primary,#30d158)}
.sp-dot.canceled{background:var(--dsw-alias-state-error-secondary,#c05050)}
/* 状态文字（10-22）：紧跟色点，颜色跟点走——文字命名状态、点给扫读信号。
   已完成/已取消用次级灰：收尾态不值得和进行中抢注意力。 */
.sp-stlabel{flex:none;font-size:10.5px;font-weight:500;letter-spacing:.01em;white-space:nowrap}
.sp-stlabel.planning{color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-stlabel.in_progress{color:var(--dsw-alias-state-business-primary,#0a84ff)}
.sp-stlabel.completed,.sp-stlabel.canceled{color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-rtitle{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-rmeta{flex:none;font-size:11px;color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-ghead:focus-visible,.sp-row:focus-visible,.sp-link:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-1px}
.sp-empty{padding:72px 24px;display:flex;flex-direction:column;align-items:center;gap:10px;color:var(--dsw-alias-label-tertiary,#78787f);text-align:center;font-size:13px}
.sp-empty svg{color:var(--dsw-alias-label-caption,#5a5a60);margin-bottom:2px}
.sp-back{display:inline-flex;align-items:center;gap:5px;margin:4px 0 0 -8px;color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-back:hover{color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-dtitle{font-size:20px;font-weight:600;letter-spacing:-.015em;line-height:28px;margin:10px 0 2px}
.sp-dsub{font-size:12px;color:var(--dsw-alias-label-tertiary,#78787f);margin-bottom:14px}
.sp-kv{display:grid;grid-template-columns:92px 1fr;row-gap:7px;font-size:13px;margin:14px 0}
.sp-k{color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-pilltag{display:inline-block;padding:1px 9px;border-radius:99px;font-size:11.5px;font-weight:550;background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.09))}
.sp-pilltag.in_progress{color:var(--dsw-alias-state-business-primary,#0a84ff)}
.sp-pilltag.planning{color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-pilltag.completed{color:var(--dsw-alias-state-success-primary,#30d158)}
.sp-pilltag.canceled{color:var(--dsw-alias-state-error-primary,#ff6b6b)}
.sp-link{color:var(--dsw-alias-link,#0a84ff);cursor:pointer;background:none;border:none;padding:0;font:inherit;text-align:left}
.sp-link:hover{text-decoration:underline}
.sp-wt{font-family:ui-monospace,Menlo,monospace;font-size:12px;word-break:break-all}
.sp-segwrap{margin:2px 0 16px}
.sp-field{margin:0 0 14px}
.sp-flabel{font-size:11.5px;font-weight:600;color:var(--dsw-alias-label-tertiary,#78787f);margin-bottom:7px;letter-spacing:.01em}
.sp-frow{display:flex;gap:8px;align-items:center}
/* 输入框统一铺满：官方 Input 默认不定宽，纯文本字段会比带浏览按钮的短一截 */
.sp-pageHeading{-webkit-app-region:drag}
.sp-actions{-webkit-app-region:no-drag}
.sp-modalbody .sp-field input{width:100%!important;box-sizing:border-box;min-height:28px}
/* 次级按钮液态玻璃（macOS 26 质感）：半透明底 + 背景模糊 + 顶部高光边缘 + 按压缩放。
   主按钮（primary）保持官方实色，层级不动——玻璃只给浮动层级的次级动作。
   ⚠ 耦合：.sp-modalfoot button:not(.sp-keep) 把弹层里**所有**按钮都玻璃化，
   而 primary 的前景是反色（浅色白字/深色黑字）——一旦被玻璃化就变成「白字 +
   7% 透明底」，两种主题下都读不出来（10-21 用户实测「创建」按钮看不清）。
   所以**每个 primary 按钮都必须带 className:"sp-keep"** 才能豁免；新增时漏了
   就是同一个 bug 复发。 */
.sp-gitinit{margin-left:8px}
.sp-browse,.sp-gitinit,.sp-modalfoot button:not(.sp-keep){
  background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 7%,transparent)!important;
  backdrop-filter:blur(14px) saturate(170%);-webkit-backdrop-filter:blur(14px) saturate(170%);
  border:.5px solid color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 22%,transparent)!important;
  box-shadow:inset 0 .5px 0 color-mix(in srgb,#fff 28%,transparent),0 1px 3px rgba(0,0,0,.08);
  transition:transform .12s ease-out,background-color .12s ease-out,border-color .12s ease-out;
}
.sp-browse:hover,.sp-gitinit:hover,.sp-modalfoot button:not(.sp-keep):hover{
  background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 13%,transparent)!important;
}
.sp-browse:active,.sp-gitinit:active,.sp-modalfoot button:not(.sp-keep):active{
  transform:scale(.96);
  background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 18%,transparent)!important;
}
@media (prefers-reduced-transparency:reduce){
  .sp-browse,.sp-gitinit,.sp-modalfoot button:not(.sp-keep){backdrop-filter:none;-webkit-backdrop-filter:none;background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 10%,transparent)!important}
}
.sp-badge+.sp-gitinit{vertical-align:middle}
/* ── 按钮尺寸档位（10-20/10-21 用户裁决，多轮微调后落定）─────────────
   官方 sm=28px、md=36px，面板里混用会大小不一。这里按用途分三档，每档用
   独立类名而不是靠选择器链——链式 :not() 特异性会互相打架（实测：类型
   下拉曾被 26px 规则压住，因为 :not() 链把特异性抬到了 (0,3,0)）。 */
/* 弹窗页脚主/次按钮：32px */
.sp-modalfoot button,.sp-keep{
  height:32px!important;min-height:32px!important;max-height:32px!important;
  padding:0 12px!important;border-radius:var(--dsw-radius-md)!important;
  font-size:13px!important;line-height:20px!important;
  box-sizing:border-box!important;display:inline-flex!important;
  align-items:center!important;justify-content:center!important;gap:5px!important}
/* 表单里与输入框同排的按钮（浏览…）：32px，与 Input 的 wrap 等高。
   字号与内距跟页脚按钮一致（13px / 12px）——只对高度不统一字号，两者
   并排看还是会觉得一个大一个小。 */
.sp-fieldBrowse{height:32px!important;min-height:32px!important;max-height:32px!important;
  padding:0 12px!important;font-size:13px!important;line-height:20px!important;
  border-radius:var(--dsw-radius-md)!important;box-sizing:border-box!important;
  display:inline-flex!important;align-items:center!important;justify-content:center!important;
  flex:none!important}
/* 新建分支弹窗的两个输入框（类型下拉 / 名称框）：36px */
.sp-wtcName button,.sp-wtcBase{
  height:36px!important;min-height:36px!important;max-height:36px!important;
  padding:0 12px!important;line-height:22px!important;font-size:13.5px!important;
  border-radius:var(--dsw-radius-md)!important;box-sizing:border-box!important;
  display:inline-flex!important;align-items:center!important}
/* 页头「添加项目」：30px */
.sp-headAdd{height:30px!important;min-height:30px!important;max-height:30px!important;
  padding:0 12px!important;font-size:12.5px!important;line-height:20px!important;
  border-radius:var(--dsw-radius-md)!important;box-sizing:border-box!important;
  display:inline-flex!important;align-items:center!important}
/* ── 新建分支 composer（10-20/10-21 排版，用户多轮确认后的形态）────────
   结构：类型下拉 + 短横线 + 名称框 一行；说明句；结果两行（分支 / 路径）。
   官方 Input 的边框画在外层 span.wrap 上，所以尺寸类落在 Input 的
   className（那个 span）上；Menu 会把 anchor 包进自己的 span，故按钮
   不是直接子元素，必须用后代选择器或专用类。 */
.sp-wtcModal{width:min(640px,90vw)!important;max-width:min(640px,90vw)!important}
/* 升级弹层（11-05）：宽度对齐 worktree 弹层；输出区等宽滚动，长输出不撑破。 */
.sp-updModal{width:min(640px,90vw)!important;max-width:min(640px,90vw)!important}
.sp-updBody{display:flex;flex-direction:column;gap:10px}
.sp-updState{margin:0;font-size:13px;color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-updState.ok{color:var(--dsw-alias-state-success-primary,#30d158)}
.sp-updState.err{color:var(--dsw-alias-state-error-secondary,#c05050)}
.sp-updOut{margin:0;min-height:min(30vh,240px);max-height:min(46vh,380px);overflow:auto;box-sizing:border-box;
  padding:10px 12px;border-radius:var(--dsw-radius-sm,7px);
  background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.06));
  font-family:var(--dsw-alias-font-mono,ui-monospace,Menlo,monospace);
  font-size:12px;line-height:1.55;white-space:pre-wrap;word-break:break-word;
  scrollbar-gutter:stable}
.sp-updFoot{display:flex;justify-content:flex-end;gap:8px}
/* 执行中的折叠开关：短任务秒完，正文默认收起，别让逐条滚动白闪。 */
.sp-updToggle{align-self:flex-start;margin:0;padding:0;border:0;background:none;
  color:var(--dsw-alias-label-tertiary,#78787f);font-size:11.5px;cursor:pointer;
  text-decoration:underline;text-underline-offset:2px}
.sp-updToggle:hover{color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-updOut[data-hidden]{display:none}
/* 折叠时不留空档（min-height 会被 display:none 抵消，无需额外规则） */
/* 版本徽标（11-05）：卡头小徽标，字号对齐 sp-rmeta 一档；可升级态用业务蓝
   提示「有动作可做」，latest/unknown 保持次级灰不抢注意力。 */
.sp-verpill{flex:none;font-size:11px;letter-spacing:.01em;max-width:14ch;
  overflow:hidden;text-overflow:ellipsis;white-space:nowrap;display:inline-block}
.sp-verpill.up{color:var(--dsw-alias-state-business-primary,#0a84ff);border-color:currentColor}
/* 卡头升级按钮：与其它 sp-cardact 同规格，但颜色跟版本徽标强调色一致，
   让「蓝色徽标 + 蓝色按钮」读成一组动作。 */
.sp-cardact.sp-upact{color:var(--dsw-alias-state-business-primary,#0a84ff)}
.sp-cardact.sp-upact:disabled{opacity:.45;cursor:default}
.sp-wtcName{display:flex;align-items:center;gap:8px}
.sp-wtcName>span:first-child{flex:none}
.sp-wtcName>span:last-child{flex:1;min-width:0;height:36px!important;
  min-height:36px!important;max-height:36px!important;box-sizing:border-box}
/* 两框之间的分隔符号：斜杠（分支名本就是 type/name 形态，用 / 读起来
   就是一个整体，横杠会让人以为是拼接）。斜杠比横杠细长，字号提一档、
   字重降一档，才和两侧文字等重。 */
.sp-wtcSep{flex:none;color:var(--dsw-alias-label-tertiary,#78787f);
  font-size:15px;font-weight:400;line-height:1;user-select:none;
  display:inline-flex;align-items:center;margin:0 1px}
/* 结果两行：标签列定宽，值列单行。路径用等宽字体分辨 .worktrees 段。 */
.sp-wtcResult{display:flex;flex-direction:column;gap:3px;margin:8px 0 0}
.sp-wtcRow{display:flex;align-items:baseline;gap:8px;font-size:12.5px;line-height:1.5;
  color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-wtcKey{flex:none;color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-wtcVal{min-width:0;color:var(--dsw-alias-label-primary,#e8e8ea);word-break:break-all}
.sp-wtcPath{font-family:ui-monospace,Menlo,monospace;font-size:11.5px;
  color:var(--dsw-alias-label-secondary,#a0a0a6)}
/* 下拉列表收窄到类型名宽度：官方 Menu 行标签 flex:1 会把勾推到很远。 */
.sp-wtcTypeList{min-width:0!important;width:auto!important}
.sp-wtcTypeList [class*=itemLabel]{flex:0 1 auto!important}
/* 行内小按钮（分支行的 切换/检出/开对话/合并）：26px */
.sp-browse,.sp-gitinit{
  height:26px!important;min-height:26px!important;max-height:26px!important;
  padding:0 9px!important;border-radius:var(--dsw-radius-sm)!important;
  font-size:12px!important;line-height:18px!important;
  box-sizing:border-box!important;display:inline-flex!important;
  align-items:center!important;justify-content:center!important;gap:4px!important}
/* 行内档的 .sp-browse 会命中同时带其它档类名的按钮（浏览…/添加项目/类型
   下拉），所以把它们从行内档里排掉——用「同元素再叠一个更高特异性选择器
   把尺寸写回来」的方式，避免 :not() 链把特异性抬到失控。 */
.sp-browse.sp-fieldBrowse{height:32px!important;min-height:32px!important;max-height:32px!important;
  padding:0 12px!important;font-size:13px!important;line-height:20px!important}
.sp-browse.sp-headAdd{height:30px!important;min-height:30px!important;max-height:30px!important;
  padding:0 12px!important;font-size:12.5px!important;line-height:20px!important}
.sp-browse.sp-wtcType,.sp-browse.sp-wtcBase{height:36px!important;min-height:36px!important;
  max-height:36px!important;padding:0 12px!important;font-size:13.5px!important;
  line-height:22px!important}

.sp-frow>span{flex:1;min-width:0;display:inline-flex}
.sp-plats{display:flex;flex-wrap:wrap;gap:8px}
/* 项目卡「平台接入」区：与宿主卡同构（sp-hostgrid/sp-hostcard），只在外层
   补标题与统计。 */
.sp-platsec{padding:12px 12px 0}
.sp-plathead{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:8px}
.sp-pre{margin:10px 0;padding:11px 13px;border-radius:10px;background:rgba(120,120,128,.14);font:11.5px/1.55 ui-monospace,Menlo,monospace;white-space:pre-wrap;word-break:break-all;max-height:232px;overflow-y:auto}
.sp-err{color:var(--dsw-alias-state-error-primary,#ff6b6b);font-size:12.5px;line-height:1.5;margin:8px 0;word-break:break-all}
.sp-note{font-size:12.5px;line-height:1.5;color:var(--dsw-alias-label-tertiary,#78787f);margin:8px 0}
.sp-badge{display:inline-block;padding:1.5px 9px;border-radius:99px;font-size:11.5px;font-weight:550;border:.5px solid var(--dsw-alias-border-l4,rgba(255,255,255,.18));color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-badge.ok{color:var(--dsw-alias-state-success-primary,#30d158);border-color:currentColor}
.sp-badge.warn{color:var(--dsw-alias-state-warn-primary,#ffd60a)}
.sp-wizModal{width:min(620px,88vw)!important;max-width:min(620px,88vw)!important}
.sp-modalbody{width:100%;max-height:min(600px,80vh);overflow-y:auto;padding:2px 16px 10px;box-sizing:border-box}
/* width:100% 必须配 border-box：否则左右各 28px 的内边距会加到 100% 之外，
   整条 footer 比弹层宽，靠右的主按钮正好被切掉（11-08 实测「确认卸载」显示不全）。
   flex-wrap 保留给极窄弹层，按钮宁可换行也不被裁。 */
.sp-modalfoot{display:flex;align-items:center;justify-content:flex-end;gap:10px;flex-wrap:wrap;padding:0 28px 16px;width:100%;box-sizing:border-box}
.sp-done{display:flex;align-items:center;gap:9px;margin:2px 0 16px;padding:10px 13px;border-radius:10px;background:color-mix(in srgb,var(--dsw-alias-state-success-primary,#30d158) 10%,transparent);font-size:12.5px;word-break:break-all}
.sp-doneDot{flex:none;display:inline-flex;align-items:center;justify-content:center;width:18px;height:18px;border-radius:99px;color:var(--dsw-alias-state-success-primary,#30d158);background:color-mix(in srgb,var(--dsw-alias-state-success-primary,#30d158) 16%,transparent);font-size:11px;font-weight:700}
.sp-browselist{max-height:320px;overflow-y:auto;border-radius:10px;border:.5px solid var(--dsw-alias-border-l4,rgba(255,255,255,.18))}
.sp-browserow{display:flex;align-items:center;gap:7px;padding:7px 12px;cursor:pointer;color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-browserow:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08))}
.sp-browserow:active{background:var(--dsw-alias-interactive-bg-active,rgba(255,255,255,.14))}
.sp-wizardBtns{display:flex;gap:8px}
/* 弹层底部按钮的 disabled 态（10-21 用户实测「看不清文字」）。
   官方 Button 的 disabled 是整块 opacity:.4，primary 变体的填充+前景本身
   对比就低，再乘 .4 之后在浅色主题里几乎糊成一片（深色也偏淡）。这里不
   跟随那个半透明，改成「明确的中性底 + 明确的灰字」，两套主题都可读；
   cursor/pointer-events 仍交给官方规则。 */
.sp-modalfoot button:disabled{
  opacity:1!important;
  background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 8%,transparent)!important;
  color:var(--dsw-alias-label-secondary,#a0a0a6)!important;
  border-color:var(--dsw-alias-border-l3,rgba(128,128,128,.35))!important}
.sp-ws{display:flex;flex-direction:column;height:100%;min-height:0}
.sp-wsTop{flex:0 1 auto;display:flex;flex-direction:column;min-height:0;max-height:46%;padding-bottom:6px}
.sp-wsHead{flex:none;display:flex;align-items:center;gap:2px;height:30px;padding:0 6px 0 10px;margin-bottom:2px}
.sp-wsTitle{flex:1;min-width:0;font-size:11.5px;font-weight:600;letter-spacing:.02em;color:var(--dsw-alias-label-tertiary,#78787f);text-transform:none;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-wsAct{flex:none;width:22px;height:22px;display:inline-flex;align-items:center;justify-content:center;border:none;border-radius:6px;background:transparent;color:var(--dsw-alias-label-tertiary,#78787f);cursor:pointer;transition:background .14s var(--ds-ease-in-out,ease-out),color .14s}
.sp-wsAct:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08));color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-wsAct:active{transform:scale(.9)}
.sp-wsAct.on{color:var(--dsw-alias-state-business-primary,#0a84ff)}
.sp-wsAct:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-1px}
.sp-wsScroll{flex:1;min-height:0;overflow-y:auto;padding:0 8px 2px;scrollbar-gutter:stable}
.sp-wsBottom{flex:1 1 auto;min-height:0;display:flex;flex-direction:column;border-top:.5px solid var(--dsw-alias-border-l4,rgba(255,255,255,.1));margin-top:2px;padding-top:4px}
.sp-wsBottom>*{flex:1;min-height:0}
@media (prefers-reduced-motion:reduce){.sp-wsAct:active{transform:none}}
@media (prefers-reduced-motion:reduce){.sp-chevron{transition:none}.sp-row:active,.sp-ghead:active{transform:none}}
/* ── 项目详情页 + worktree 管理（10-18）── */
.sp-tabwrap{margin:0 0 14px}
.sp-wtform{margin:2px 0 14px;padding:12px 14px;border-radius:12px;background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 4%,transparent);border:.5px solid var(--dsw-alias-border-l4,rgba(255,255,255,.1))}
.sp-wthead{display:flex;align-items:center;gap:10px;height:30px;padding:0 8px;color:var(--dsw-alias-label-tertiary,#78787f);font-weight:600;font-size:11.5px;letter-spacing:.01em}
/* gap 必须为 0：分支行的导轨竖线是逐行 ::before 拼接的，任何行间空隙
   都会在竖线上留缺口（树连续性优先，行距靠行高本身撑开）。 */
.sp-wttree{display:flex;flex-direction:column}
/* 行高 26px：卡内两栏比全宽列表窄，行收一档才不至于一屏只看到五行；
   左侧 22px 缩进是导轨基准，深度由内联 --ind 递进。 */
.sp-wtrow{display:flex;align-items:center;gap:8px;min-height:26px;padding:2px 8px;border-radius:6px;transition:background .12s var(--ds-ease-in-out,ease-out)}
/* 树形层级（Finder 源列表形态）：主树行是根（不缩进、无导轨）；
   分支行 = 导轨竖线段(::before) + 节点圆(::after)。竖线 left 与节点圆
   圆心同落在 12px——节点骑在线上，根行 → 竖线串起一列节点。 */
.sp-wtrow:not(.main){position:relative;padding-left:22px}
/* 前缀组头（feature/ 之类）：分区标签，非树节点——无导轨、更小更灰 */
.sp-wtgroup{display:flex;align-items:center;gap:6px;height:26px;padding:0 6px 0 20px;font-size:12px;font-weight:550;color:var(--dsw-alias-label-secondary,#a0a0a6);user-select:none;cursor:pointer;border-radius:6px}
.sp-wtgroup:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08))}
.sp-wtgroup .sp-grpchev{margin-left:auto}
/* 组内行（nested）：缩进由内联 --ind 控制（多级树），不再写死 38px。 */
.sp-wtrow:not(.main)::before{content:"";position:absolute;left:calc(var(--ind,22px) - 10px);top:0;bottom:0;width:1px;background:var(--dsw-alias-border-l4,rgba(255,255,255,.12))}
/* 末行收尾：竖线只画到行中点（节点圆处），否则会垂到列表底外。 */
.sp-wtrow:not(.main).rail-end::before{bottom:50%}
/* 节点圆：挂载行用 state 色（干净=success / 脏=warn），纯分支空心灰。 */
.sp-wtrow:not(.main)::after{content:"";position:absolute;left:calc(var(--ind,22px) - 12px);top:50%;width:4px;height:4px;margin-top:-2px;border-radius:50%;background:var(--dsw-alias-state-success-primary,#30d158);box-sizing:border-box}
.sp-wtrow.node-warn::after{background:var(--dsw-alias-state-warn-primary,#ffd60a)}
.sp-wtrow.node-bare::after{background:transparent;border:1px solid var(--dsw-alias-label-tertiary,#78787f)}
/* 主树行加重：材料微升一档（macOS 列表分区头语义），与分支行分层 */
/* 主检出行不再叠一层材质（卡本身已是材质层，叠上去违反「不叠轻材质」），
   只靠字重与图标区分。 */
.sp-wtrow.main{font-weight:580}
/* 纯分支（未挂载）：降为次要层级——更浅的文本色 + 无 hover 操作高亮差 */
.sp-wtrow.bare .sp-wtbranch,.sp-wtrow.bare .sp-wtlast{color:var(--dsw-alias-label-tertiary,#78787f);font-weight:450}
.sp-wtbadge.bare-tag{color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-wtrow:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08))}
.sp-wtrow.hl{background:color-mix(in srgb,var(--dsw-alias-state-business-primary,#0a84ff) 13%,transparent)}
.sp-wtbranch{flex:none;max-width:none;white-space:nowrap;font-weight:550}
.sp-wtpath{flex:none;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-family:ui-monospace,Menlo,monospace;font-size:11.5px;color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-wtlast{flex:1.2;min-width:40px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:12px;color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-wtnum{flex:none;font-variant-numeric:tabular-nums;font-size:11.5px;color:var(--dsw-alias-label-tertiary,#78787f);white-space:nowrap}
.sp-wtacts{flex:none;display:flex;align-items:center;gap:6px}
.sp-wtrow:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-1px}
.sp-wtbadge{display:inline-block;padding:1px 8px;border-radius:99px;font-size:11px;font-weight:550;border:.5px solid currentColor;cursor:pointer;background:none;font-family:inherit}
.sp-wtbadge.wt{color:var(--dsw-alias-state-business-primary,#0a84ff)}
.sp-wtbadge.tasks{color:var(--dsw-alias-label-secondary,#a0a0a6)}
/* 脏/净徽标轻量化（三轮裁决）：StateDot + Tooltip 提示取代文字胶囊。 */
.sp-wtstate{display:inline-flex;align-items:center;margin-right:8px;cursor:default}
.sp-wtbadge.main{color:var(--dsw-alias-label-secondary,#a0a0a6);cursor:default}
/* pointer-down 即反馈（apple-design §1）：自绘徽标按钮补压下缩放，官方
   Button 自带；100ms ease-out，不与 hover 抢节奏。 */
.sp-wtbadge:not(.main):active{transform:scale(.96);transition:transform .1s ease-out}
/* 互跳落点高亮：到位后 1.8s 渐隐回常态（示警而非常驻），起点即当前值、
   只动 background（合成器友好）。 */
@keyframes sp-hl{0%,55%{background:color-mix(in srgb,var(--dsw-alias-state-business-primary,#0a84ff) 13%,transparent)}100%{background:transparent}}
.sp-wtrow.hl{animation:sp-hl 1.8s ease-out both}
@media (prefers-reduced-motion:reduce){.sp-wtrow.hl{animation:none;background:color-mix(in srgb,var(--dsw-alias-state-business-primary,#0a84ff) 13%,transparent)}.sp-wtbadge:not(.main):active{transform:none}}
/* ── 项目行内联展开（10-18 二轮裁决 2026-10-19：无详情页，行下直见工作树）── */
.sp-pchev{flex:none;display:inline-flex;color:var(--dsw-alias-label-tertiary,#78787f);transition:transform .15s var(--ds-ease-in-out,ease-out)}
/* 10-22 修正：选择器原来写 .sp-row[data-open]，而卡头类名是 sp-cardhead
   ——从未命中，展开/收起箭头一个样。 */
.sp-cardhead[data-open] .sp-pchev,.sp-row[data-open] .sp-pchev{transform:rotate(90deg)}
/* 卡片展开动画由 .sp-cardbody 承担（10-19 卡片化）；这里只留 chevron 的
   旋转节奏与 reduced-motion 降级。 */
@media (prefers-reduced-motion:reduce){.sp-pchev{transition:none}}
/* ── 任务详情：产物与上下文清单（10-19）──
   文档正文坐在一层极轻的材质上（3.5% 主色，非实心卡片），与详情页的
   元数据区拉开层级；不额外画分隔线（apple-design §12 克制）。 */
.sp-ctx{margin:2px 0 10px}
.sp-ctxh{font-size:11.5px;font-weight:600;letter-spacing:.01em;color:var(--dsw-alias-label-tertiary,#78787f);margin:10px 0 4px;padding:0 8px}
.sp-ctxrow{display:flex;align-items:baseline;gap:10px;padding:5px 8px;border-radius:7px}
.sp-ctxrow:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.06))}
.sp-ctxfile{flex:none;font-family:ui-monospace,Menlo,monospace;font-size:11.5px;color:var(--dsw-alias-label-secondary,#a0a0a6);word-break:break-all}
.sp-ctxreason{flex:1;min-width:0;font-size:12px;color:var(--dsw-alias-label-tertiary,#78787f);overflow-wrap:anywhere}
.sp-ctxrow.example .sp-ctxfile{color:var(--dsw-alias-label-tertiary,#78787f);font-style:italic}
/* ── 项目卡片流：液态玻璃（macOS 26 语言，apple-design §12）──
   玻璃的三件事，缺一件就像「一块灰板」：
   ① 半透明填充——用官方菜单面同一个量级（浅 0.58 / 深 0.45），不是 4% 的灰；
   ② backdrop-filter 模糊 + 饱和提升——透出底下的内容才是玻璃；
   ③ 边缘：顶部 1px 高光（光打在上缘）+ 0.5px 发丝描边 + 柔光阴影。
   浅色主题下 ① 用白色系填充、③ 的高光用更强的白，否则卡片会「陷」进白底。
   reduced-transparency 下三件套退成实色 + 描边（保留层级，丢掉模糊）。 */
/* 磨砂玻璃变量（10-19 用户裁决：浅色下液态玻璃太淡、hover 不明显 → 改磨砂）。
   磨砂 = 更实的底色（浅 .72 / 深 .58）+ 模糊 + 细颗粒质感；比液态玻璃更稳、
   明暗两套都读得出层级。颗粒用 repeating-conic 画在伪元素上，零图片资源。 */
.sp-cards{
  display:flex;flex-direction:column;gap:14px;margin-top:2px;
  --sp-frost-fill:rgba(247,248,250,.74);
  --sp-frost-edge:rgba(255,255,255,.9);
  --sp-frost-hair:rgba(0,0,0,.09);
  --sp-frost-shadow:0 10px 30px -12px rgba(0,0,0,.16);
  --sp-frost-top:rgba(255,255,255,.95);
  --sp-frost-blur:none; /* 11-09：backdrop-filter 在滚动时逐帧重合成，GPU 负载陡增导致
                          整窗偶发闪烁（用户实录）；玻璃质感靠填充/描边/高光保留 */
  --sp-frost-grain:.035;
  --sp-frost-head:rgba(255,255,255,.55);
  --sp-frost-head-hover:rgba(255,255,255,.92);
}
body[data-ds-dark-theme] .sp-cards{
  --sp-frost-fill:rgba(52,54,60,.58);
  --sp-frost-edge:rgba(255,255,255,.14);
  --sp-frost-hair:rgba(255,255,255,.1);
  --sp-frost-shadow:0 12px 34px -14px rgba(0,0,0,.6);
  --sp-frost-top:rgba(255,255,255,.24);
  --sp-frost-blur:none;
  --sp-frost-grain:.05;
  --sp-frost-head:rgba(255,255,255,.05);
  --sp-frost-head-hover:rgba(255,255,255,.13);
}
.sp-card{
  position:relative;border-radius:14px;
  background:var(--sp-frost-fill);
  -webkit-backdrop-filter:var(--sp-frost-blur);
  backdrop-filter:var(--sp-frost-blur);
  border:.5px solid var(--sp-frost-hair);
  box-shadow:
    inset 0 1px 0 var(--sp-frost-edge),
    inset 0 -1px 0 color-mix(in srgb, var(--sp-frost-edge) 40%, transparent),
    var(--sp-frost-shadow);
  overflow:hidden;
  transition:box-shadow .22s ease-out, border-color .22s ease-out;
}
/* 上缘高光：一段两端淡出的 1px 线——玻璃「接光」的位置。 */
.sp-card::before{content:"";position:absolute;left:0;right:0;top:0;height:1px;z-index:2;pointer-events:none;
  background:linear-gradient(90deg,transparent,var(--sp-frost-top) 14%,var(--sp-frost-top) 86%,transparent)}
/* 磨砂颗粒：极细的点阵叠在最上层，透明度很低——只是让表面有「质感」而不是
   一块纯色；pointer-events:none，不吃任何交互。 */
.sp-card::after{content:"";position:absolute;inset:0;z-index:1;pointer-events:none;border-radius:inherit;
  opacity:var(--sp-frost-grain);
  background-image:repeating-conic-gradient(from 0deg, rgba(0,0,0,.55) 0% 25%, transparent 0% 50%);
  background-size:3px 3px;
  mix-blend-mode:overlay;
}
/* hover 卡片：只动描边与阴影（不动背景色——背景色过渡在磨砂层上会发灰）。 */
.sp-card:hover{
  border-color:color-mix(in srgb, var(--sp-frost-hair) 55%, var(--sp-frost-edge));
  box-shadow:
    inset 0 1px 0 var(--sp-frost-top),
    inset 0 -1px 0 color-mix(in srgb, var(--sp-frost-edge) 50%, transparent),
    0 16px 40px -14px rgba(0,0,0,.22);
}
/* 卡头：同块磨砂的「上层」——实色高光条 + 底边发丝线，hover 时整条明显提亮。
   用 background-color 而不是 linear-gradient：渐变之间插值在磨砂层上会闪，
   而且 hover 变化需要肉眼立刻读出来（10-19 用户反馈）。 */
.sp-cardhead{
  position:relative;z-index:2;
  display:flex;align-items:center;gap:8px;height:42px;padding:0 12px;cursor:pointer;
  background-color:var(--sp-frost-head);
  box-shadow:inset 0 -1px 0 var(--sp-frost-hair);
  transition:background-color .16s ease-out;
}
.sp-cardhead:hover{background-color:var(--sp-frost-head-hover)}
.sp-cardhead:active{background-color:color-mix(in srgb, var(--sp-frost-head-hover) 80%, var(--sp-frost-hair))}
.sp-cardhead:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-2px}
.sp-cardhead .sp-pchev{color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-cardhead .sp-rtitle{font-size:13.5px;font-weight:600;letter-spacing:-.005em}
.sp-cardhead .sp-rmeta{font-size:11.5px;font-weight:500;letter-spacing:.01em}
/* 卡头活跃灯：accent 实心 + 光晕（跟随中的项目）。 */
.sp-cardlive{flex:none;width:6px;height:6px;border-radius:50%;background:var(--dsw-alias-state-business-primary,#0a84ff);box-shadow:0 0 0 3px color-mix(in srgb,var(--dsw-alias-state-business-primary,#0a84ff) 24%,transparent)}
.sp-cardacts{flex:none;display:flex;align-items:center;gap:2px;margin-left:6px}
/* 卡头动作钮：自身也是一小片玻璃（hover 才「凝」出来）。
   默认色用 secondary 而非 tertiary：tertiary 在深色卡面上几乎与底色同亮度，
   图标读不出来（10-21 实测「＋」看不见）；浅色模式下 tertiary 同样偏淡。
   常驻一层极淡的底，让 26px 的细线条在两种主题下都有对比度可依。 */
.sp-cardact{flex:none;width:26px;height:26px;display:inline-flex;align-items:center;justify-content:center;border:.5px solid transparent;border-radius:8px;background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 5%,transparent);color:var(--dsw-alias-label-secondary,#a0a0a6);cursor:pointer;transition:background .12s ease-out,color .12s ease-out,border-color .12s ease-out,transform .1s ease-out}
.sp-cardact:hover{background:var(--sp-frost-head-hover);border-color:var(--sp-frost-hair);color:var(--dsw-alias-label-primary,#e8e8ea);box-shadow:inset 0 1px 0 var(--sp-frost-edge)}
.sp-cardact:active{transform:scale(.92)}
.sp-cardact:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-1px}
/* 卡体收起：grid track 0fr↔1fr，内容常驻不卸载。reduced-motion 下改淡入。 */
.sp-cardbody{display:grid;grid-template-rows:1fr;transition:grid-template-rows .26s cubic-bezier(.25,.1,.25,1)}
.sp-cardbody[data-closed]{grid-template-rows:0fr}
.sp-cardclip{overflow:hidden;min-height:0}
/* 宿主小卡：自适应列宽，窄了自动换行。每张是完整一块 .sp-card 玻璃，
   只是小一号——排版照项目卡头走（同字号、同留白比例），缩放后仍然同族。
   字号/行高与卡头 13.5px / 11.5px 对齐，不另起一套。 */
/* 列宽自适应：auto-fit + minmax 让卡片按可用宽度自己决定一行放几张，
   最后一行不会被 auto-fill 留出空洞；卡片本身高度跟内容走（不设固定高）。 */
.sp-hostgrid{display:grid;grid-template-columns:repeat(auto-fit,minmax(148px,1fr));gap:10px;padding:12px}
.sp-hostcard{display:flex;flex-direction:column;min-width:0;overflow:hidden}
/* 卡头：内容居中。不可点（里面没有可收的内容），所以去掉 cursor 与 hover 提亮。 */
.sp-hostcardtop{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:5px;
  padding:14px 12px 10px;min-width:0;text-align:center;
  background-color:var(--sp-frost-head);box-shadow:inset 0 -1px 0 var(--sp-frost-hair)}
.sp-hostname{max-width:100%;font-size:13.5px;font-weight:600;letter-spacing:-.005em;
  overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
/* 状态点：纯装饰（真状态在下面那行文字里），只是让人扫一眼就知道哪张卡有问题。 */
.sp-hostdot{flex:none;width:6px;height:6px;border-radius:50%;
  background:var(--dsw-alias-label-tertiary,#78787f)}
.sp-hostdot.ok{background:var(--dsw-alias-state-business-primary,#0a84ff)}
.sp-hostdot.err{background:var(--dsw-alias-state-error-primary,#ff453a)}
/* 卡体：状态 + 按钮，同样居中；按钮自适应卡宽（满宽减去内边距），
   小卡里塞一枚固定窄按钮会显得零碎。 */
.sp-hostbody{display:flex;flex-direction:column;align-items:center;gap:9px;padding:10px 12px 12px;text-align:center}
.sp-hostbody button{width:100%}
.sp-hoststate{max-width:100%;font-size:11.5px;font-weight:500;letter-spacing:.01em;
  color:var(--dsw-alias-label-secondary,#a0a0a6);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
/* 上下两段：工作树在上、工作流在下；段之间是一条两端淡出的 1px 线，
   段头左侧一枚 accent 短竖条标记当前段。 */
.sp-secs{display:flex;flex-direction:column;min-width:0}
.sp-sec{min-width:0;display:flex;flex-direction:column;padding:0 0 8px}
.sp-sec+.sp-sec{position:relative}
.sp-sec+.sp-sec::before{content:"";position:absolute;left:12px;right:12px;top:0;height:1px;
  background:linear-gradient(90deg,transparent,var(--sp-frost-hair) 16%,var(--sp-frost-hair) 84%,transparent)}
.sp-sechead{display:flex;align-items:center;gap:7px;height:32px;padding:0 12px;font-size:12px;font-weight:600;letter-spacing:.02em;color:var(--dsw-alias-label-secondary,#a0a0a6);user-select:none}
.sp-sechead::before{content:"";flex:none;width:3px;height:12px;border-radius:2px;background:var(--dsw-alias-state-business-primary,#0a84ff);opacity:.75}
.sp-sechead svg{color:var(--dsw-alias-label-tertiary,#78787f)}
/* 计数胶囊：玻璃小片（比卡身更亮一点），数字等宽。 */
.sp-seccount{font-size:10.5px;font-weight:600;padding:0 7px;height:17px;line-height:17px;border-radius:99px;
  background:color-mix(in srgb, var(--sp-frost-head-hover) 60%, transparent);
  border:.5px solid var(--sp-frost-hair);
  box-shadow:inset 0 1px 0 color-mix(in srgb,var(--sp-frost-edge) 60%,transparent);
  color:var(--dsw-alias-label-secondary,#a0a0a6);font-variant-numeric:tabular-nums}
.sp-secbody{min-height:0;overflow-y:auto;scrollbar-gutter:stable;max-height:52vh;padding:0 8px}
@container (max-width: 720px){.sp-secbody{max-height:44vh}}
/* 降级：不透明 / 减少动画。reduced-transparency 下玻璃退成实色 + 描边，
   层级靠描边与阴影保留；reduced-motion 下收起只淡入。 */
@media (prefers-reduced-transparency:reduce){
  .sp-cards{--sp-frost-fill:var(--dsw-alias-bg-layer-1,#fff);--sp-frost-blur:none}
  body[data-ds-dark-theme] .sp-cards{--sp-frost-fill:var(--dsw-alias-bg-layer-2,#2c2c2e)}
  .sp-card{border-color:var(--dsw-alias-border-l3,rgba(0,0,0,.12))}
  .sp-card::after{display:none}
}
@media (prefers-reduced-motion:reduce){
  .sp-cardbody{transition:opacity .2s ease;grid-template-rows:1fr}
  .sp-cardbody[data-closed]{grid-template-rows:0fr;opacity:0}
  .sp-card{transition:none}
}
/* ── 工作流分区头与归档月组（10-19）：二级折叠头，无材质、缩进一级。 */
.sp-flow{display:flex;flex-direction:column}
.sp-sech{display:flex;align-items:center;gap:6px;height:26px;padding:0 6px;border-radius:6px;cursor:pointer;font-size:12px;font-weight:550;color:var(--dsw-alias-label-secondary,#a0a0a6);user-select:none}
.sp-sech:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08))}
.sp-sech:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-1px}
.sp-sech .sp-grpchev{margin-left:auto}
.sp-sech.sub{padding-left:20px;font-weight:500;color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-secwrap{display:flex;flex-direction:column}
.sp-grpchev{flex:none;display:inline-flex;color:var(--dsw-alias-label-tertiary,#78787f);transition:transform .15s var(--ds-ease-in-out,ease-out)}
.sp-grpchev.open{transform:rotate(90deg)}
/* 排序切换：段头右端的轻量开关（胶囊 + 箭头），不抢段标题的层级。 */
.sp-sort{flex:none;margin-left:auto;display:inline-flex;align-items:center;gap:4px;height:20px;padding:0 8px;border:.5px solid var(--sp-frost-hair,rgba(0,0,0,.1));border-radius:99px;background:transparent;color:var(--dsw-alias-label-tertiary,#78787f);font:inherit;font-size:10.5px;font-weight:500;cursor:pointer;transition:background .12s ease-out,color .12s ease-out,border-color .12s ease-out}
.sp-sort:hover{background:var(--sp-frost-head-hover,rgba(0,0,0,.06));color:var(--dsw-alias-label-secondary,#a0a0a6)}
.sp-sort:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:1px}
.sp-sortchev{font-size:10px;line-height:1}
/* 子任务折叠箭头：无子任务时用等宽占位，保持所有行标题左对齐。 */
.sp-kids{flex:none;width:14px;height:14px;display:inline-flex;align-items:center;justify-content:center;padding:0;border:none;border-radius:3px;background:transparent;color:var(--dsw-alias-label-tertiary,#78787f);cursor:pointer;transition:background .12s ease-out}
.sp-kids:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.1));color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-kids-pad{flex:none;width:14px;height:14px}
/* 时间列：业务日期（活跃创建 / 归档创建 + 完成），等宽数字右对齐，hover 给完整语义。 */
.sp-trow .sp-stamp{font-size:10.5px;letter-spacing:.01em;white-space:nowrap}
/* 子任务行：缩进一级，标题略淡，与父行形成层级。 */
.sp-trow.sub .sp-rtitle{color:var(--dsw-alias-label-secondary,#a0a0a6)}
/* 工作流行（26px 源列表行）：状态点 · 标题 · ⎇ 分支 · 时间。 */
.sp-trow{display:flex;align-items:center;gap:8px;height:26px;padding:0 6px;border-radius:6px;cursor:pointer;transition:background .12s var(--ds-ease-in-out,ease-out)}
.sp-trow:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08))}
.sp-trow:active{background:var(--dsw-alias-interactive-bg-active,rgba(255,255,255,.14))}
.sp-trow:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-1px}
.sp-trow .sp-rtitle{font-size:13px;font-weight:450}
.sp-trow .sp-rmeta{flex:none;font-size:11px;font-variant-numeric:tabular-nums;color:var(--dsw-alias-label-tertiary,#78787f);white-space:nowrap}
.sp-trow .sp-wtbadge{margin-left:auto}
/* 工作流行的 ⎇ 分支徽标：与工作树行的徽标同语汇，但在 26px 行里收一档。 */
.sp-trow .sp-wtbadge{display:inline-flex;align-items:center;gap:3px;height:18px;padding:0 7px;font-size:11px;color:var(--dsw-alias-label-secondary,#a0a0a6);border-color:var(--dsw-alias-border-l3,rgba(255,255,255,.16));transition:background .12s ease-out,transform .1s ease-out}
.sp-trow .sp-wtbadge:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08));color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-trow .sp-wtbadge:active{transform:scale(.96)}
/* 工作流进行中行的能量格（10-22）：与详情页 ticks 同语汇，按 26px 行高收一
   档。flex:none——空间不够时标题截断让位，能量格必须完整。 */
.sp-rowticks{flex:none;display:inline-flex;gap:2px}
.sp-rowticks .sp-tick{width:5px;height:5px;border-radius:1.5px;background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.1))}
.sp-rowticks .sp-tick.on{background:var(--dsw-alias-state-success-primary,#30d158)}
/* 操作反馈条：合并/删除/创建的结果放在树顶部，带底材质避免被行淹没。 */
.sp-notice{margin:6px 0;padding:8px 12px;border-radius:8px;background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 6%,transparent);border:.5px solid var(--dsw-alias-border-l4,rgba(255,255,255,.1))}
/* 规范引用行：文件名为主、目录为次；展开态整块升起一层材质。 */
.sp-spec{margin:4px 0;border-radius:10px;border:.5px solid transparent}
.sp-spec.open{border-color:var(--dsw-alias-border-l4,rgba(255,255,255,.12));background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 3%,transparent)}
.sp-spechead{display:flex;align-items:center;gap:8px;padding:7px 10px;cursor:pointer;border-radius:10px}
.sp-spechead:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.06))}
.sp-specname{flex:none;font-size:12.5px;font-weight:600;color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-specdir{flex:1;min-width:0;font-size:11px;color:var(--dsw-alias-label-tertiary,#78787f);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-specbody{padding:0 12px 12px;overflow-x:auto}
.sp-specbodyhead{display:flex;align-items:center;gap:8px;margin:2px 0 8px}
.sp-specpath{flex:1;min-width:0;font-family:ui-monospace,Menlo,monospace;font-size:11px;color:var(--dsw-alias-label-tertiary,#78787f);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
/* 任务详情重排（对齐旧 GUI 概览）：meta 单行 / 进度 ticks / chips。 */
.sp-dmeta{display:flex;flex-wrap:wrap;align-items:baseline;gap:6px;font-size:12.5px;color:var(--dsw-alias-label-secondary,#a0a0a6);margin:2px 0 4px}
/* ── 任务详情页：header + 文档正文（10-19 可读性改造）──
   header 三行：返回/标题/当前会话任务 → 元信息 → 五维标签；正文整宽，
   不再在内容区里叠工具条。 */
.sp-dhead{padding-top:calc(24px + var(--dsh-frame-top-clearance,0px));margin-bottom:18px}
.sp-dheadTop{display:flex;align-items:center;gap:10px;min-width:0}
.sp-dhead .sp-back{margin:0 0 0 -8px}
.sp-dheadTitle{flex:1;min-width:0;margin:0;font-size:22px;font-weight:600;line-height:1.25;letter-spacing:-.02em;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-dhead .sp-dmeta{margin:8px 0 0;padding-left:2px}
.sp-detailtabs{margin:14px 0 2px}
/* 文档正文：阅读页排版（行距 1.7、段距 10px、标题带分隔线）。只收紧节奏，
   不动语法高亮与 KaTeX——那些在官方 MarkdownText 内部，颜色走 --shiki-*
   令牌，明暗主题自动跟随。宽度跟随主区（10-19 用户反馈：文档卡片没自适应）；
   超宽屏下一行确实会长，但「卡片跟着窗口走」比「限宽留白」更符合这个面板的
   容器语义——真要限宽，用下面的 --sp-doc-max 一处改。 */
.sp-docBody{
  width:100%;box-sizing:border-box;
  margin-top:0;padding:26px 30px 30px;border-radius:14px;
  background:var(--dsw-alias-bg-layer-2,#fff);
  border:.5px solid var(--dsw-alias-border-l3,rgba(0,0,0,.12));
  box-shadow:inset 0 1px 0 color-mix(in srgb,#fff 60%,transparent),0 1px 2px rgba(0,0,0,.04),0 8px 24px -16px rgba(0,0,0,.2);
  overflow-x:auto;
  font-size:14px;line-height:1.7;
}
/* 官方 MarkdownText 自己有一套（聊天气泡口径：32px 段距、满宽行、h2 无分隔线）。
   它的类名是 CSS Module 哈希、优先级只有单类，这里用「父级 + 子选择器」压过去。
   只调容器与节奏，不碰 pre/code 里的 --shiki-* 配色。 */
.sp-docBody > div{max-width:none;font-size:14px;line-height:1.7}
.sp-docBody > div :where(p,ul,ol,blockquote,table,pre){max-width:100%}
.sp-docBody > div :where(p){margin:10px 0;line-height:1.75}
.sp-docBody > div :where(h1){font-size:22px;margin:24px 0 12px}
.sp-docBody > div :where(h2){font-size:18px;margin:24px 0 10px;padding-bottom:6px;border-bottom:1px solid var(--dsw-alias-border-l4,rgba(0,0,0,.08))}
.sp-docBody > div :where(h3){font-size:15.5px;margin:18px 0 8px}
.sp-docBody > div :where(h4,h5,h6){font-size:14px;margin:14px 0 6px}
.sp-docBody > div :where(ul,ol){margin:8px 0;padding-left:22px}
.sp-docBody > div :where(li){margin:4px 0;line-height:1.7}
.sp-docBody > div :where(blockquote){margin:12px 0;padding:8px 14px;border-left:3px solid var(--dsw-alias-border-l3,rgba(0,0,0,.12));border-radius:0 8px 8px 0;background:color-mix(in srgb,var(--dsw-alias-label-primary,#000) 3%,transparent)}
.sp-docBody > div :where(table){display:block;overflow-x:auto;border-collapse:collapse;margin:14px 0;font-size:13px}
.sp-docBody > div :where(th,td){padding:8px 14px;border:1px solid var(--dsw-alias-border-l4,rgba(0,0,0,.08));text-align:left;vertical-align:top}
.sp-docBody > div :where(th){background:color-mix(in srgb,var(--dsw-alias-label-primary,#000) 5%,transparent);font-weight:600}
.sp-docBody > div :where(img){max-width:100%;height:auto;border-radius:8px}
/* ── app 级首启欢迎动画（10-21 符文点亮）──
   注册在 shell.overlay：第一次打开整个 app 就播，不等人点开面板。
   技术约束（全平台基线，含 WebKit 引擎面）：只动 stroke-dashoffset /
   transform / opacity / filter:drop-shadow，禁 @property、View Transitions、
   backdrop-filter 动画。退场「materialize」用 scale+opacity 收敛（blur 半径
   插值不在基线白名单里，用 drop-shadow 的同步衰减替代）。 */
/* 底部内边距把整组内容（符文 + 三排文字）的重心抬到屏幕中线偏上：
   「整体居中」按视觉块算，不按图标盒子算。12vh（10-22）：用户反馈符文
   还要再抬高一点。 */
/* 背景透明（2026-10-23 用户裁决）：Windows 的标题栏 overlay（右上 40px 按钮
   条）是窗口装饰、网页盖不住，暗色大背景会在它下方形成色带断层；透明背景
   透出底层官方 UI，与 overlay 自然衔接。文字靠 text-shadow 维持可读。 */
.sp-welcome{position:fixed;inset:0;z-index:9000;display:flex;align-items:center;justify-content:center;padding-bottom:12vh;cursor:pointer;animation:spWelcomeIn .3s cubic-bezier(.22,.61,.36,1) both}
.sp-welcome.out{animation:spWelcomeOut .32s cubic-bezier(.22,.61,.36,1) both;pointer-events:none}
@keyframes spWelcomeIn{from{opacity:0}to{opacity:1}}
@keyframes spWelcomeOut{from{opacity:1;transform:scale(1)}to{opacity:0;transform:scale(.94)}}
/* 局部磨砂（10-23 用户裁决，三版收敛）：全屏暗幕在 Win 顶 40px overlay
   断层、纯透明两主题都看不清（mac 实测）。折中——全屏保持透明（不断层），
   内容背后一块毛玻璃面板：blur+saturate 提对比，半透明暗底双主题都可读，
   材料语言与官方 sidebar 毛玻璃一致。锐边高光 + 大投影维持悬浮层级。 */
/* 质感配方：86% 暗底（透度只留晕影级）+ blur40 + SVG 噪点颗粒（5%）。
   高不透明度下 blur 单独不可感知——磨砂的「砂」来自 feTurbulence 颗粒层，
   160px 平铺避免放大糊掉。 */
.sp-welcomeStack{display:flex;flex-direction:column;align-items:center;padding:48px 56px;border-radius:28px;background-image:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='2'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)' opacity='0.05'/%3E%3C/svg%3E"),linear-gradient(rgba(10,12,16,.86),rgba(10,12,16,.86));background-size:160px 160px,auto;border:.5px solid rgba(255,255,255,.14);box-shadow:0 24px 80px rgba(0,0,0,.4),inset 0 .5px 0 rgba(255,255,255,.18);backdrop-filter:blur(40px) saturate(180%);-webkit-backdrop-filter:blur(40px) saturate(180%)}
.sp-welcomeRune{width:clamp(120px,26vmin,200px);height:auto;overflow:visible}
/* 刻线：三笔划按 竖干→左枝→右枝 错峰「刻」出。pathLength=100 让三条不同
   长度的笔划共用同一 dash 量纲，不用逐条手算长度。 */
.sp-welcomeRune path{fill:none;stroke:#8ad4ff;stroke-width:30;stroke-linecap:round;stroke-dasharray:100;stroke-dashoffset:100;filter:drop-shadow(0 1px 2px rgba(0,0,0,.8))}
/* 描影挂在 path 而非符文容器：容器的 filter 被光晕动画独占（spGlow 各帧
   整体替换 filter 值），静态描影放容器会被动画帧碾掉。 */
.sp-welcomeRune .sp-wl1{animation:spCarve 1.3s cubic-bezier(.55,.06,.35,1) .1s forwards}
.sp-welcomeRune .sp-wl2{animation:spCarve 1.3s cubic-bezier(.55,.06,.35,1) .4s forwards}
.sp-welcomeRune .sp-wl3{animation:spCarve 1.3s cubic-bezier(.55,.06,.35,1) .7s forwards}
@keyframes spCarve{from{stroke-dashoffset:100}to{stroke-dashoffset:0}}
/* 刻完瞬间光晕脉冲一次（10-22 加大加长）：双层 drop-shadow = 锐核 + 大晕，
   0.9s 里 45% 处到峰（44/96px），回落残光 18px 让驻留态带微光。起点
   2.1s = 末笔 2.0s 刻完之后——原来 2.4s 起跑看似在后，实际标题 2.5s 与
   末笔完成同帧，观感是「字抢在刻完前出现」。 */
.sp-welcomeRune{filter:drop-shadow(0 0 0 rgba(10,132,255,0));animation:spGlow .9s cubic-bezier(.22,.61,.36,1) 2.1s both}
@keyframes spGlow{
  0%{filter:drop-shadow(0 0 0 rgba(10,132,255,0))}
  45%{filter:drop-shadow(0 0 44px rgba(10,132,255,.85)) drop-shadow(0 0 96px rgba(10,132,255,.4))}
  100%{filter:drop-shadow(0 0 18px rgba(10,132,255,.45))}
}
/* 符文 viewBox 0 0 1024 1024 的笔画只到 y=748，底部约 27% 是空白。
   标题的 margin-top 从 SVG 盒子底部算，会把这段空白算进间距——视觉上
   文字就「掉」下去了。用负 margin 抵消空白，间距按笔画的真实下沿算。 */
.sp-welcomeRune{margin-bottom:calc(-1 * clamp(30px,7vmin,54px))}
/* margin-top 16px（10-22）：负 margin 只抵 SVG 空白，标题的视觉字形仍贴着
   笔画真实下沿——再补一层呼吸位，符文与文字才分得开。 */
/* 文字对比保障（10-23 透明背景裁决）：无整屏暗底后，浅色主题下白字会贴着
   浅底。三层深色阴影（贴字锐边 + 中晕 + 大晕）在深浅两种主题下都保住
   可读性——深色主题里它们本就隐形，不改变原有观感。 */
.sp-welcomeTitle{margin-top:16px;font-size:clamp(34px,8vmin,64px);font-weight:700;letter-spacing:-0.02em;line-height:1.1;color:#f5f5f7;text-shadow:0 1px 3px rgba(0,0,0,.9),0 3px 10px rgba(0,0,0,.7),0 2px 24px rgba(0,0,0,.45);animation:spWelcomeTitle .7s cubic-bezier(.22,.61,.36,1) 2.3s both}
@keyframes spWelcomeTitle{from{opacity:0;transform:translateY(14px)}to{opacity:1;transform:translateY(0)}}
/* 副标题（10-22 定稿）：中文四句诀。字号比标题小一档、weight 400、颜色退到
   secondary——层级靠这三项一起建立，不靠字号硬拉。字距放宽到 .14em：汉字
   短句靠呼吸感分隔，不靠标点；三排文字（标题/副题/提示）间距递增，块与块
   分明。 */
.sp-welcomeSub{margin-top:20px;max-width:min(90vw,420px);font-size:clamp(14px,1.9vmin,17px);font-weight:400;letter-spacing:.14em;line-height:1.6;color:rgba(245,245,247,.62);text-align:center;text-shadow:0 1px 2px rgba(0,0,0,.85),0 2px 8px rgba(0,0,0,.6);animation:spWelcomeTitle .6s cubic-bezier(.22,.61,.36,1) 2.5s both}
.sp-welcomeFoot{margin-top:28px;font-size:12px;font-weight:500;letter-spacing:.18em;color:rgba(245,245,247,.55);text-shadow:0 1px 2px rgba(0,0,0,.85),0 2px 8px rgba(0,0,0,.6);animation:spWelcomeTitle .5s cubic-bezier(.22,.61,.36,1) 3.1s both}
@media (prefers-reduced-motion:reduce){
  /* 全部动画退成纯透明度淡入，时长上限 0.3s。
     刻线必须按 .sp-wl1/.sp-wl2/.sp-wl3 逐条关：正常模式用的是
     .sp-welcomeRune .sp-wlN（特异性 0,2,0），写成 .sp-welcomeRune path
     （0,1,1）压不住，动画照跑——实测「开了减弱动态效果仍有刻线」（10-22
     master 侧会话修复，随分支合并带回）。只关 animation 就够：动画不跑
     之后，下面的 stroke-dashoffset:0 才落到元素上。 */
  .sp-welcome{animation:spWelcomeIn .3s ease both}
  .sp-welcome.out{animation:spWelcomeOut .3s ease both}
  .sp-welcomeRune,
  .sp-welcomeRune .sp-wl1,
  .sp-welcomeRune .sp-wl2,
  .sp-welcomeRune .sp-wl3,
  .sp-welcomeTitle,.sp-welcomeSub,.sp-welcomeFoot{animation:none}
  .sp-welcomeRune{filter:drop-shadow(0 0 10px rgba(10,132,255,.35))}
  .sp-welcomeRune path{stroke-dashoffset:0}
  .sp-welcomeTitle,.sp-welcomeSub{animation:spWelcomeIn .3s ease 0s both}
  .sp-welcomeFoot{animation:spWelcomeIn .3s ease 0s both}
}
/* 调研清单的标题行：与工作流段头同族（图标位省略，靠小标题+计数+排序开关）。 */
.sp-researchHead2{display:flex;align-items:center;gap:8px;margin:0 0 10px;font-size:12px;font-weight:600;letter-spacing:.02em;color:var(--dsw-alias-label-secondary,#a0a0a6)}
/* 调研清单（10-19，方案 B）：文件列表 + 逐份展开；头部一行放文件名、修改时间、
   体积，展开后正文坐进与文档同样的材质框，视觉与其它维度一致。 */
.sp-research{display:flex;flex-direction:column;gap:8px}
.sp-researchItem{border:.5px solid var(--dsw-alias-border-l3,rgba(0,0,0,.12));border-radius:10px;overflow:hidden;background:var(--dsw-alias-bg-layer-2,#fff)}
.sp-researchItem.open{border-color:var(--dsw-alias-border-l2,rgba(0,0,0,.16))}
.sp-researchHead{display:flex;align-items:center;gap:8px;height:34px;padding:0 12px;cursor:pointer;transition:background .12s ease-out}
.sp-researchHead:hover{background:color-mix(in srgb,var(--dsw-alias-label-primary,#000) 4%,transparent)}
.sp-researchHead:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-2px}
.sp-researchName{flex:1;min-width:0;font-family:var(--ds-font-family-code,ui-monospace,Menlo,monospace);font-size:12.5px;font-weight:550;color:var(--dsw-alias-label-primary,#e8e8ea);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-researchAt,.sp-researchBytes{flex:none;font-size:11px;font-variant-numeric:tabular-nums;color:var(--dsw-alias-label-tertiary,#78787f);white-space:nowrap}
.sp-researchDoc{margin:0;border:none;border-top:.5px solid var(--dsw-alias-border-l4,rgba(0,0,0,.08));border-radius:0;box-shadow:none}
/* 代码块（10-19 可读性）：高亮本身由官方 CodeBlock 的 shiki 提供（颜色走
   --shiki-* 令牌，明暗自动跟随），这里只补「看起来像代码」的排版——等宽字体、
   行高、圆角、横向滚动、与正文的间距。不要覆盖 pre 里的 token 颜色。 */
.sp-docBody > div :where(pre){
  margin:14px 0;padding:12px 14px;border-radius:10px;
  font:12.5px/1.7 var(--ds-font-family-code,ui-monospace,SFMono-Regular,Menlo,monospace);
  overflow:auto;tab-size:2;
  background:var(--dsw-alias-markdown-code-block,#f6f7f9);
  border:.5px solid var(--dsw-alias-border-l4,rgba(0,0,0,.08));
}
.sp-docBody > div :where(pre code){font:inherit;background:none;padding:0;border:none}
/* 代码块内的行内代码样式不要串进来（官方用 pre > code 选择器，这里显式复位）。 */
.sp-docBody > div :where(pre) :where(span){font:inherit}
/* 表格：斑马纹 + 表头底色，长表横滚不撑破正文。
   DOM 真相：官方渲染是 div.tableScroll.tableFill > table > thead/tbody > tr > td，
   第一列单元格的兄弟边框来自相邻单元格——所以「首列贴边」的观感来自单元格
   自身内边距被官方 .tableScroll td:first-child{padding-left:0} 归零。
   官方那条是 (0,2,0)，> div + :where() 只有 (0,1,2) 压不住，必须写成
   这里不再依赖官方类名：官方包是 CSS Module（类名哈希化），且不同版本类名
   不同，靠 .tableScroll/.tableFill 命中不可靠。直接按结构定位文档正文里的
   表格单元格，用 !important 压过官方 .tableScroll td:first-child 的归零。 */
.sp-docBody table{border-spacing:0}
.sp-docBody th:first-child,
.sp-docBody td:first-child{padding-left:20px !important}
.sp-docBody th:last-child,
.sp-docBody td:last-child{padding-right:20px !important}
.sp-docBody > div :where(tbody tr:nth-child(even)){background:color-mix(in srgb,var(--dsw-alias-label-primary,#000) 2%,transparent)}
.sp-docBody > div :where(hr){margin:22px 0;border:none;border-top:1px solid var(--dsw-alias-border-l4,rgba(0,0,0,.08))}
/* 行内代码：中性底 + 细描边，不用 accent 色（满屏蓝色会淹掉层级）。 */
.sp-docBody > div :where(:not(pre)>code){padding:1.5px 6px;border-radius:5px;font-size:.88em;background:color-mix(in srgb,var(--dsw-alias-label-primary,#000) 7%,transparent);border:.5px solid var(--dsw-alias-border-l4,rgba(0,0,0,.08))}
.sp-docBody > div :where(li)::marker{color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-dmetasep{color:var(--dsw-alias-label-tertiary,#78787f)}
.sp-ovsec{margin:16px 0 4px}
.sp-ovh{font-size:11.5px;font-weight:600;letter-spacing:.02em;color:var(--dsw-alias-label-tertiary,#78787f);margin-bottom:8px}
.sp-ticks{display:flex;align-items:center;gap:10px}
.sp-ticksbars{display:flex;flex-wrap:wrap;gap:3px}
.sp-tick{width:10px;height:10px;border-radius:3px;background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.1))}
.sp-tick.on{background:var(--dsw-alias-state-success-primary,#30d158)}
.sp-ticksn{font-size:11.5px;color:var(--dsw-alias-label-tertiary,#78787f);font-variant-numeric:tabular-nums}
.sp-chips{display:flex;flex-wrap:wrap;gap:6px}
.sp-chip{display:inline-block;max-width:100%;padding:3px 8px;border-radius:6px;font-size:11.5px;background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 6%,transparent);color:var(--dsw-alias-label-secondary,#a0a0a6);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-related{display:flex;align-items:center;gap:8px;padding:6px 10px;border-radius:8px;cursor:pointer}
.sp-related:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.06))}
.sp-relatedtitle{flex:1;min-width:0;font-size:12.5px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.sp-relatedmeta{flex:none;font-size:11px;color:var(--dsw-alias-label-tertiary,#78787f)}
/* 检查清单（implement.md 勾选项）：勾选态用 success 色，完成项降一档。 */
.sp-check{display:flex;align-items:flex-start;gap:8px;padding:4px 8px;font-size:12.5px;line-height:1.5}
.sp-checkbox{flex:none;width:14px;height:14px;margin-top:2px;border-radius:4px;border:1px solid var(--dsw-alias-border-l4,rgba(255,255,255,.24));display:inline-flex;align-items:center;justify-content:center;font-size:10px;color:var(--dsw-alias-state-success-primary,#30d158)}
.sp-check.done .sp-checkbox{background:color-mix(in srgb,var(--dsw-alias-state-success-primary,#30d158) 16%,transparent);border-color:transparent}
.sp-check.done .sp-checktext{color:var(--dsw-alias-label-tertiary,#78787f);text-decoration:line-through}
.sp-checklist{display:flex;flex-direction:column}
/* 会话行入口：行尾符文按钮（官方子席位），未命中 SpecRune 项目时不渲染。 */
.sp-rowAct{flex:none;display:inline-flex;align-items:center;justify-content:center;width:20px;height:20px;padding:0;border:none;border-radius:5px;background:transparent;color:var(--dsw-alias-label-tertiary,#78787f);cursor:pointer;transition:background .12s ease-out,color .12s ease-out,transform .1s ease-out}
.sp-rowAct:hover{background:var(--dsw-alias-interactive-bg-hover,rgba(255,255,255,.08));color:var(--dsw-alias-label-primary,#e8e8ea)}
.sp-rowAct:active{transform:scale(.94)}
.sp-rowAct:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:-1px}
/* 会话行首的常显符文：只做归属标记，不抢运行状态的层级。 */
.sp-lead{flex:none;display:inline-flex;align-items:center;color:var(--dsw-alias-label-tertiary,#78787f)}
/* ── 标题徽标（10-21）：SpecRune 字样后的版本戳 + 注入健康灯 ──
   材料纪律：徽标是浮动信息层，用半透明底 + 背景模糊 + 顶部高光边缘；页面本体
   不叠玻璃。层级纪律：版本是等宽小字（读者只扫一眼），注入灯是唯一带颜色的
   元素——颜色只用来表达状态，不用来装饰。
   兼容性：只用基线 CSS（color-mix / backdrop-filter / ::after），Electron 与
   各平台 WebView 同源；没有 @property、没有 :has。 */
.sp-brandname{flex:none}
/* no-drag：徽标长在 .sp-pageHeading 的拖拽区里，Windows 双击标题栏会被系统
   截成「最大化」，连点彩蛋的第 2 下就没了——与 .sp-actions 同理显式豁免。 */
.sp-brand{display:inline-flex;align-items:center;gap:6px;flex:none;-webkit-app-region:no-drag}
/* 类名必须独立：sp-badge 是面板既有的状态徽标（「当前会话任务」「✓ 已初始化」），
   复用它会把玻璃底、固定高度、flex 布局一起泄漏到那些位置。 */
.sp-brandchip{display:inline-flex;align-items:center;gap:6px;height:20px;padding:0 8px;border-radius:99px;font-size:11px;font-weight:550;letter-spacing:.015em;line-height:1;color:var(--dsw-alias-label-secondary,#a0a0a6);background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 6%,transparent);border:.5px solid color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 15%,transparent);box-shadow:inset 0 .5px 0 color-mix(in srgb,#fff 20%,transparent);backdrop-filter:blur(12px) saturate(160%);-webkit-backdrop-filter:blur(12px) saturate(160%);transition:background-color .18s ease-out,border-color .18s ease-out,box-shadow .18s ease-out,transform .18s ease-out;user-select:none}
.sp-brandchip:hover{background:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 11%,transparent);border-color:color-mix(in srgb,var(--dsw-alias-label-primary,#e8e8ea) 22%,transparent)}
.sp-ver{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:10.5px;letter-spacing:.01em;font-weight:500;font-variant-numeric:tabular-nums}
.sp-ver[data-empty]{color:var(--dsw-alias-label-tertiary,#78787f)}
/* 状态色走一个局部变量：圆点、悬停光晕、彩蛋闪光共用同一强调色，
   换状态只换变量，不用在每条规则里重复 data-state 选择器。 */
.sp-inj{--sp-inj-accent:var(--dsw-alias-state-success-primary,#30d158);padding:0 8px 0 7px;cursor:pointer;font:inherit;font-size:11px;font-weight:550;appearance:none;-webkit-appearance:none}
.sp-inj[data-state="partial"]{--sp-inj-accent:var(--dsw-alias-state-warn-primary,#ff9f0a)}
.sp-inj[data-state="wait"]{--sp-inj-accent:var(--dsw-alias-label-tertiary,#78787f)}
.sp-inj:hover{box-shadow:inset 0 .5px 0 color-mix(in srgb,#fff 20%,transparent),0 2px 10px color-mix(in srgb,var(--sp-inj-accent) 20%,transparent)}
.sp-inj:active{transform:scale(.97)}
.sp-inj:focus-visible{outline:var(--dsw-focus-ring-width,2px) solid var(--dsw-focus-ring-color,var(--dsw-alias-state-business-primary,#0a84ff));outline-offset:2px}
/* 状态点用 transform/opacity 做呼吸（合成层友好），不逐帧改 box-shadow。 */
.sp-injdot{position:relative;flex:none;width:6px;height:6px;border-radius:50%;background:var(--sp-inj-accent)}
.sp-injdot::after{content:"";position:absolute;inset:-2px;border-radius:50%;background:inherit;opacity:.45;animation:sp-breathe 2.4s ease-in-out infinite}
.sp-inj[data-state="partial"] .sp-injdot::after{animation-duration:1.2s}
.sp-inj[data-state="wait"] .sp-injdot::after{animation:none}
@keyframes sp-breathe{0%,100%{transform:scale(.6);opacity:.45}50%{transform:scale(1.3);opacity:0}}
/* 彩蛋反馈：第 5 次连点让徽标轻弹一下，与欢迎层重播同帧起跑。 */
.sp-inj[data-easter]{animation:sp-easter .7s cubic-bezier(.22,.8,.24,1)}
@keyframes sp-easter{0%{transform:scale(1)}35%{transform:scale(1.12)}70%{transform:scale(.97)}100%{transform:scale(1)}}
@media (prefers-reduced-motion: reduce){
  .sp-injdot::after{animation:none}
  .sp-inj[data-easter]{animation:none}
  .sp-brandchip{transition:none}
}
`;
      document.head.appendChild(st);
    }

    // ── 图标：仅面板徽标与空态插画自绘，其余全用官方 Icon（与官方磅数一致）──
    const RuneGlyph = (props) =>
      h("svg", { width: (props && props.size) || 16, height: (props && props.size) || 16, viewBox: "0 0 16 16", fill: "none", "aria-hidden": "true" },
        h("circle", { cx: 8, cy: 8, r: 6, stroke: "currentColor", strokeWidth: 1.3 }),
        h("path", { d: "M8 4.8v6.4M5.4 7.2h5.2", stroke: "currentColor", strokeWidth: 1.3, strokeLinecap: "round" }));
    const DocArt = () =>
      h("svg", { width: 34, height: 34, viewBox: "0 0 16 16", fill: "none", "aria-hidden": "true" },
        h("path", { d: "M4 2h5l3 3v9H4z", stroke: "currentColor", strokeWidth: 1, strokeLinejoin: "round" }),
        h("path", { d: "M6 7h4M6 9.5h4", stroke: "currentColor", strokeWidth: 1, strokeLinecap: "round" }));
    // 卡头「−」：官方图库没有减号，按 IconPlusOutlineRegular 的同款几何
    // （16 视窗、1px 描边、currentColor）只留横笔，视觉重量与旁边的「＋」一致。
    const IconMinusOutlineRegular = (props) =>
      h("svg", { width: (props && props.size) || 13, height: (props && props.size) || 13,
        viewBox: "0 0 16 16", fill: "none", "aria-hidden": "true", strokeWidth: 1 },
        h("path", { d: "M2 8H14", stroke: "currentColor" }));
    const IconRuneDot = (props) =>
      h("svg", { width: (props && props.size) || 13, height: (props && props.size) || 13,
        viewBox: "0 0 16 16", fill: "none", "aria-hidden": "true" },
        h("circle", { cx: 8, cy: 8, r: 5.2, fill: "currentColor" }));
    // 卡头「↑」升级：官方图库没有托盘上传，按 IconMinus 的同款几何
    // （16 视窗、1px 描边、currentColor）画向上箭头 + 底座——语义是
    // 「把项目文件抬到 CLI 当前版本」，只挂在可升级的卡头上。
    const IconUpgradeOutlineRegular = (props) =>
      h("svg", { width: (props && props.size) || 13, height: (props && props.size) || 13,
        viewBox: "0 0 16 16", fill: "none", "aria-hidden": "true", strokeWidth: 1 },
        h("path", { d: "M8 11V3.5M4.8 6.5 8 3.3l3.2 3.2", stroke: "currentColor", strokeLinecap: "round", strokeLinejoin: "round" }),
        h("path", { d: "M3 13h10", stroke: "currentColor", strokeLinecap: "round" }));

    const STATUS_LABEL = { planning: "规划", in_progress: "进行中", completed: "已完成", canceled: "已取消" };

    // 跨席位的最小状态：左栏（sidebar.workspaces）点任务行 → 主区（main）显示详情。
    // 两个席位是两个独立的 slot 注册，没有共同的 React 祖先，所以用模块级订阅。
    const viewStore = {
      value: null,
      listeners: new Set(),
      set(v) { this.value = v; this.listeners.forEach((f) => f(v)); },
      subscribe(f) { this.listeners.add(f); return () => this.listeners.delete(f); },
    };

    // 注入健康：apply() 里各席位注册的结果 + 软依赖服务是否就绪。标题徽标读它，
    // 用户因此能一眼看出「插件是不是完整注入了宿主」——席位没注上时面板照样
    // 渲染（软失败），但少了侧栏入口/欢迎层这些部件，光看界面看不出来。
    // 键只增不改：后到的回调不能把先到的结果覆盖掉。
    const injectionStore = {
      value: { slotsReady: false, slots: {}, services: {} },
      listeners: new Set(),
      set(fn) { this.value = fn(this.value); this.listeners.forEach((f) => f(this.value)); },
      subscribe(f) { this.listeners.add(f); return () => this.listeners.delete(f); },
    };

    // 首启画面的重播通道：彩蛋（连点注入状态 5 次）与 AppWelcome 之间唯一的线。
    // AppWelcome 注册在 shell.overlay，和标题徽标不在同一 React 树，只能走订阅。
    const introStore = {
      listeners: new Set(),
      replay() { this.listeners.forEach((f) => f()); },
      subscribe(f) { this.listeners.add(f); return () => this.listeners.delete(f); },
    };

    // 版本缓存：面板标题每次回到列表视图都会重挂载，别每次都 spawn 一次 CLI。
    // 只缓存成功结果——CLI 暂时不可用时下次挂载还会重试。
    let versionCache = null;
    const loadVersion = () => versionCache
      ? Promise.resolve(versionCache)
      : api.get("/specrune/version").then((d) => {
        if (d && !d.error && (d.cli || d.panel)) versionCache = d;
        return d;
      });

    // slots 服务的模块级引用。左栏组件要用它读「官方那条注册」，
    // 而注册时**必须传组件本体**：包装成箭头函数会让「排除自己」的判等失效，
    // 于是自己渲染自己（实测：左栏套娃 5 层）。
    let slotsRef = null;
    // 会话与布局服务：会话行动作按钮要据此判断「这个会话的目录是不是 SpecRune 项目」，
    // 以及点开后把主区切到 SpecRune 面板。
    let sessionsRef = null;
    let layoutRef = null;
    // uiWorkspace 提供 pickDirectory()：调系统自带的目录选择器（macOS 的
    // Finder 对话框 / Windows 的资源管理器）。自己画目录树既难看又只能看
    // 不能建、不能拖、不能访问网络位置，原生对话框这些全都有。
    let uiWorkspaceRef = null;

    /**
     * 读一个会话的工作目录。
     *
     * 会话行子席位只给 sessionId，目录得自己查。字段名在宿主版本间可能变，
     * 所以按已知形状逐个试，取不到就返回 undefined（按钮不渲染，而不是报错）。
     */
    function sessionCwd(sessionId) {
      try {
        const snap = sessionsRef?.list?.getSnapshot?.();
        const row = snap?.byId?.[sessionId];
        return row?.cwd || row?.header?.cwd || undefined;
      } catch {
        return undefined;
      }
    }

    /**
     * 点击时用的**异步**解析。
     *
     * 查表要走 fetch，第一次点击时缓存
     * 还空着。
     * 这里 await 查表。
     */
    async function resolveSessionTask(sessionId, repo) {
      if (sessionTaskCache.has(sessionId)) return sessionTaskCache.get(sessionId);
      try {
        const d = await api.sessionTask(repo, sessionId);
        const ref = d && d.entry && d.entry.taskRef;
        const value = typeof ref === "string" && ref ? ref : null;
        sessionTaskCache.set(sessionId, value);
        return value;
      } catch {
        sessionTaskCache.set(sessionId, null);
        return null;
      }
    }

    function taskRefOfSession(sessionId, repo) {
      // 权威来源：SpecRune CLI 的会话文件（.specrune/.runtime/sessions/
      // dsh_<sessionId>.json 的 current_task），由 task start/finish 维护。
      // 不可靠的标题匹配只做兜底。
      const cached = sessionTaskCache.get(sessionId);
      if (cached !== undefined) return cached;
      api.sessionTask(repo, sessionId)
        .then((d) => {
          const ref = d && d.entry && d.entry.taskRef;
          sessionTaskCache.set(sessionId, typeof ref === "string" && ref ? ref : null);
        })
        .catch(() => { sessionTaskCache.set(sessionId, null); });
      // 查表还没回来（首次渲染）：先用标题兜底，下一次渲染就是精确值。
      return taskRefByTitle(sessionId);
    }

    /** 兜底：拿不到会话任务指针时，用标题启发式猜（命中率不高，仅救急）。 */
    function taskRefByTitle(sessionId) {
      try {
        const row = sessionsRef?.list?.getSnapshot?.()?.byId?.[sessionId];
        const direct = row?.task || row?.taskRef || row?.header?.task || row?.header?.taskRef || row?.taskId;
        if (typeof direct === "string" && direct) return direct;
        // 会话标题：宿主实际字段是 displayTitle（session-reference 类型定义
        // SessionReferenceCandidate.displayTitle），title/label 是兼容兜底。
        const title = String(
          row?.displayTitle || row?.title || row?.label || row?.header?.displayTitle || row?.header?.title || "",
        );
        // SpecRune 会话标题常是任务标题（「SpecRune 工作区重构界面」），不含目录名，
        // 所以匹配要宽：先找 `MM-DD-slug` 形态，找不到再用标题去任务清单里做包含匹配。
        const m = title.match(/(\d{2}-\d{2}-[a-z0-9][a-z0-9-]*)/i);
        if (m) return m[1];
        if (title && Array.isArray(projectsCache.data?.taskIndex)) {
          const hit = projectsCache.data.taskIndex.find((x) => x.title && title.includes(x.title));
          if (hit) return hit.dir;
        }
      } catch { /* 宿主无该字段：退列表 */ }
      return null;
    }

    /** 切到 SpecRune 主区面板（官方 layout 服务的面板切换）。 */
    function focusPanel() {
      try {
        layoutRef?.selectPanel?.(PANEL_ID);
      } catch (err) {
        console.error("[specrune] 切换面板失败：", err);
      }
    }


    // implement.md 勾选行解析：逐条
    // {checked, text}；缩进续行并入上一条，``` 围栏内的缩进不算续文。
    function parseChecklist(md) {
      const out = [];
      let fence = false;
      for (const line of String(md || "").replace(/\r/g, "").split("\n")) {
        if (/^\s*```/.test(line)) { fence = !fence; continue; }
        const m = line.match(/^\s*[-*+]\s+\[([ xX])\]\s?(.*)$/);
        if (m) out.push({ checked: m[1].toLowerCase() === "x", text: m[2].trim() });
        else if (!fence && out.length && /^\s+\S/.test(line)) out[out.length - 1].text += " " + line.trim();
      }
      return out;
    }

    // 规范引用：点击路径就地展开全文（1MiB 截断与产物文档同口径）。
    // open/onToggle 受控：任务详情的「返回」要知道当前是否有展开的规范，
    // 有就先收起（返回上一级），没有才退回列表。
    function SpecRef({ repo, path, open, onToggle }) {
      const [state, setState] = useState(null);
      useEffect(() => {
        if (!open || state) return;
        let alive = true;
        setState({ loading: true });
        api.spec(repo, path)
          .then((d) => alive && setState(d.error ? { error: d.error } : { data: d }))
          .catch((e) => alive && setState({ error: String(e?.message || e) }));
        return () => { alive = false; };
      }, [open, repo, path]);
      // 文件名为主、目录为次：长路径不把整行撑成等宽文字墙（apple-design
      // §15 排版层级）；展开后头部给完整路径 + 「收起」返回上一级。
      const name = path.split("/").pop();
      const dir = path.slice(0, Math.max(0, path.length - name.length - 1));
      return h("div", { className: "sp-spec" + (open ? " open" : "") },
        h("div", { className: "sp-spechead", role: "button", tabIndex: 0,
          "aria-expanded": String(open),
          onClick: onToggle,
          onKeyDown: (e) => e.key === "Enter" && onToggle() },
          h("span", { className: "sp-grpchev" + (open ? " open" : "") }, "▸"),
          h("span", { className: "sp-specname" }, name),
          h(Tooltip, { portal: true, label: dir, side: "bottom", disabled: !dir },
            h("span", { className: "sp-specdir" }, dir))),
        open && h("div", { className: "sp-specbody" },
          h("div", { className: "sp-specbodyhead" },
            h(Tooltip, { portal: true, label: path, side: "bottom" },
              h("span", { className: "sp-specpath" }, path)),
            h(Button, { variant: "ghost", size: "sm", onClick: onToggle }, "收起")),
          state?.loading && h("div", { className: "sp-note" }, "加载中…"),
          state?.error && h("div", { className: "sp-err" }, state.error),
          state?.data && h(MarkdownText, { text: state.data.content, labels: MD_LABELS }),
          state?.data?.truncated && h("div", { className: "sp-note" },
            `已截断：原始 ${state.data.bytes} 字节`)));
    }

    // tab 由页面级持有：标签条在页面 header 里渲染，若 tab 状态住在
    // 本组件内部，点标签只改了 header 的回调、正文读不到新值——表现为
    // 「点了没反应」。状态上提后 header 与正文读同一份。
    function TaskDetail({ repo, taskRef, siblings = [], onOpenTask, onBack, onGoBack, tab, onTab, sortDesc, onSortDesc }) {
      const [state, setState] = useState({ loading: true });
      // 当前展开的规范路径（同屏只展开一个）；「返回」优先收起它。
      const [openSpec, setOpenSpec] = useState("");
      // 调研清单里当前展开的文件。`undefined` = 还没点过（默认展开第一份），
      // `""` = 用户主动全部收起——两者必须区分，否则第一份永远收不起来。
      const [openResearchName, setOpenResearchName] = useState(undefined);
      // 记录清单里当前展开的文件，语义同 openResearchName。
      const [openRecordName, setOpenRecordName] = useState(undefined);
      useEffect(() => {
        let alive = true;
        setState({ loading: true });
        onTab("overview");
        setOpenSpec("");
        api.task(repo, taskRef)
          .then((d) => alive && (d.error ? setState({ error: d }) : setState({ data: d })))
          .catch((e) => alive && setState({ error: { error: String(e?.message || e) } }));
        return () => { alive = false; };
      }, [repo, taskRef]);

      // 三种状态都返回同一个形状 {head, body}：加载/失败时头部照样给返回钮，
      // 否则页面顶部会空一块。
      if (state.loading) return {
        head: h("div", { className: "sp-dhead" },
          h("div", { className: "sp-dheadTop" },
            h(Button, { variant: "ghost", size: "sm", className: "sp-back",
              icon: h(IconChevronLeftOutlineRegular, { size: 13 }), onClick: onBack }, "返回"))),
        body: h("div", { className: "sp-note", style: { padding: "40px 0" } }, "加载中…"),
      };
      if (state.error) return {
        head: h("div", { className: "sp-dhead" },
          h("div", { className: "sp-dheadTop" },
            h(Button, { variant: "ghost", size: "sm", className: "sp-back",
              icon: h(IconChevronLeftOutlineRegular, { size: 13 }), onClick: onBack }, "返回"))),
        body: h("p", { className: "sp-err" }, "加载失败：", state.error.error || "?"),
      };
      const t = state.data;
      const ctx = t.context || { implement: [], check: [] };
      const docs = t.docs || {};
      // 精确时间（宿主从文件系统取）：记录维度里 record.md 的展示时间取自它。
      const times = t.times || {};
      // 调研维度：research.md 单文件或 research/ 目录（多份报告）任一存在即出现。
      const researchFiles = t.researchFiles || [];
      // 记录维度：匹配到的会话记录；record.md 存在时也进同一清单。
      const sessionRecords = t.sessionRecords || [];
      const docKeys = DOC_ORDER.filter((k) => docs[k]
        || (k === "research" && researchFiles.length > 0)
        || (k === "record" && sessionRecords.length > 0));
      // 兜底：选中维度若在当前任务里没有对应文档（切换任务后残留），回概览。
      const activeTab = tab === "overview" || docKeys.includes(tab) ? tab : "overview";
      const goBack = () => { if (openSpec) setOpenSpec(""); else (onGoBack ? onGoBack() : onBack()); };
      const refsOf = (x) => x?.specRefs || [];
      // 关联任务：同项目内共享至少一条规范引用的其他任务（活跃 + 归档）。
      const related = (siblings || []).filter((s) =>
        s.dir !== t.dir && refsOf(s).some((p) => refsOf(t).includes(p)));
      // 检查清单（implement.md 勾选项）与子任务进度。
      const checks = parseChecklist(docs.implement?.content);
      const checked = checks.filter((c) => c.checked).length;
      const childTotal = t.children?.length || 0;
      // 进度来源：有子任务用子任务，否则用 implement 勾选。
      const progress = childTotal > 0
        ? { label: "子任务", done: t.childDone || 0, total: childTotal }
        : checks.length > 0 ? { label: "implement 清单", done: checked, total: checks.length } : null;
      const ctxRows = [...(ctx.implement || []), ...(ctx.check || [])];
      const metaBits = [
        t.priority,
        STATUS_LABEL[t.status] || t.status,
        t.assignee && "@" + t.assignee,
        t.package,
        t.createdAt && "创建 " + t.createdAt,
        t.completedAt && "完成 " + t.completedAt,
        childTotal > 0 && `子任务 ${t.childDone || 0}/${childTotal}`,
      ].filter(Boolean);
      // 详情页正文不自带一条
      // 工具条，头部一行放「返回 + 标题 + 维度标签 + 元信息」，正文整宽阅读。
      // 头部（返回 + 标题 + 元信息 + 维度标签）在这里就地构造，作为 children
      // 交给页面级渲染（把这些值写进 ref 让页面读，页面在
      // 渲染期读到的是上一帧的值——冷启动首帧读到 null（标签整条不显示），
      // 切标签时滑块与正文错开一格。子组件产出的元素随自身渲染一起更新，
      // 父子两处天然读同一份状态。）
      const keys = [{ value: "overview", label: "概览" }].concat(docKeys.map((k) => ({ value: k, label: DOC_LABEL[k] })));
      const head = h("div", { className: "sp-dhead" },
        h("div", { className: "sp-dheadTop" },
          h(Button, { variant: "ghost", size: "sm", className: "sp-back",
            icon: h(IconChevronLeftOutlineRegular, { size: 13 }), onClick: goBack }, "返回"),
          h(Tooltip, { portal: true, label: t.title, side: "bottom" },
            h("h1", { className: "sp-dheadTitle" }, t.title)),
          t.active && h("span", { className: "sp-badge ok" }, "当前会话任务")),
        metaBits.length > 0 && h("div", { className: "sp-dmeta" },
          metaBits.map((b, i) => h(Fragment, { key: i },
            i > 0 && h("span", { className: "sp-dmetasep" }, "·"), h("span", null, b)))),
        keys.length > 1 && h("div", { className: "sp-detailtabs" },
          h(SegmentedControl, {
            id: "sp-detail-tab", value: activeTab, label: "任务详情维度",
            onChange: (v) => {
              // 值校验：官方控件用 options.findIndex(value) 定位滑块与「是否当前项」，
              // 选中值不在集合里时得 -1，点击会整体错位一格。
              const ok = v === "overview" || docKeys.includes(v);
              onTab(ok ? v : "overview");
              setOpenSpec("");
            },
            options: keys,
          })));
      // 概览与文档 tab 同构：内容坐同一层材质框（概览也要有外框，四个维度视觉一致）。
      const overview = h("div", { className: "sp-docBody" },
        progress && h("div", { className: "sp-ovsec" },
          h("div", { className: "sp-ovh" }, `进度 · ${progress.label}`),
          h("div", { className: "sp-ticks" },
            h("span", { className: "sp-ticksbars" },
              Array.from({ length: progress.total }, (_, i) =>
                h("span", { key: i, className: "sp-tick" + (i < progress.done ? " on" : "") }))),
            h("span", { className: "sp-ticksn" }, `${progress.done} / ${progress.total}`))),
        // 检查清单（概览内）：恒显示，空态如实说明。
        h("div", { className: "sp-ovsec" },
          h("div", { className: "sp-ovh" }, `检查清单 · ${checks.length ? `${checked}/${checks.length}` : "无"}`),
          checks.length === 0
            ? h("div", { className: "sp-note" }, "无检查清单（implement.md 无勾选项）")
            : h("div", { className: "sp-checklist" },
                checks.map((c, i) => h("div", { key: i, className: "sp-check" + (c.checked ? " done" : "") },
                  h("span", { className: "sp-checkbox" }, c.checked ? "✓" : ""),
                  h("span", { className: "sp-checktext" }, c.text))))),
        h("div", { className: "sp-ovsec" },
          h("div", { className: "sp-ovh" }, `上下文 · ${ctxRows.length || t.contextCount || 0}`),
          h("div", { className: "sp-chips" },
            ctxRows.length === 0
              ? h("span", { className: "sp-note" }, "无上下文记录")
              : ctxRows.map((c, i) => h(Tooltip, { portal: true, key: i, label: c.reason || "", side: "bottom", maxWidth: 320, disabled: !c.reason },
                  h("span", { className: "sp-chip mono" },
                    c.file || "（示例）"))))),
        h("div", { className: "sp-ovsec" },
          h("div", { className: "sp-ovh" }, "关联"),
          h("div", { className: "sp-ctxh" }, "规范引用"),
          t.specRefs?.length > 0
            ? t.specRefs.map((p) => h(SpecRef, {
                key: p, repo, path: p,
                open: openSpec === p,
                onToggle: () => setOpenSpec(openSpec === p ? "" : p),
              }))
            : h("div", { className: "sp-note" }, "没有规范引用"),
          related.length > 0 && h("div", { className: "sp-ctxh", style: { marginTop: 12 } }, "共享规范的任务"),
          related.map((s) => {
            const ref = s.archiveMonth ? `archive/${s.archiveMonth}/${s.dir}` : s.dir;
            return h("div", { key: ref, className: "sp-related", role: "button", tabIndex: 0,
              onClick: () => onOpenTask && onOpenTask(ref),
              onKeyDown: (e) => e.key === "Enter" && onOpenTask && onOpenTask(ref) },
              h("span", { className: "sp-dot " + s.status }),
              h("span", { className: "sp-stlabel " + s.status }, STATUS_LABEL[s.status] || s.status),
              h("span", { className: "sp-relatedtitle" }, s.title),
              h("span", { className: "sp-relatedmeta" }, s.dir));
          })),
        t.worktreePath && h("div", { className: "sp-ovsec" },
          h("div", { className: "sp-ovh" }, "worktree"),
          h("button", { className: "sp-link sp-wt", onClick: () => api.open(repo, t.worktreePath).catch(() => {}) },
            t.worktreePath, " ", h("span", { className: "sp-rmeta" }, "打开"))));
      const docBody = activeTab !== "overview" && docs[activeTab] && h("div", { className: "sp-ovsec" },
        h("div", { className: "sp-docBody" },
          h(MarkdownText, { text: docs[activeTab].content, labels: MD_LABELS })),
        docs[activeTab].truncated && h("div", { className: "sp-note" },
          `已截断：原始 ${docs[activeTab].bytes} 字节，仅显示前 1 MiB`));
      // 调研维度：先列文件清单（宿主已按 mtime 从晚到早排好），
      // 点哪份展开哪份；同屏只展开一份，默认展开第一份。单文件 research.md 也走
      // 同一个视图（清单只有一项），两种形态视觉一致。
      const researchItems = researchFiles.length > 0
        ? researchFiles
        : (docs.research ? [{ name: "research.md", at: "", content: docs.research.content, bytes: docs.research.bytes, truncated: docs.research.truncated }] : []);
      const openResearch = openResearchName === undefined
        ? ((researchItems[0] && researchItems[0].name) || "")
        : openResearchName;
      // 调研清单排序：与工作流同一开关，默认从晚到早。
      const researchSorted = researchItems.slice().sort((a, b) => {
        const ka = String(a.at || "");
        const kb = String(b.at || "");
        if (ka === kb) return String(a.name).localeCompare(String(b.name)) * (sortDesc ? -1 : 1);
        return (ka < kb ? -1 : 1) * (sortDesc ? -1 : 1);
      });
      const researchBody = activeTab === "research" && h("div", { className: "sp-ovsec" },
        h("div", { className: "sp-researchHead2" },
          h("span", null, "调研报告"),
          h("span", { className: "sp-seccount" }, String(researchItems.length)),
          h(Tooltip, { portal: true, label: sortDesc ? "当前：从晚到早——点击改为从早到晚" : "当前：从早到晚——点击改为从晚到早", side: "bottom" },
            h("button", { type: "button", className: "sp-sort", role: "switch",
              "aria-checked": String(sortDesc),
              onClick: () => onSortDesc(!sortDesc) },
            h("span", null, sortDesc ? "从晚到早" : "从早到晚"),
            h("span", { className: "sp-sortchev" }, sortDesc ? "↓" : "↑")))),
        h("div", { className: "sp-research" },
          researchSorted.map((f) => {
            const open = f.name === openResearch;
            return h("div", { key: f.name, className: "sp-researchItem" + (open ? " open" : "") },
              h("div", { className: "sp-researchHead", role: "button", tabIndex: 0,
                "aria-expanded": String(open),
                onClick: () => setOpenResearchName(open ? "" : f.name),
                onKeyDown: (e) => e.key === "Enter" && setOpenResearchName(open ? "" : f.name) },
                h("span", { className: "sp-grpchev" + (open ? " open" : "") },
                  h(IconChevronRightOutlineRegular, { size: 11 })),
                h("span", { className: "sp-researchName" }, f.name),
                f.at && h(Tooltip, { portal: true, label: "最后修改", side: "bottom" },
                  h("span", { className: "sp-researchAt" }, f.at)),
                h("span", { className: "sp-researchBytes" }, `${Math.max(1, Math.round((f.bytes || 0) / 1024))} KB`)),
              open && h("div", { className: "sp-docBody sp-researchDoc" },
                h(MarkdownText, { text: f.content, labels: MD_LABELS }),
                f.truncated && h("div", { className: "sp-note" }, `已截断：原始 ${f.bytes} 字节，仅显示前 1 MiB`)));
          })));
      // 记录维度：sessionRecords 已由宿主按文件名（UTC 时间戳）倒序；
      // record.md 作为历史兼容项固定附在清单末尾，不按 mtime 重排，默认展开
      // 第一项。结构/样式完全复用调研清单，不另加 CSS。
      const recordItems = sessionRecords.slice();
      if (docs.record) {
        recordItems.push({
          name: "record.md",
          at: (times.files && times.files.record) || "",
          content: docs.record.content,
          bytes: docs.record.bytes,
          truncated: docs.record.truncated,
        });
      }
      const openRecord = openRecordName === undefined
        ? ((recordItems[0] && recordItems[0].name) || "")
        : openRecordName;
      const recordBody = activeTab === "record" && h("div", { className: "sp-ovsec" },
        h("div", { className: "sp-researchHead2" },
          h("span", null, "记录"),
          h("span", { className: "sp-seccount" }, String(recordItems.length))),
        h("div", { className: "sp-research" },
          recordItems.map((f) => {
            const open = f.name === openRecord;
            return h("div", { key: f.name, className: "sp-researchItem" + (open ? " open" : "") },
              h("div", { className: "sp-researchHead", role: "button", tabIndex: 0,
                "aria-expanded": String(open),
                onClick: () => setOpenRecordName(open ? "" : f.name),
                onKeyDown: (e) => e.key === "Enter" && setOpenRecordName(open ? "" : f.name) },
                h("span", { className: "sp-grpchev" + (open ? " open" : "") },
                  h(IconChevronRightOutlineRegular, { size: 11 })),
                h("span", { className: "sp-researchName" }, f.name),
                f.at && h(Tooltip, { portal: true, label: "最后修改", side: "bottom" },
                  h("span", { className: "sp-researchAt" }, f.at)),
                h("span", { className: "sp-researchBytes" }, `${Math.max(1, Math.round((f.bytes || 0) / 1024))} KB`)),
              open && h("div", { className: "sp-docBody sp-researchDoc" },
                (f.meta && (f.meta.title || f.meta.status || f.meta.created || f.meta.branch)) &&
                  h("div", { className: "sp-note" },
                    [f.meta.title, f.meta.status, f.meta.created, f.meta.branch].filter(Boolean).join(" · ")),
                h(MarkdownText, { text: f.body || f.content, labels: MD_LABELS }),
                f.truncated && h("div", { className: "sp-note" }, `已截断：原始 ${f.bytes} 字节，仅显示前 1 MiB`)));
          })));
      return {
        head,
        body: activeTab === "overview" ? overview : activeTab === "research" ? researchBody : activeTab === "record" ? recordBody : docBody,
      };
    }

    /**
     * 渲染任务详情并**立即**取回 {head, body}。
     *
     * 为什么要这样绕：头部（返回 + 标题 + 维度标签）要跟正文同帧更新，而
     * 父组件拿不到子组件的返回值——`h(TaskDetail, …)` 只是创建元素，
     * `detail.head` 读到 undefined，头部整块不渲染。直接调用组件函数拿返回值。
     *
     * 安全性：TaskDetail 渲染期只做纯计算（`api.task` 在 useEffect 里），
     * 没有其它副作用，直接调用不会破坏 React 语义；代价是详情页不参与
     * 组件树 diff（每次重渲染整体重建），文档阅读页这个量级可以接受。
     */
    function renderTaskDetail(props) {
      return TaskDetail(props);
    }

    /** 包装组件：页面把 `renderTaskDetail` 的返回值当元素渲染（函数组件返回
     *  {head, body} 会被 React 直接丢弃，所以必须由真正的组件去持有状态）。 */
    function TaskDetailView(props) {
      const r = renderTaskDetail(props);
      return h(Fragment, null, r.head, r.body);
    }

    /** 互跳落点：把卡内右栏（工作流）滚进视野——窄布局下两栏上下叠，需要它。 */
    function scrollFlowIntoView(repo) {
      requestAnimationFrame(() => {
        const el = document.querySelector(`[data-sp-flow="${CSS.escape(repo)}"]`);
        if (el) el.scrollIntoView({ block: "nearest", behavior: "smooth" });
      });
    }

    // ── 卡体：左栏工作树、右栏工作流，中间可拖分隔线 ──
    // 两栏同住一张卡：分支与任务的对应关系横向摆在一起（⎇ 徽标与同名分支行
    // 在同一水平线上）。窄于 720px 由容器查询改上下两段。
    // arcOpen / openMonths / highlight 由页面级持有：进任务详情再返回，
    // 展开区不重建，归档折叠与互跳高亮保持原样。组件内部只留瞬时态（菜单、
    // busy、提示），它们本来就不该跨视图保留。
    function ProjectExpand({ repo, tasksState, wt, reload, onOpenTask, composer, setComposer, ensureOpen,
      arcOpen, setArcOpen, openMonths, setOpenMonths, highlight, setHighlight,
      collapsedTasks, setCollapsedTasks, sortDesc, setSortDesc, wtTasksBy }) {
      // 分支任务合并：worktree 上的任务并进主检出
      // 列表——主检出权威（同 dir 只显示主检出行），分支补缺。补 worktreePath
      // 让行内 ⎇ 徽标自动出现；_wtRepo 让详情从 worktree 目录读正文。
      const mergeBranchTasks = (main, key) => {
        const linked = (wt.wts?.data?.worktrees || []).filter((w) => !w.main && !w.detached && w.path);
        if (!linked.length) return main;
        const seen = new Set(main.map((t) => t.dir));
        const extra = [];
        for (const w of linked) {
          const st = wtTasksBy?.[w.path]?.data;
          if (!st) continue;
          for (const t of st[key] || []) {
            if (seen.has(t.dir)) continue;
            seen.add(t.dir);
            extra.push({ ...t, worktreePath: t.worktreePath || w.path, _wtRepo: w.path });
          }
        }
        return extra.length ? [...main, ...extra] : main;
      };
      const tasks = mergeBranchTasks(tasksState?.data?.tasks || [], "tasks");
      const archive = mergeBranchTasks(tasksState?.data?.archive || [], "archive");
      const wtRows = wt.wts?.data?.worktrees || [];
      const branchCount = wtRows.length || (wt.refs || []).length;
      const toggleIn = (setter, key) => setter((cur) => {
        const next = new Set(cur);
        if (next.has(key)) next.delete(key); else next.add(key);
        return next;
      });
      // 跳回工作树：展开卡 + 记高亮（WtTree 自己滚到该行）。
      const jumpTree = (path) => { ensureOpen(); setHighlight({ path, at: Date.now() }); };
      // #region task-time-pure
      // 任务时间统一取 task.json 的业务日期：活跃任务按 createdAt，归档任务按
      // completedAt（缺失回退 createdAt）。文件系统 birthtime/mtime 不参与任务
      // 时间的显示与排序——复制、迁移、git checkout 都会重置它们（实测归档
      // 行 44% 跨月、大量同秒聚簇）；CLI 的 createdAt/completedAt 只有日期，
      // 日期级就是任务事实的精度上限。
      const taskTimeDay = (value) => {
        const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(String(value || "").trim());
        if (!m) return "";
        const date = new Date(+m[1], +m[2] - 1, +m[3]);
        return date.getFullYear() === +m[1] && date.getMonth() === +m[2] - 1 && date.getDate() === +m[3]
          ? `${m[1]}-${m[2]}-${m[3]}` : "";
      };
      const taskTimeDate = (t, archived) => archived
        ? (taskTimeDay(t.completedAt) || taskTimeDay(t.createdAt))
        : taskTimeDay(t.createdAt);
      const taskTimeLabel = (t, archived) => {
        const created = taskTimeDay(t.createdAt);
        if (!archived) return created ? "创建 " + created : "创建 —";
        const completed = taskTimeDay(t.completedAt);
        return "创建 " + (created || "—") + " · 完成 " + (completed || "—");
      };
      const taskTimeTip = (t, archived) => {
        const created = taskTimeDay(t.createdAt);
        if (!archived) return created ? "创建于 " + created : "创建日期缺失";
        const completed = taskTimeDay(t.completedAt);
        return "创建于 " + (created || "—") + "；" + (completed ? "完成于 " + completed : "完成日期缺失");
      };
      const taskTimeValue = (t, archived) => {
        const value = taskTimeDate(t, archived);
        if (!value) return Number.NaN;
        const [y, mo, d] = value.split("-").map(Number);
        // taskTimeDay 已校验过日期合法性，这里只做本地零点毫秒化。
        return new Date(y, mo - 1, d).getTime();
      };
      const compareTaskTime = (a, b, archived, dirMul) => {
        const ka = taskTimeValue(a, archived);
        const kb = taskTimeValue(b, archived);
        const aNaN = Number.isNaN(ka);
        const bNaN = Number.isNaN(kb);
        // 没有时间的排最后（无论升降序），它们之间按目录名稳定排列。
        if (aNaN || bNaN) {
          if (aNaN && bNaN) return String(a.dir).localeCompare(String(b.dir));
          return aNaN ? 1 : -1;
        }
        // 同日期按目录名升序固定，不随方向翻转——切换方向时同值组不跳动。
        if (ka === kb) return String(a.dir).localeCompare(String(b.dir));
        return (ka < kb ? -1 : 1) * dirMul;
      };
      // #endregion task-time-pure
      // 子任务关系：TaskSummary 带 children（子目录名列表）与 parent。
      // 活跃列表按 parent 收成树——有子的任务行前给折叠箭头，子行缩进一级；
      // 子任务本身仍是一行（可点进详情）。没有父子关系的任务保持平铺。
      const kidsOf = new Map();
      for (const t of tasks) {
        const p = t.parent && tasks.some((x) => x.dir === t.parent) ? t.parent : null;
        if (!p) continue;
        if (!kidsOf.has(p)) kidsOf.set(p, []);
        kidsOf.get(p).push(t);
      }
      const isChild = new Set([...kidsOf.values()].flat().map((t) => t.dir));
      // 默认从晚到早，可切「从早到晚」。同一套比较器
      // 用于活跃、子任务与归档——子任务排序后父行的「完成数」仍按全量算。
      const dirMul = sortDesc ? -1 : 1;
      const byTime = (archived) => (a, b) => compareTaskTime(a, b, archived, dirMul);
      // 归档专用比较器：先按 archiveMonth 排（方向跟开关走），同月内按完成日期。
      const byTimeForArchive = (a, b) => {
        const ma = String(a.archiveMonth || "");
        const mb = String(b.archiveMonth || "");
        if (ma !== mb) return (ma < mb ? -1 : 1) * dirMul;
        return byTime(true)(a, b);
      };
      // 归档分组：月份按开关方向排，**组内同样按完成日期排**。
      const archiveGroups = [];
      const archSorted = [...archive].sort(byTimeForArchive);
      for (const t of archSorted) {
        const month = t.archiveMonth || "更早";
        const last = archiveGroups[archiveGroups.length - 1];
        if (!last || last.month !== month) archiveGroups.push({ month, items: [t] });
        else last.items.push(t);
      }
      const topTasks = tasks.filter((t) => !isChild.has(t.dir)).sort(byTime(false));
      for (const [k, arr] of kidsOf) kidsOf.set(k, arr.slice().sort(byTime(false)));
      const collapsedKids = collapsedTasks; // Set<dir>，页面级持久
      const toggleKids = (dir) => setCollapsedTasks((cur) => {
        const next = new Set(cur);
        if (next.has(dir)) next.delete(dir); else next.add(dir);
        return next;
      });
      // taskRow 渲染一行（含其子行递归）。kidsMap 是「dir → 子任务数组」的
      // 来源映射：活跃列表与归档各自建树（归档月组内也要
      // 树形显示，与活跃侧同交互——父行折叠箭头 + 子行缩进，默认展开）。
      const taskRow = (t, ref, depth = 0, kidsMap = kidsOf) => {
        // worktreePath 命中本卡树行 → 「⎇ 分支」徽标，点击 = 高亮左栏对应行。
        const w = wtRows.find((x) => samePath(x.path, t.worktreePath));
        const kids = kidsMap.get(t.dir) || [];
        const open = kids.length > 0 && !collapsedKids.has(t.dir);
        const isArch = !!t.archiveMonth;
        const stamp = taskTimeLabel(t, isArch);
        return h(Fragment, { key: t.dir },
          h("div", { className: "sp-trow" + (depth ? " sub" : ""), role: "button", tabIndex: 0,
            style: depth ? { paddingLeft: 10 + depth * 16 } : undefined,
            "data-sp-task": ref,
            // 分支任务的详情从它所在的 worktree 读（_wtRepo 由 mergeBranchTasks 补）。
            onClick: () => onOpenTask(t._wtRepo || repo, ref),
            onKeyDown: (e) => e.key === "Enter" && onOpenTask(t._wtRepo || repo, ref) },
            kids.length > 0
              ? h(Tooltip, { portal: true, label: open ? "收起子任务" : "展开子任务", side: "bottom" },
                h("button", { type: "button", className: "sp-kids",
                  "aria-expanded": String(open),
                  onClick: (e) => { e.stopPropagation(); toggleKids(t.dir); } },
                  h("span", { className: "sp-grpchev" + (open ? " open" : "") }, h(IconChevronRightOutlineRegular, { size: 10 }))))
              : h("span", { className: "sp-kids-pad" }),
            h(Tooltip, { portal: true, label: STATUS_LABEL[t.status] || t.status, side: "bottom" },
              h("span", { className: "sp-dot " + t.status })),
            // 状态文字：归档组里全是已完成、组头已说明「归档」，逐行
            // 再标是噪音——归档的已完成行保持只有点。
            !(isArch && t.status === "completed") &&
              h("span", { className: "sp-stlabel " + t.status }, STATUS_LABEL[t.status] || t.status),
            h(Tooltip, { portal: true, label: t.title, side: "bottom" },
              h("span", { className: "sp-rtitle" }, t.title)),
            // 能量格：有进度数据的行（含归档），
            // 标题后给一排 ticks——归档行全亮即「完成时的规模」。口径与详情页一致——子任务优先，否则 implement 勾选
            //（implDone/implTotal）。有格子就不给「n/m」计数文字。
            (() => {
              const total = kids.length > 0 ? kids.length : (t.implTotal || 0);
              if (!total) return null;
              const done = kids.length > 0
                ? kids.filter((k) => k.status === "completed").length
                : (t.implDone || 0);
              return h(Tooltip, { portal: true, label: `进度 ${done}/${total}${kids.length > 0 ? "（子任务）" : "（implement 清单）"}`, side: "bottom" },
                h("span", { className: "sp-rowticks" },
                  Array.from({ length: total }, (_, i) =>
                    h("span", { key: i, className: "sp-tick" + (i < done ? " on" : "") }))));
            })(),
            w && h(Tooltip, { portal: true, label: "查看 worktree：" + w.path, side: "bottom" },
              h("button", { type: "button", className: "sp-wtbadge",
                onClick: (e) => { e.stopPropagation(); jumpTree(w.path); } },
                h(IconBranchOutlineRegular, { size: 11 }),
                w.branch || w.path.split("/").filter(Boolean).pop() || "?")),
            // 时间提示只讲业务语义：活跃创建、归档创建 + 完成；文件系统目录时间不出现。
            h(Tooltip, { portal: true, label: taskTimeTip(t, isArch), side: "bottom" },
              h("span", { className: "sp-rmeta sp-stamp" }, stamp))),
          open && kids.map((k) => taskRow(k, k.dir, depth + 1, kidsMap)));
      };
      // 归档树：按 parent 在**同月组内**收树——父与子归档
      // 月份不同时子行在该组内当顶层平铺（跨月挂到别的组里反而找不到）。
      const archRowOf = (groupItems) => {
        const inGroup = new Set(groupItems.map((t) => t.dir));
        const kidsMap = new Map();
        for (const t of groupItems) {
          const p = t.parent && inGroup.has(t.parent) ? t.parent : null;
          if (!p) continue;
          if (!kidsMap.has(p)) kidsMap.set(p, []);
          kidsMap.get(p).push(t);
        }
        return groupItems.filter((t) => !(t.parent && inGroup.has(t.parent)))
          .map((t) => taskRow(t, t.archiveMonth ? `archive/${t.archiveMonth}/${t.dir}` : t.dir, 0, kidsMap));
      };
      const taskCount = tasks.length;
      return h("div", { className: "sp-secs" },
        // 上段：工作树（段头 + 独立滚动的树）
        h("div", { className: "sp-sec", "aria-label": "工作树" },
          h("div", { className: "sp-sechead" },
            h(IconWorkspaceTreeOutlineRegular, { size: 12 }),
            h("span", null, "工作树"),
            h("span", { className: "sp-seccount" }, String(branchCount))),
          h("div", { className: "sp-secbody" },
            h(WtTree, {
              repo, wts: wt.wts, refs: wt.refs || [], reload, highlight, tasks,
              composer, setComposer,
              onJumpTasks: () => { ensureOpen(); scrollFlowIntoView(repo); },
            }))),
        // 下段：工作流（活跃行 + 归档二级折叠头）
        h("div", { className: "sp-sec", "aria-label": "工作流", "data-sp-flow": repo },
          h("div", { className: "sp-sechead" },
            h(IconChecklistOutlineRegular, { size: 12 }),
            h("span", null, "工作流"),
            h("span", { className: "sp-seccount" }, String(taskCount)),
            h(Tooltip, { portal: true, label: (sortDesc ? "当前：从晚到早" : "当前：从早到晚")
              + "（活跃按创建日期、归档按完成日期）——点击改为" + (sortDesc ? "从早到晚" : "从晚到早"), side: "bottom" },
              h("button", { type: "button", className: "sp-sort", role: "switch",
                "aria-checked": String(sortDesc),
                onClick: () => setSortDesc((v) => !v) },
                h("span", null, sortDesc ? "从晚到早" : "从早到晚"),
                h("span", { className: "sp-sortchev" }, sortDesc ? "↓" : "↑")))),
          h("div", { className: "sp-secbody" },
            h("div", { className: "sp-flow" },
              tasksState?.loading && h("div", { className: "sp-note" }, "加载工作流…"),
              tasksState?.error && h("div", { className: "sp-err" }, tasksState.error),
              !tasksState?.loading && !tasksState?.error && tasks.length === 0 && archive.length === 0 &&
                h("div", { className: "sp-note" }, "没有工作流任务"),
              !tasksState?.loading && !tasksState?.error && tasks.length === 0 && archive.length > 0 &&
                h("div", { className: "sp-note" }, "没有活跃任务"),
              topTasks.map((t) => taskRow(t, t.dir)),
              archive.length > 0 && h("div", { className: "sp-secwrap" },
                h("div", { className: "sp-sech", role: "button", tabIndex: 0,
                  "aria-expanded": String(arcOpen),
                  onClick: () => setArcOpen((v) => !v),
                  onKeyDown: (e) => e.key === "Enter" && setArcOpen((v) => !v) },
                  h(IconArchiveOutlineRegular, { size: 12 }),
                  h("span", null, "归档"),
                  h("span", { className: "sp-seccount" }, String(archive.length)),
                  h("span", { className: "sp-grpchev" + (arcOpen ? " open" : "") },
                    h(IconChevronRightOutlineRegular, { size: 11 }))),
                arcOpen && archiveGroups.map((g) => {
                  const monthOpen = openMonths.has(g.month);
                  return h("div", { key: g.month, className: "sp-secwrap" },
                    h("div", { className: "sp-sech sub", role: "button", tabIndex: 0,
                      "aria-expanded": String(monthOpen),
                      onClick: () => toggleIn(setOpenMonths, g.month),
                      onKeyDown: (e) => e.key === "Enter" && toggleIn(setOpenMonths, g.month) },
                      h(Tooltip, { portal: true, label: "按归档月份分组，组内按完成日期排序", side: "bottom" },
                        h("span", null, g.month)),
                      h("span", { className: "sp-seccount" }, String(g.items.length)),
                      h("span", { className: "sp-grpchev" + (monthOpen ? " open" : "") },
                        h(IconChevronRightOutlineRegular, { size: 11 }))),
                    monthOpen && archRowOf(g.items));
                }))))));    }

    // worktree 树：分支为中心——主树行
    // 置顶，detached 兜底
    // 尾随。
    function WtTree({ repo, wts, refs, reload, highlight, tasks, onJumpTasks, composer, setComposer }) {
      // composer 由页面级持有（卡头 ＋ 与行菜单「＋子分支」共用同一个弹层），
      // 这里只负责在行菜单里塞 { base } 预填——弹层本身挂在页面根，不随卡卸载。
      // 正在设置父分支的分支名（空 = 关闭选择层）。
      const [baseFor, setBaseFor] = useState("");
      // 组折叠：Set<prefix>；渲染期按当前
      // 组过滤成员行，组头恒显作把手。
      const [collapsed, setCollapsed] = useState(() => new Set(["__bare__"]));
      const [busy, setBusy] = useState(false);
      const [error, setError] = useState("");

      if (wts === null) return h("div", { className: "sp-note", style: { padding: "24px 0" } }, "加载 worktrees…");
      if (wts.error) return h("div", { className: "sp-err" }, wts.error);

      // 行集装配：以 .git/specrune-bases.json 的
      // child→parent 映射为权威关系，递归渲染多级树——纯分支作父、
      // 多级派生都不依赖「父行已挂载」。无父的纯分支收进
      // 「其他分支」（按 / 前缀分组）。
      const mounted = wts.data.worktrees || [];
      const main = mounted.find((w) => w.main);
      const linked = mounted.filter((w) => !w.main);
      const byBranch = new Map();
      for (const w of linked) if (!w.detached && w.branch) byBranch.set(w.branch, w);
      const mainBranch = main && !main.detached ? main.branch : "";
      const bases = wts.data.bases || {};
      const allBranches = [...new Set([
        ...refs,
        ...linked.filter((w) => !w.detached && w.branch).map((w) => w.branch),
      ])].sort();
      // parent -> children：失效记录（父或子已不存在）直接忽略。
      const childrenOf = new Map();
      for (const [child, parent] of Object.entries(bases)) {
        if (!child || !parent || child === parent) continue;
        if (!allBranches.includes(child) || !allBranches.includes(parent)) continue;
        if (!childrenOf.has(parent)) childrenOf.set(parent, []);
        childrenOf.get(parent).push(child);
      }
      for (const arr of childrenOf.values()) arr.sort();
      const isChild = new Set([...childrenOf.values()].flat());
      const treeRows = [];
      const seen = new Set();
      const pushSubtree = (branch, depth) => {
        if (seen.has(branch)) return;
        seen.add(branch);
        const w = byBranch.get(branch);
        const isMain = branch === mainBranch;
        treeRows.push({ branch, wt: isMain ? main : w, main: isMain, depth, bare: !isMain && !w });
        for (const child of childrenOf.get(branch) || []) pushSubtree(child, depth + 1);
      };
      if (main) {
        if (mainBranch) pushSubtree(mainBranch, 0);
        else treeRows.push({ branch: "", wt: main, main: true, depth: 0, bare: false });
      }
      const bareRoots = [];
      for (const br of allBranches) {
        if (seen.has(br) || isChild.has(br)) continue;
        const w = byBranch.get(br);
        // 有子分支的纯分支根恒显（否则子树无处挂）；无子的收进「其他分支」。
        if (w || childrenOf.has(br)) pushSubtree(br, 0);
        else bareRoots.push(br);
      }
      // 兜底：refs 未到位时挂载行照常成行；detached 尾随。
      for (const w of linked) {
        if (w.detached) treeRows.push({ branch: "", wt: w, main: false, depth: 0, bare: false });
        else if (w.branch && !seen.has(w.branch)) pushSubtree(w.branch, 0);
      }
      const bareRows = [];
      let curPrefix = null;
      for (const br of bareRoots) {
        const prefix = br.includes("/") ? br.split("/")[0] : null;
        if (prefix !== curPrefix) {
          if (prefix) bareRows.push({ group: prefix });
          curPrefix = prefix;
        }
        bareRows.push({ branch: br, wt: undefined, main: false, depth: 1, nested: !!prefix, bare: true });
      }

      const run = async (label, fn) => {
        if (busy) return;
        setBusy(true); setError("");
        try {
          const r = (await fn()) || {};
          if (r.error) setError(r.error);
          else { showPanelToast(r.warning || label + "完成"); reload(); }
        } catch (e) {
          setError(String(e?.message || e));
        } finally { setBusy(false); }
      };
      const del = (w) => {
        if (!window.confirm(`删除 worktree？\n${w.path}\n分支 ${w.branch || "(detached)"} 一并删除（不提供强制删除）`)) return;
        run("删除", () => api.wtDelete(repo, w.path));
      };
      // 设父：写 .git/specrune-bases.json（base 为空 = 清除记录）。
      const setParent = (base) => {
        const branch = baseFor;
        setBaseFor("");
        run("设父", () => api.wtSetBase(repo, branch, base));
      };

      return h("div", { className: "sp-wttree" },
        error && h("div", { className: "sp-err sp-notice" }, error),
        treeRows.length === 0 && h("div", { className: "sp-note", style: { padding: "20px 8px" } },
          "没有分支（或不是 git 仓库）"),
        (() => {
        let curGroup = null;
        const renderRows = (rows) => rows.map((r, ri) => {
          if (r.group) {
            curGroup = r.group;
            const open = !collapsed.has(r.group);
            const toggle = () => setCollapsed((cur) => {
              const next = new Set(cur);
              if (next.has(r.group)) next.delete(r.group); else next.add(r.group);
              return next;
            });
            return h("div", { key: "grp-" + r.group, className: "sp-wtgroup",
              role: "button", tabIndex: 0, "aria-expanded": String(open),
              onClick: toggle, onKeyDown: (e) => e.key === "Enter" && toggle() },
              h("span", { className: "sp-grpchev" + (open ? " open" : "") }, "▸"),
              r.group + "/");
          }
          if (r.nested && curGroup && collapsed.has(curGroup)) return null;
          const w = r.wt;
          const linkedTasks = w ? tasks.filter((t) => samePath(t.worktreePath, w.path)) : [];
          // 高亮命中：key 拼上 at——重复点徽标时重挂行，hl 动画才能重放。
          const isHl = highlight && w && samePath(highlight.path, w.path);
          // 树导轨类：末行 rail-end（竖线收到行中点收尾）；节点色随挂载
          // 状态——干净=success（默认）/脏=warn/纯分支=空心灰（node-bare）。
          const nodeCls = !r.main ? (w ? (w.dirty ? "node-warn" : "") : "node-bare") : "";
          // 缩进按树深度递进（多级挂靠）；导轨节点跟随 --ind 定位。
          const indent = 22 + (r.depth || 0) * 16;
          return h("div", {
            key: (w ? w.path : "bare-" + r.branch) + (isHl ? "-hl" + highlight.at : ""),
            className: "sp-wtrow" + (r.main ? " main" : "") + (w ? "" : " bare")
              + (r.nested ? " nested" : "")
              + (ri === rows.length - 1 ? " rail-end" : "") + nodeCls
              + (isHl ? " hl" : ""),
            style: r.main ? undefined : { paddingLeft: `${indent}px`, "--ind": `${indent}px` },
            tabIndex: 0, ref: isHl
              ? (el) => el && el.scrollIntoView({ block: "nearest" }) : undefined },
            h(Tooltip, { portal: true, label: w ? w.path : "分支未挂载 worktree", side: "bottom" },
              h("span", { className: "sp-wtbranch" },
                r.branch || "(detached)",
                r.main && h("span", { className: "sp-wtbadge main", style: { marginLeft: 6 } }, "主检出"),
                !w && h("span", { className: "sp-wtbadge bare-tag", style: { marginLeft: 6 } }, "未挂载"))),
            h(Tooltip, { portal: true, label: w ? (w.lastCommit || "") : "", side: "bottom", disabled: !(w && w.lastCommit) },
              h("span", { className: "sp-wtlast" },
                w ? (w.lastCommit || "") : "")),
            h("span", { className: "sp-wtnum" },
              w && h(Tooltip, { portal: true, label: w.dirty ? "脏：有未提交改动" : "净：工作区干净", side: "bottom" },
                h("span", { className: "sp-wtstate" },
                  h(StateDot, { state: w.dirty ? "warning" : "done", size: 8 }))),
              w && w.ahead !== undefined && h(Tooltip, { portal: true, label: "落后 ↔ 领先（对主分支）", side: "bottom" },
                h("span", null, `↓${w.behind ?? "?"} ↑${w.ahead}`))),
            h("span", { className: "sp-wtacts" },
              linkedTasks.length > 0 && h(Tooltip, { portal: true, label: "关联任务：" + linkedTasks.map((t) => t.dir).join("、"), side: "bottom", maxWidth: 320 },
                h("button", { type: "button", className: "sp-wtbadge tasks",
                  onClick: () => onJumpTasks() }, "Task ×" + linkedTasks.length)),
              r.branch && h(Tooltip, { portal: true, label: `在 ${r.branch} 下新建子分支（基准预填该分支）`, side: "bottom" },
                h(Button, { variant: "outline", size: "sm", className: "sp-browse", disabled: busy,
                  onClick: () => setComposer({ base: r.branch }) }, "＋子分支")),
              r.branch && !r.main && h(Tooltip, { portal: true, label: "设置/清除该分支的父分支（挂靠关系）", side: "bottom" },
                h(Button, { variant: "outline", size: "sm", className: "sp-browse", disabled: busy,
                  onClick: () => setBaseFor(r.branch) }, "设父")),
              !w && h(Tooltip, { portal: true, label: "把主检出的分支切换到这里（git checkout）——主仓有未提交改动时 git 会拒绝", side: "bottom", maxWidth: 320 },
                h(Button, { variant: "outline", size: "sm", className: "sp-browse", disabled: busy,
                  onClick: () => run("切换", () => api.wtCheckout(repo, r.branch)) }, "切换")),
              !w && h(Tooltip, { portal: true, label: "为该分支开独立工作目录（git worktree）——不切换当前分支：主检出的分支与文件都不动，新目录里是这个分支的内容", side: "bottom", maxWidth: 340 },
                h(Button, { variant: "outline", size: "sm", className: "sp-browse", disabled: busy,
                  onClick: () => run("检出", () => api.wtCreate(repo, r.branch, "")) }, "检出")),
              w && h(Tooltip, { portal: true, label: "把该工作树目录加入 DSH 工作区清单——之后在工作区列表点它即开对话（已注册则无操作）", side: "bottom", maxWidth: 340 },
                h(Button, { variant: "outline", size: "sm", className: "sp-browse", disabled: busy,
                onClick: () => run("开对话", async () => {
                  // 不是注册新工作区——直接以
                  // 该 worktree 为 cwd 创建会话（sessions.create 的 cwd 面），
                  // 会话随即出现在会话列表里。sessionsRef 由宿主注入。
                  // DSH 模型约束：工作区成员
                  // 会话的 cwd 必须解析到工作区路径本身——worktree 挂不进
                  // 主仓工作区，只能自成一个工作区（官方 experimental-
                  // worktree 同款语义）。一步化：确保工作区存在（幂等，
                  // 已注册则复用）→ 以该 worktree 为 cwd 创建会话。
                  try {
                    const r = await api.register(w.path);
                    if (r && r.error) return { error: "工作区注册失败：" + r.error };
                    if (!sessionsRef?.create) return { error: "宿主不支持会话创建" };
                    await sessionsRef.create({ cwd: w.path });
                    // DSH 未对插件开放「跳转到会话」的路由动作（选中态在
                    // 官方 UI 内部）——最后一步指路由用户完成。
                    return { ok: true, warning: `已建好工作区「${w.branch || "worktree"}」与新会话——到左侧工作区列表点击它进入对话` };
                  } catch (e) {
                    return { error: String(e?.message || e) };
                  }
                }) }, "开对话")),
              w && !r.main && h(Tooltip, { portal: true, label: w.detached || !w.branch ? "detached 或无分支的 worktree 不能合并"
                  : `merge --no-ff 合并到 ${bases[r.branch] || mainBranch}（父分支优先，无父则主检出）`, side: "bottom", maxWidth: 340 },
                h(Button, { variant: "outline", size: "sm", className: "sp-browse", disabled: busy,
                onClick: () => run("合并", async () => {
                  const rr = await api.wtMerge(repo, w.path);
                  if (rr.error) return rr;
                  return { ok: true, warning: rr.merged === false
                    ? `已是最新：${rr.mergedInto} 没有需要合并的提交`
                    : `已合并到 ${rr.mergedInto}` };
                }) }, "合并")),
              w && !r.main && h(Tooltip, { portal: true, side: "bottom",
                label: "删除该 worktree（目录与分支一并删，有未提交改动或未合并提交时 git 会拒绝）" },
                h(Button, { variant: "outline", size: "sm", className: "sp-browse", disabled: busy,
                  onClick: () => del(w) }, "删除"))));
        });
        const bareOpen = !collapsed.has("__bare__");
        const bareToggle = () => setCollapsed((cur) => {
          const next = new Set(cur);
          if (next.has("__bare__")) next.delete("__bare__"); else next.add("__bare__");
          return next;
        });
        return [
          ...renderRows(treeRows),
          bareRows.length > 0 && h("div", { key: "bare-pool", className: "sp-wtgroup",
            role: "button", tabIndex: 0, "aria-expanded": String(bareOpen),
            onClick: bareToggle, onKeyDown: (e) => e.key === "Enter" && bareToggle() },
            h("span", { className: "sp-grpchev" + (bareOpen ? " open" : "") }, "▸"),
            `其他分支 (${bareRows.length})`),
          bareOpen && renderRows(bareRows),
        ];
        })(),
        // 设父选择层：列出全部分支（自身除外）；「无父分支」清除记录。
        baseFor && h(Modal, { open: true, onClose: () => setBaseFor(""), title: `「${baseFor}」的父分支` },
          h("div", { className: "sp-browselist" },
            h("div", { className: "sp-browserow", onClick: () => setParent("") }, "（无父分支）"),
            refs.filter((b) => b !== baseFor).map((b) =>
              h("div", { key: b, className: "sp-browserow", onClick: () => setParent(b) }, b)))));
    }

    // 分支类型白名单（与宿主 index.js 的 BRANCH_TYPES 同源，改一处要同改）。
    const BRANCH_TYPES = ["feature", "bugfix", "hotfix", "chore", "refactor", "docs", "test"];

    /** 名称段实时归一：小写、非法字符折叠为连字符、去首尾与连续连字符。 */
    const normalizeSlug = (raw) => String(raw || "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/-{2,}/g, "-")
      .replace(/^-+|-+$/g, "");

    // 新建分支弹层 composer。
    // 名称实时归一（前端归一保体验，宿主仍校验防绕过）。attach 形态
    // 保持单个自由输入——挂的是已有分支名，规范管不到它的来历。
    function WtComposer({ repo, refs, busy, mainBranch, initialBase, onClose, onSubmit, onOutcome }) {
      const [branch, setBranch] = useState("");
      const [type, setType] = useState(BRANCH_TYPES[0]);
      const [typeOpen, setTypeOpen] = useState(false);
      // 「当前 HEAD」在宿主侧是主检出的 HEAD——把真实分支名显示出来，
      // 避免用户以为它是当前打开的工作树。
      const [base, setBase] = useState(initialBase || "");
      const headLabel = mainBranch ? `当前 HEAD（${mainBranch}）` : "当前 HEAD";
      // 基准选择走官方 Menu 弹层（原生 select 不够 macOS）。
      // portal 必开：Modal 内容区 overflow-y:auto 会裁掉原地展开的列表。
      const [baseOpen, setBaseOpen] = useState(false);
      const [busyLocal, setBusyLocal] = useState(false);
      const [err, setErr] = useState("");
      // 输入框里始终是「名称段」；attach 命中时用户敲的是完整分支名，
      // 因此原名也要留一份判定（归一后的值不等于用户意图时不能拿去查重）。
      // 查重不区分大小写：用户敲 `Master` 的意图显然是挂 master，区分大小写
      // 会把它误判成派生，生成 `feature/master` 这种错分支。
      const rawName = branch.trim();
      const slug = normalizeSlug(branch);
      const hit = rawName && refs.find((r) => r.toLowerCase() === rawName.toLowerCase());
      const exists = Boolean(hit);
      // 形态判定：命中已有分支 → attach（用仓库里的真实名，不用用户敲的
      // 大小写变体）；否则派生 → 拼类型前缀。
      const finalName = exists ? hit : (slug ? `${type}/${slug}` : "");
      const safe = finalName.replace(/[\\/]/g, "-");
      const preview = `${repo.replace(/\/$/, "")}/.worktrees/${safe || "<分支名安全化>"}`;
      // 展示用短路径：省略仓库前缀，只留相对工作树池的部分。不靠 CSS 截断——
      // 那样省掉的是中间段，读的人不知道前面被吃掉了什么。
      const previewShort = `.../.worktrees/${safe || "<分支名安全化>"}`;
      const tooLong = finalName.length > 50;
      const submit = async () => {
        if (!finalName || tooLong) return;
        setBusyLocal(true); setErr("");
        try {
          const r = await onSubmit(finalName, exists ? "" : base);
          if (r.error) setErr(r.error);
          else onOutcome(r, "创建");
        } finally { setBusyLocal(false); }
      };
      return h(Modal, { open: true, onClose: onClose, className: "sp-wtcModal",
        title: "新建分支 / worktree" },
        exists
          ? h("div", { className: "sp-field" },
              h("div", { className: "sp-flabel" }, "分支名"),
              h("div", { className: "sp-wtcName" },
                h(Input, { value: branch, placeholder: "已存在则 attach，不存在则派生", spellCheck: false,
                  autoFocus: true, maxLength: 80, onChange: (e) => setBranch(e.target.value) })))
          : h("div", { className: "sp-field" },
              h("div", { className: "sp-flabel" }, "分支名"),
              h("div", { className: "sp-wtcName" },
                h(Menu, {
                  open: typeOpen, onClose: () => setTypeOpen(false),
                  portal: true, dense: true,
                  selectedId: type,
                  listClassName: "sp-wtcTypeList",
                  items: BRANCH_TYPES.map((t) => ({ id: t, label: t })),
                  onSelect: (id) => { setType(id); setTypeOpen(false); },
                  anchor: h(Button, {
                    variant: "outline", size: "sm", className: "sp-browse sp-wtcType",
                    "aria-label": "分支类型", "aria-haspopup": "menu",
                    "aria-expanded": typeOpen ? "true" : "false",
                    onClick: () => setTypeOpen((v) => !v),
                  }, `${type}  ▾`),
                }),
                h("span", { className: "sp-wtcSep", "aria-hidden": "true" }, "/"),
                h(Input, { value: branch, placeholder: "add-user-profile", spellCheck: false,
                  autoFocus: true, maxLength: 50 - type.length - 1, onChange: (e) => setBranch(e.target.value) }))),
        h("div", { className: "sp-field" },
          h("div", { className: "sp-flabel" }, "基准（仅派生形态生效）"),
          h("div", { className: "sp-frow" },
            h(Menu, {
              open: baseOpen, onClose: () => setBaseOpen(false),
              portal: true, dense: true,
              selectedId: base,
              items: [{ id: "", label: headLabel }]
                .concat(refs.map((r) => ({ id: r, label: r }))),
              onSelect: (id) => { setBase(id); setBaseOpen(false); },
              anchor: h(Button, {
                variant: "outline", size: "sm", className: "sp-browse sp-wtcBase",
                "aria-label": "基准分支", "aria-haspopup": "menu",
                "aria-expanded": baseOpen ? "true" : "false",
                onClick: () => setBaseOpen((v) => !v),
              }, "基准：" + (base || headLabel) + "  ▾"),
            }))),
        h("div", { className: "sp-note" },
          exists ? "分支已存在：将 attach（挂载该分支为 worktree，不派生）"
            : slug ? "将从基准派生新分支" : "输入名称——已存在则 attach，不存在则从基准派生"),
        // 结果两行：分支名与落点路径分开。路径给「.../.worktrees/<name>」的
        // 确定短形态（JS 生成），不靠 CSS 截断——省略的只是仓库前缀。
        finalName && h("div", { className: "sp-wtcResult" },
          h("div", { className: "sp-wtcRow" },
            h("span", { className: "sp-wtcKey" }, "分支"), finalName),
          h("div", { className: "sp-wtcRow" },
            h("span", { className: "sp-wtcKey" }, "路径"),
            h(Tooltip, { portal: true, label: preview, side: "bottom" },
              h("span", { className: "sp-wtcVal sp-wtcPath" }, previewShort)))),
        // 打了字却归一为空（纯中文/纯符号）：不解释的话用户只看到按钮灰着。
        !exists && rawName && !slug
          && h("div", { className: "sp-err" }, "名称需含小写字母或数字——中文与符号会被当作分隔符去掉"),
        tooLong && h("div", { className: "sp-err" }, `分支名过长（${finalName.length} > 50 字符）`),
        err && h("div", { className: "sp-err" }, err),
        // footer 在 Modal body 内（children），body 已有左右 24px 内距——
        // 这里不能再叠内距，否则按钮比输入框右缘多缩进一截。
        h("div", { className: "sp-modalfoot", style: { marginTop: 10, padding: "0 0 0" } },
          h(Button, { variant: "outline", size: "sm", onClick: onClose }, "取消"),
          h(Button, { variant: "primary", size: "sm", className: "sp-keep", disabled: busy || busyLocal || !finalName || tooLong,
            onClick: submit }, "创建")));
    }

    // ── 面板内目录浏览层：native picker 不可用时（browse 组合形态）的
    //    目录选择器——listDirectory 列目录、上级导航、选中回填。──
    function BrowsePopover({ start, onPicked, onClose }) {
      const [dir, setDir] = useState(start || "/");
      const [entries, setEntries] = useState(null);
      const [err, setErr] = useState("");
      useEffect(() => {
        let alive = true;
        setEntries(null); setErr("");
        uiWorkspaceRef.listDirectory(dir)
          .then((list) => alive && setEntries(
            (Array.isArray(list) ? list : list?.directories ?? list?.entries ?? [])
              .filter((e) => typeof e === "string" || e?.name)
              .map((e) => typeof e === "string" ? e : e.name)
              .sort((a, b) => a.localeCompare(b, undefined, { sensitivity: "base" }))))
          .catch((e) => alive && setErr(String(e?.message || e)));
        return () => { alive = false; };
      }, [dir]);
      const up = dir.replace(/\/[^/]+\/?$/, "") || "/";
      const enter = (name) => setDir(dir.replace(/\/?$/, "/") + name);
      return h(Modal, {
        open: true, onClose, title: "选择目录", closeLabel: "关闭", className: "sp-wizModal",
        description: dir,
        // Modal 的 footer 容器自带左右 24px（与 body 一致），这里清零内距让
        // 按钮右缘对齐上方输入框/浏览按钮的右缘，而不是再缩进一截。
        footer: h("div", { className: "sp-modalfoot", style: { padding: "0 16px 0" } },
          h(Button, { variant: "ghost", size: "sm", onClick: onClose }, "取消"),
          h(Button, { variant: "primary", size: "sm", className: "sp-keep",
            onClick: () => onPicked(dir) }, "选择此目录")),
      },
        h("div", { className: "sp-modalbody" },
          h("div", { className: "sp-frow", style: { marginBottom: 8 } },
            h(Button, { variant: "outline", size: "sm", className: "sp-browse",
              disabled: up === dir, onClick: () => setDir(up) }, "‹ 上一级"),
            h("span", { className: "sp-wt", style: { flex: 1, minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", fontSize: 12 } }, dir)),
          err && h("div", { className: "sp-err" }, err),
          entries === null && h("div", { className: "sp-note" }, "读取中…"),
          entries !== null && entries.length === 0 && h("div", { className: "sp-note" }, "（没有子目录）"),
          entries !== null && entries.length > 0 && h("div", { className: "sp-browselist" },
            entries.map((name) => h("div", { key: name, className: "sp-browserow",
              role: "button", tabIndex: 0,
              onClick: () => enter(name),
              onKeyDown: (e) => e.key === "Enter" && enter(name) },
              h(IconChevronRightOutlineRegular, { size: 11 }),
              h(Tooltip, { portal: true, label: name, side: "bottom" },
                h("span", { className: "sp-rtitle" }, name)))))));
    }

    // ── 向导装配纯函数（可测单元，无 DOM 依赖）──
    // 从 AddProjectWizard 的闭包里抽出，测试用 test/wizard-chain.test.mjs 直接
    // 从本文件按标记区间提取求值（client.js 是浏览器 bundle，无法被 ESM 直接
    // import）。故这两个函数只依赖入参、不碰闭包。
    // #region wizard-chain-pure
    // buildSteps(init, hostSteps, extra)：拼步骤数组。首参必须是**单个步骤
    // 对象**；这里显式 throw，
    // 把误用暴露在开发期。
    function buildSteps(init, hostSteps, extra) {
      if (Array.isArray(init)) {
        throw new Error("steps() 首参必须是单个步骤对象，不能是数组");
      }
      return [init, ...(hostSteps || []), ...(extra || [])].filter(Boolean);
    }
    // advanceDir(step, r, d)：算下一步落点。优先级：步骤自报的 step.dir()
    // （如 create 的 join(parent,name)、clone 的真实落点）> 路由返回的 r.dir
    // （如 clone 路由 rev-parse 出来的真实目录）> 保持上一步的 d。任一函数/字段
    // 返回空串视为「未给出」，回退下一优先级。
    function advanceDir(step, r, d) {
      let next;
      if (step && typeof step.dir === "function") next = step.dir();
      if (typeof next !== "string" || !next) next = r && typeof r.dir === "string" && r.dir ? r.dir : undefined;
      return typeof next === "string" && next ? next : d;
    }
    // #endregion wizard-chain-pure

    // ── 添加项目向导（官方 Modal：本地 / Clone / 新建；Trellis 自动转导入）──
    function AddProjectWizard({ onClose, onDone, initialDir }) {
      const [mode, setMode] = useState("local");
      const [dir, setDir] = useState(initialDir || "");
      const [cloneUrl, setCloneUrl] = useState("");
      const [parent, setParent] = useState("");
      const [projName, setProjName] = useState("");
      const [origin, setOrigin] = useState("");
      const [developer, setDeveloper] = useState("dae");
      // 平台勾选：默认只 DSH——DSH 是 fixed 展示不进这数组
      // 的语义判断（on = fixed || includes）；勾其他平台走安装器项目级装配。
      const [platforms, setPlatforms] = useState([]);
      const [inspect, setInspect] = useState(null);
      const [busy, setBusy] = useState(false);
      const [log, setLog] = useState("");
      const [error, setError] = useState("");
      // 完成态：链跑完后停在向导里（成功提示 + 进入项目/关闭），不自动关窗——
      // 用户可能还想看执行回显或继续加下一个项目。
      const [doneDir, setDoneDir] = useState(null);
      // 目录浏览层：{ dir, onPicked }——listDirectory 驱动的面板内选择器。
      const [browsing, setBrowsing] = useState(null);

      // chain 顺序执行向导步骤（{name, fn, aux?}）：busy 防重入、log 逐步
      // 追加、首错即停在向导内（错误态/完成态都不自动关窗）。fn(dir) 返回
      // 路由 JSON；ok===false 或带 error 即失败，dir 字段把上一步算出的
      // 落点（如 clone 的目标目录）交给后续步骤。
      const chain = async (steps) => {
        if (busy) return;
        setBusy(true); setError("");
        let d = mode === "local" ? dir : mode === "clone" ? cloneDirOf() : join(parent, projName);
        try {
          for (const step of steps) {
            const r = (await step.fn(d)) || {};
            if (r.ok === false || r.error) {
              throw new Error(`${step.name}失败：${r.error || r.stderr || r.err || "未知错误"}`);
            }
            setLog((cur) => `${cur}${cur ? "\n" : ""}${step.aux ? "· " : "✓ "}${step.name}`);
            d = advanceDir(step, r, d);
            // init 路由已把 CLI 的 JSON 解析成结构化字段：优先展示人话摘要，
            // 别把 out 里的 JSON 原文尾巴塞给用户。其他响应维持 out 尾部兜底。
            if (Array.isArray(r.created)) {
              const parts = [`+ 新建 ${r.created.length} 个文件`];
              if (Array.isArray(r.skipped) && r.skipped.length) parts.push(`· 保留 ${r.skipped.length} 个已有文件`);
              if (r.initTask) parts.push(`· 引导任务：${r.initTask}`);
              // init 内嵌的版本对齐失败必须可见：徽标要等刷新列表才出现，
              // 这里一句话说清，用户不用猜为什么还挂「可升级」。
              if (r.versionAligned === false) parts.push("· 版本对齐未完成（可稍后在卡头再点一次升级）");
              setLog((cur) => `${cur}\n${parts.join("\n")}`);
            } else if (r.out) {
              setLog((cur) => `${cur}\n${String(r.out).trim().split("\n").slice(-6).join("\n")}`);
            }
          }
          // 全 aux 的链（如「git 未初始化，点击初始化」）是辅助动作：不进
          // 完成态（主按钮不该变成「进入项目」），改为重跑检测——git 按钮
          // 靠 inspect.isGit 翻真后自然消失，等效于成功即置灰。
          if (steps.every((step) => step.aux)) detect(d);
          else setDoneDir(d);
        } catch (e) {
          setError(String(e?.message || e));
        } finally {
          setBusy(false);
        }
      };

      useEffect(() => {
        if (!initialDir) return;
        api.inspect(initialDir)
          .then((r) => setInspect(r.error ? { error: r.error } : r))
          .catch((e) => setInspect({ error: String(e?.message || e) }));
      }, [initialDir]);

      const detect = (d) => {
        setDir(d); setInspect(null); setError("");
        if (!d) return;
        api.inspect(d)
          .then((r) => { setInspect(r.error ? { error: r.error } : r); if (r.developer) setDeveloper(r.developer); })
          .catch((e) => setInspect({ error: String(e?.message || e) }));
      };
      // 目录选择：官方组合的 directoryPicker 多为 browse 形态（无系统对话框
      // 能力——pickDirectory 会报 "needs the native capability"），所以面板内建浏览层：uiWorkspace.listDirectory 列目录 + 导航，
      // 选中即回填。native 能力在场时优先真对话框。
      const pickNative = async (onPicked) => {
        const land = (picked) => { if (picked) (onPicked || detect)(picked); };
        // ① macOS 桌面：preload 暴露的原生 seam（__DSH_DIRECTORY_PICKER__.pick，
        //    IPC 直达 Electron main 的系统对话框）——官方 native-flow 插件同款。
        const seam = typeof window !== "undefined" && window.__DSH_DIRECTORY_PICKER__;
        if (seam?.pick) {
          try { return land(await seam.pick()); } catch { /* 落下一级 */ }
        }
        // ② Windows 桌面：同源 HTTP 路由（host 起系统对话框）。
        try {
          const r = await fetch("/_dsh/desktop/pick-directory", { method: "POST", headers: { accept: "application/json" } });
          if (r.ok) {
            const v = await r.json();
            if (v && typeof v.path === "string") return land(v.path);
            if (v && v.path === null) return; // 用户取消
          }
        } catch { /* 非 desktop 壳 → 落下一级 */ }
        // ③ 官方 uiWorkspace 服务（web/其它宿主形态）。
        if (uiWorkspaceRef?.pickDirectory) {
          try {
            const picked = await Promise.race([
              uiWorkspaceRef.pickDirectory(),
              new Promise((_, rej) => setTimeout(() => rej(new Error("__pick_timeout__")), 8000)),
            ]);
            return land(picked);
          } catch (e) {
            const msg = String(e?.message || e);
            if (!msg.includes("native capability") && msg !== "__pick_timeout__") {
              setError(msg); return;
            }
          }
        }
        // ④ 面板内浏览层兜底（remote 也无 native 能力时）。
        if (!uiWorkspaceRef?.listDirectory) {
          setError("当前宿主不支持目录选择，请手动填写路径");
          return;
        }
        setBrowsing({ dir: (mode === "local" ? dir : parent) || "/", onPicked: onPicked || null });
      };
      const reg = () => ({ name: "登记到工作区清单", fn: (d) => api.register(d) });
      const localInit = () => ({ name: "初始化 SpecRune", fn: (d) => api.initProject(d, developer, platforms.join(",")) });
      // 勾选平台的项目级装配步骤（项目初始化的宿主选择
      // 在向导）：逐平台一步，安装器由宿主路由经 npx 取用；失败不
      // 中断链——项目已 init 成功，登记不该被单项失败拖死，原因走 out 提示
      // （全局互斥被拒也走这里，用户能看到"先去宿主适配区卸载全局"的出路）。
      const hostStep = (key, label) => ({ name: `安装 ${label} 项目级适配`, fn: (d) => api.host(key, "install", { dir: d, pscope: true })
        .then((h) => h.ok
          ? { ok: true, out: `${label} 项目级适配已装` }
          : { ok: true, out: `[面板] ${label} 项目级适配未装：${String(h.err || h.error || `退出码 ${h.exitCode}`).trim().split("\n").filter(Boolean).slice(-1)[0] || ""}` }) });
      const hostSteps = () => PLATFORMS
        .filter((p) => !p.fixed && platforms.includes(p.key))
        .map((p) => hostStep(p.key, p.label));
      const steps = (init, extra = []) => buildSteps(init, hostSteps(), extra);
      const cloneDirOf = () => join(parent, (cloneUrl.replace(/\/$/, "").split("/").pop() || "repo").replace(/\.git$/, ""));

      const field = (label, value, setter, placeholder, opts) =>
        h("div", { className: "sp-field" },
          h("div", { className: "sp-flabel" }, label),
          opts?.browse
            ? h("div", { className: "sp-frow" },
                h(Input, { value, placeholder, spellCheck: false, onChange: (e) => setter(e.target.value),
                  onBlur: (e) => opts.detect && detect(e.target.value) }),
                h(Button, { variant: "outline", size: "sm", className: "sp-browse sp-fieldBrowse", disabled: busy,
                  onClick: () => pickNative(opts.onPicked) }, "浏览…"))
            : h("div", { className: "sp-frow" },
                h(Input, { value, placeholder, spellCheck: false,
                  onChange: (e) => setter(e.target.value),
                  onBlur: (e) => opts?.detect && detect(e.target.value) })));

      // 平台勾选区：用官方 Pill（它就是这个用途），已装的标出来避免重复装配。
      // 三个 tab 共用：local 有检测结果时标已装，clone/create 无检测就纯勾选。
      const installed = mode === "local" ? (inspect?.platforms || {}) : {};
      const developerField = h("div", { className: "sp-field" },
        h("div", { className: "sp-flabel" }, "开发者名（写入 .developer）"),
        h("div", { className: "sp-frow" },
          h(Input, { value: developer, spellCheck: false,
            onChange: (e) => setDeveloper(e.target.value) })));
      // 平台区：DSH 纯展示（机器级已装），其余四平台可勾选。
      const platformRow = h("div", { className: "sp-field" },
        h("div", { className: "sp-flabel" }, "接入平台"),
        h("div", { className: "sp-plats" },
          PLATFORMS.map((p) => {
            const on = p.fixed || platforms.includes(p.key);
            const has = installed[p.key];
            return h(Tooltip, { portal: true, key: p.key, label: has ? "该项目里已装配" : p.hint, side: "bottom" },
              h(Pill, {
                active: on,
                disabled: busy || p.fixed,
                onClick: () => setPlatforms((cur) => cur.includes(p.key)
                  ? cur.filter((x) => x !== p.key)
                  : [...cur, p.key]),
              }, p.label + (has ? " ·已装" : "")));
          })));

      // 主按钮：随 tab 与检测结果切换文案/动作链，与官方 Modal footer 同构。
      let primary = null;
      if (!busy && mode === "local" && inspect && !inspect.error) {
        if (inspect.hasSpecrune)
          primary = h(Button, { variant: "primary", size: "sm", className: "sp-keep", onClick: () => chain([reg()]) }, "加入清单");
        else if (inspect.hasTrellis)
          primary = h(Button, { variant: "primary", size: "sm", className: "sp-keep", onClick: () => chain([{ name: "导入 Trellis 项目", fn: (d) => api.importCommit(d) }, reg()]) }, "导入并加入");
        else
          primary = h(Button, { variant: "primary", size: "sm", className: "sp-keep", onClick: () => chain(steps(localInit(), [reg()])) }, "初始化并加入");
      }
      if (!busy && mode === "clone")
        primary = h(Button, { variant: "primary", size: "sm", className: "sp-keep", disabled: !cloneUrl || !parent,
          onClick: () => chain(steps(
            { name: "Clone 仓库", fn: () => api.cloneProject(cloneUrl, parent) },
            [
              { name: "初始化 SpecRune", fn: (d) => api.initProject(d, developer, platforms.join(",")) },
              reg(),
            ])) }, "Clone 并初始化");
      if (!busy && mode === "create")
        primary = h(Button, { variant: "primary", size: "sm", className: "sp-keep", disabled: !parent || !projName,
          onClick: () => chain(steps(
            { name: "创建项目目录", fn: () => api.createProject(parent, projName, origin) },
            [
              { name: "初始化 SpecRune", fn: (d) => api.initProject(d, developer, platforms.join(",")) },
              reg(),
            ])) }, "创建并初始化");


      return h(Modal, {
        open: true, onClose: busy ? () => {} : onClose, title: "添加项目",
        // 官方 Modal 支持 className（落在 dialog 根上）——宽度经它撑到原版规格，
        // 内容区不硬塞 min-width（那会溢出容器被裁）。
        className: "sp-wizModal",
        closeLabel: "关闭", description: "目录 → 接入平台 → 开发者名，执行结果行内回显",
        // Modal 的 footer 容器自带左右 24px（与 body 一致），这里清零内距让
        // 按钮右缘对齐上方输入框/浏览按钮的右缘，而不是再缩进一截。
        footer: h("div", { className: "sp-modalfoot", style: { padding: "0 16px 0" } },
          doneDir
            ? h(Fragment, null,
                h(Button, { variant: "ghost", size: "sm", onClick: onClose }, "关闭"),
                h(Button, { variant: "primary", size: "sm", className: "sp-keep",
                  icon: h(IconChevronRightOutlineRegular, { size: 13 }),
                  onClick: () => onDone(doneDir) }, "进入项目"))
            : h(Fragment, null,
                h(Button, { variant: "ghost", size: "sm", disabled: busy, onClick: onClose }, "取消"),
                primary)),
      },
        h("div", { className: "sp-modalbody" },
          doneDir && h("div", { className: "sp-done" },
            h("span", { className: "sp-doneDot" }, "✓"),
            h("span", null, "已完成：", h("span", { className: "sp-wt" }, doneDir))),
          h("div", { className: "sp-segwrap" },
            h(SegmentedControl, {
              value: mode, onChange: (v) => { setMode(v); setError(""); },
              label: "添加方式",
              options: [
                { value: "local", label: "本地目录" },
                { value: "clone", label: "Clone URL" },
                { value: "create", label: "新建项目" },
              ],
            })),
          mode === "local" && h("div", null,
            field("项目目录（git 仓库根）", dir, setDir, "/绝对/路径", { browse: true, detect: true }),
            dir && inspect === null && h("div", { className: "sp-note" }, "检测中…"),
            inspect?.error && h("div", { className: "sp-err" }, inspect.error),
            inspect && !inspect.error && h("div", { style: { margin: "4px 0 10px" } },
              inspect.hasSpecrune && h("span", { className: "sp-badge ok" }, "✓ 已初始化"),
              inspect.hasTrellis && h("span", { className: "sp-badge warn" }, "Trellis · 将导入（先备份）"),
              !inspect.isGit && !inspect.hasSpecrune && !inspect.hasTrellis &&
                h(Button, { variant: "outline", size: "sm", disabled: busy, className: "sp-gitinit",
                  onClick: () => chain([{ name: "初始化 git 仓库", aux: true, fn: (d) => api.gitinit(d) }]) }, "git 未初始化，点击初始化"),
              !inspect.hasSpecrune && platformRow,
              !inspect.hasSpecrune && developerField,
              h("p", { className: "sp-note" }, inspect.hasSpecrune
                ? "该项目已初始化，直接加入清单即可。"
                : "「初始化并加入」会写入 SpecRune 脚手架。"))),
          mode === "clone" && h("div", null,
            field("Git URL", cloneUrl, setCloneUrl, "https://github.com/user/repo.git"),
            field("目标父目录", parent, setParent, "/绝对/路径（clone 落点）", { browse: true, onPicked: setParent }),
            developerField,
            platformRow,
            h("p", { className: "sp-note" }, "Clone → 初始化 → 登记，一条链执行。")),
          mode === "create" && h("div", null,
            field("目标父目录", parent, setParent, "/绝对/路径（新项目落点）", { browse: true, onPicked: setParent }),
            field("项目名（目录名）", projName, setProjName, "my-project"),
            field("远端 origin（可选）", origin, setOrigin, "https://github.com/user/repo.git"),
            developerField,
            platformRow),
          error && h("div", { className: "sp-err" }, error),
          (log || busy) && h("div", { className: "sp-pre" }, busy ? log + "…执行中" : log)),
        browsing && h(BrowsePopover, {
          start: browsing.dir,
          onClose: () => setBrowsing(null),
          onPicked: (d) => { setBrowsing(null); (browsing.onPicked || detect)(d); },
        }));
    }

    // ── 会话行里的 SpecRune 入口（官方开放的子席位）──
    //
    // 为什么挂这里而不是抢 sidebar.workspaces：官方那块工作区组件**无法复用**——
    // 它要的注入函数（browserInjected）、私有 store、locale 命名空间都封在官方
    // 插件闭包里，第三方拿不到（实测手工渲染报 `useHostInfo is not a function`）。
    // 而官方把会话行开放成子席位（row.action / row.leading / row.hover / 菜单项），
    // 挂上去既不动官方树，又让 SpecRune 跟着会话走。
    //
    // 判定：只有会话的 cwd 命中 SpecRune 项目清单才渲染按钮——非项目会话行保持
    // 原样，不给用户添无意义的图标。
    let projectsCache = { at: 0, data: null, inflight: null };
    // 会话 → 任务 ref 的会话内缓存（查表结果，含 null 表示确实没有）。
    const sessionTaskCache = new Map();
    const PROJECTS_TTL_MS = 5_000;

    /** 项目清单的短 TTL 缓存：同一轮渲染里多个会话行都会问，别每行一次 fetch。 */
    function loadProjects() {
      if (projectsCache.data && Date.now() - projectsCache.at < PROJECTS_TTL_MS) {
        return Promise.resolve(projectsCache.data);
      }
      if (projectsCache.inflight) return projectsCache.inflight;
      projectsCache.inflight = api.projects()
        .then((d) => { projectsCache = { at: Date.now(), data: d, inflight: null }; return d; })
        .catch(() => { projectsCache.inflight = null; return null; });
      return projectsCache.inflight;
    }

    /**
     * 该会话目录对应的 SpecRune 项目；不是项目则返回 undefined。
     *
     * worktree 会话的 cwd 是
     * `<repo>/.worktrees/<branch>`，按
     * 「cwd 等于项目根 或 位于项目根之下」判定，取最长的那个根（嵌套仓库
     * 时选最具体的）。
     */
    function projectOfSession(sessionId) {
      const cwd = sessionCwd(sessionId);
      if (!cwd || !projectsCache.data) return undefined;
      const dir = String(cwd).replace(/\/+$/, "");
      const hits = (projectsCache.data.projects || [])
        .filter((p) => p.hasSpecrune)
        .map((p) => ({ p, root: String(p.dir).replace(/\/+$/, "") }))
        .filter(({ root }) => dir === root || dir.startsWith(root + "/"))
        .sort((a, b) => b.root.length - a.root.length);
      return hits.length > 0 ? hits[0].p : undefined;
    }

    /**
     * 任务索引：会话标题 → 任务目录名。索引按项目
     * 懒拉一次（会话行渲染时触发），失败静默。
     */
    function ensureTaskIndex(project) {
      if (!project || !project.dir) return;
      if (projectsCache.data.taskIndex) return;
      if (projectsCache.data.taskIndexLoading) return;
      projectsCache.data.taskIndexLoading = true;
      api.tasks(project.dir)
        .then((d) => {
          const list = [...(d.tasks || []), ...(d.archive || [])]
            .map((t) => ({ dir: t.dir, title: String(t.title || "").trim() }))
            .filter((t) => t.title);
          projectsCache.data.taskIndex = list;
        })
        .catch(() => { projectsCache.data.taskIndex = []; })
        .finally(() => { if (projectsCache.data) projectsCache.data.taskIndexLoading = false; });
    }

    /**
     * 复制一段文本并给出反馈。剪贴板 API 在非安全上下文里可能缺席，
     * 兜底用 execCommand。
     * @param {string} text - 要复制的命令。
     */
    function copyText(text) {
      const fallback = () => {
        const ta = document.createElement("textarea");
        ta.value = text;
        ta.style.cssText = "position:fixed;opacity:0";
        document.body.appendChild(ta);
        ta.select();
        let ok = false;
        try { ok = document.execCommand("copy"); } catch { /* 老浏览器拒绝 */ }
        ta.remove();
        return ok;
      };
      const done = (ok) => showPanelToast(ok ? `已复制：${text}` : `复制失败，手动执行：${text}`);
      if (navigator.clipboard?.writeText) {
        navigator.clipboard.writeText(text).then(() => done(true), () => done(fallback()));
      } else done(fallback());
    }

    /**
     * 面板内底部居中的轻量提示（所有操作反馈统一到这一个位置）。
     *
     * 为什么不用 left:50% 的 fixed：那相对整个窗口居中，而 SpecRune 只是右侧
     * 一栏，提示会飘到窗口中间、和面板对不上。这里按面板根 .sp-page 的实际
     * 矩形算中心。面板根带 overflow:hidden，子元素 absolute 会被裁，故仍用
     * fixed 但按矩形定位。
     *
     * 不能拿 label-primary 当背景配 bg-base——它们在深浅色下不同步反转，会得到
     * 「深底深字 / 浅底浅字」。
     *
     * 同屏只留一条：新提示进来先移除旧的。
     * @param {string} text - 提示文案。
     * @param {number} [ms] - 停留毫秒数，默认 2800。
     */
    function showPanelToast(text, ms = 2800) {
      try {
        document.getElementById("specrune-toast")?.remove();
        const page = document.querySelector(".sp-page");
        if (!page) return;
        const r = page.getBoundingClientRect();
        const el = document.createElement("div");
        el.id = "specrune-toast";
        el.setAttribute("role", "status");
        el.textContent = text;
        el.style.cssText = [
          "position:fixed",
          `left:${r.left + r.width / 2}px`,
          `bottom:${window.innerHeight - r.bottom + 24}px`,
          `max-width:${Math.max(240, r.width - 32)}px`,
          "transform:translateX(-50%)",
          "z-index:9999", "padding:9px 16px", "border-radius:11px",
          "font-size:12.5px", "line-height:1.45", "pointer-events:none",
          "text-align:center",
          // 跟随主题而非反色：深色模式深底浅字、浅色模式浅底深字。用 bg-layer-2
          // 作底、label-primary 作字——这两个变量在深浅主题里各自成立，
          // 不像 button-primary-fill/foreground 那样是「反色对」（那会得到
          // 深色模式浅底、浅色模式深底，与面板底色相反）。
          "background:color-mix(in srgb,var(--dsw-alias-bg-layer-2) 96%,transparent)",
          "color:var(--dsw-alias-label-primary)",
          "backdrop-filter:blur(18px) saturate(160%)",
          "-webkit-backdrop-filter:blur(18px) saturate(160%)",
          "box-shadow:0 10px 30px -10px rgba(0,0,0,.55)",
          "opacity:0", "transition:opacity .18s ease-out,transform .18s ease-out",
        ].join(";");
        document.body.appendChild(el);
        requestAnimationFrame(() => {
          el.style.opacity = "1";
          el.style.transform = "translateX(-50%) translateY(-2px)";
        });
        window.setTimeout(() => {
          el.style.opacity = "0";
          window.setTimeout(() => el.remove(), 220);
        }, ms);
      } catch { /* 无 DOM：静默 */ }
    }

    /** 「该会话没有执行中的任务」提示：走统一的面板内底部 toast。 */
    function notifyNoActiveTask() {
      showPanelToast("该会话没有执行中的 SpecRune 任务（先 task start 绑定一个）", 2800);
    }

    /** 会话行尾的动作按钮：跳到 SpecRune 主区。 */
    function SessionRowAction({ sessionId }) {
      const [, force] = useState(0);
      useEffect(() => {
        let alive = true;
        loadProjects().then(() => { if (alive) force((n) => n + 1); });
        return () => { alive = false; };
      }, [sessionId]);
      const project = projectOfSession(sessionId);
      if (!project) return null;
      // 索引还没到位时先拉（下一次渲染即可命中）。
      ensureTaskIndex(project);
      // 提示要说清「跳到哪个任务」：缓存里已知就直接点名；未解析时退回项目文案（点击时会再解析一次）。
      const knownRef = sessionTaskCache.get(sessionId);
      const hint = knownRef
        ? `跳到相关任务：${knownRef}`
        : `跳到「${project.title}」的相关任务`;
      // 用官方 Tooltip 而不是原生 title：title 弹的是系统气泡，与旁边
      // 归档/置顶按钮的小黑框不一致。portal 必开——会话行在官方侧栏里，
      // 祖先的 overflow 会把气泡裁掉。
      return h(Tooltip, { portal: true, label: `SpecRune：${hint}`, side: "bottom", align: "end",
        portal: true, maxWidth: 280 },
        h("button", {
        type: "button",
        className: "sp-rowAct",
        "aria-label": `SpecRune：${hint}`,
        onClick: (e) => {
          e.stopPropagation();
          // 箭头 = 跳到这条会话对应的详细任务。必须 **await 解析**：
          // 同步读缓存时首次点击必然 miss。
          focusPanel();
          void (async () => {
            const ref = await resolveSessionTask(sessionId, project.dir);
            // 没有执行中的任务就不跳：箭头语义是「去看这条
            // 会话正在做的任务」，没有就提示，而不是把用户丢进项目列表——
            // 那看起来像「跳错了」。提示挂在会话行旁边的 toast 上。
            if (!ref) {
              notifyNoActiveTask(sessionId);
              return;
            }
            viewStore.set({ repo: project.dir, taskRef: ref });
          })();
        },
      }, h(RuneGlyph, { size: 14 })));
    }

    /**
     * 会话行首的 SpecRune 标记。
     *
     * 官方只在会话「非空白、未归档、且当前无运行状态」时才把行首位让给子席位
     * （有运行状态时显示官方状态点）。这个条件恰好合适：SpecRune 标记不与
     * 「正在干活」的状态抢位置，也不会出现在还没开始的空白会话上。
     */
    function SessionRowLead({ sessionId }) {
      const [, force] = useState(0);
      useEffect(() => {
        let alive = true;
        loadProjects().then(() => { if (alive) force((n) => n + 1); });
        return () => { alive = false; };
      }, [sessionId]);
      const project = projectOfSession(sessionId);
      if (!project) return null;
      return h(Tooltip, { label: `SpecRune：${project.title}`, side: "bottom", align: "end", portal: true },
        h("span", { className: "sp-lead" },
          h(RuneGlyph, { size: 13 })));
    }

    // ── 工作区根：pageHeading（h1 + 动作区）──
    //
    // 按钮全部在 pageHeading 动作区（对齐官方 creationActions 的位置与组件）。
    /**
     * app 级首启欢迎动画。
     *
     * 注册在 shell.overlay（官方 list slot：覆盖全 app、默认点击穿透），
     * 第一次打开整个 app 就播，不等人点开 SpecRune 面板。一次性标记沿用 localStorage `specrune-intro-v1`
     * ——老用户天然静默，不会重播。
     *
     * 动效纪律（apple-design）：符文三笔划按次序被 stroke-dashoffset
     * 「刻」出（materialize），刻完光晕脉冲一次，标题随后上浮；退场沿
     * 同一路径反向收敛。三退出径：点击任意处 / Esc / 10s 自动，可打断。
     * 技术约束见样式块注释：只用基线 Web 能力，全平台（含 WebKit）一致。
     */
    const INTRO_KEY = "specrune-intro-v1";

    /**
     * 界面状态的持久化（展开集合、滚动位置）。
     *
     * 键一律带项目根：不同项目的关注点不同，共用一份会让滚动位置张冠李戴
     * （20 条任务的项目滚到一半，切到 3 条的任务就落到空白处）。
     * 用路径本身做键的一部分，目录移走旧记录自然作废，退化成默认值。
     */
    const storeKey = (scope, root) => `specrune-ui:${scope}:${root || ""}`;
    // 写一个 UI 状态键。fire-and-forget：失败只是记不住，不值得弹提示。
    const writeUi = (key, value) => {
      api.post(`/specrune/ui-state?key=${encodeURIComponent(key)}&value=${encodeURIComponent(JSON.stringify(value))}`).catch(() => {});
    };
    function AppWelcome() {
      // epoch 是重播计数器：根元素的 key 跟着它走，重置时换 key 让整棵树
      // 重挂载——CSS 动画（stroke-dashoffset 刻划 + 光晕脉冲）因此从头跑，
      // 只重置 state 不会重启 animation。
      const [epoch, setEpoch] = useState(0);
      const [visible, setVisible] = useState(() => {
        try { return !window.localStorage.getItem(INTRO_KEY); } catch { return false; }
      });
      const [leaving, setLeaving] = useState(false);
      const [gone, setGone] = useState(false);
      // 防重入用 ref：finish 的闭包停在首帧，读 state 永远是 false——
      // 点击/Esc/自动三径叠加时会重复起 timer、重复写键。
      const doneRef = useRef(false);
      const writeRef = useRef(0);
      // 本次显示是否来自彩蛋重播：是则退场不写一次性标记——彩蛋的语义是
      // 「把首次启动还给我」，重播完再写键等于又把下次启动吃掉。
      const replayRef = useRef(false);
      const finish = useCallback(() => {
        if (doneRef.current) return;
        doneRef.current = true;
        setLeaving(true);
        // 写键放在退场动画后、卸载前：中途被打断（StrictMode 卸载）也不漏写。
        writeRef.current = window.setTimeout(() => {
          if (!replayRef.current) {
            try { window.localStorage.setItem(INTRO_KEY, "1"); } catch { /* 无存储：每次显示 */ }
          }
          setGone(true);
        }, 320);
      }, []);
      // 自动退场与 Esc：每次重播（epoch 变）都重新计时。10s：动画本体 ~3.6s 跑完，留足驻读时间。
      useEffect(() => {
        if (!visible || gone) return;
        const t = window.setTimeout(finish, 10000);
        const esc = (e) => { if (e.key === "Escape") finish(); };
        window.addEventListener("keydown", esc);
        return () => { window.clearTimeout(t); window.removeEventListener("keydown", esc); };
      }, [visible, gone, epoch, finish]);
      // 彩蛋通道：清掉一次性标记（下次启动也重播），并原地重放。
      useEffect(() => introStore.subscribe(() => {
        try { window.localStorage.removeItem(INTRO_KEY); } catch { /* 无存储 */ }
        window.clearTimeout(writeRef.current);
        doneRef.current = false;
        replayRef.current = true;
        setLeaving(false);
        setGone(false);
        setVisible(true);
        setEpoch((e) => e + 1);
      }), []);
      if (!visible || gone) return null;
      const rune = h("svg", { className: "sp-welcomeRune", viewBox: "0 0 1024 1024", "aria-hidden": "true" },
        h("path", { className: "sp-wl1", pathLength: 100, d: "M512 748V286" }),
        h("path", { className: "sp-wl2", pathLength: 100, d: "M512 552 360 400" }),
        h("path", { className: "sp-wl3", pathLength: 100, d: "M512 552 664 400" }));
      return h("div", {
        key: epoch,
        className: "sp-welcome" + (leaving ? " out" : ""),
        role: "presentation",
        onClick: finish,
      },
        h("div", { className: "sp-welcomeStack" },
          rune,
          h("div", { className: "sp-welcomeTitle" }, "SpecRune"),
          h("div", { className: "sp-welcomeSub" }, "以谱立规，规成驭术，术行工役，大道可成"),
          h("div", { className: "sp-welcomeFoot" }, "点击任意处进入")));
    }

    // 注入席位的展示名：tooltip 用中文，主界面只给「已注入 / 部分注入」。
    const SLOT_LABEL = {
      "sidebar.panellist": "侧栏入口",
      "main": "主区",
      "shell.overlay": "欢迎层",
      "sidebar.workspaces.session.row.action": "会话入口",
      "sidebar.session.row.leading": "会话标记",
    };
    const SERVICE_LABEL = { sessions: "会话", layout: "布局", uiWorkspace: "工作区" };

    /** 注入状态归一：wait = 席位服务还没就绪；partial = 有席位注册失败。 */
    function injectState(inj) {
      if (!inj.slotsReady) return "wait";
      return Object.values(inj.slots).includes("fail") ? "partial" : "ok";
    }

    /**
     * 标题徽标：SpecRune 字样后的版本戳 + 注入健康灯。
     *
     * 版本来自宿主路由（CLI 构建戳 + 面板包版本）；注入状态来自 apply() 的
     * 注册回执。彩蛋：连点注入灯 5 次（间隔 ≤700ms）重置首启画面——清掉
     * localStorage 标记并让 AppWelcome 原地重播，等价于「把首次启动还给我」。
     */
    function BrandBadges() {
      const [ver, setVer] = useState(null);        // {cli, panel} | {error}
      const [inj, setInj] = useState(injectionStore.value);
      const [easter, setEaster] = useState(false);
      const tapsRef = useRef({ n: 0, at: 0 });

      useEffect(() => {
        let alive = true;
        loadVersion()
          .then((d) => { if (alive) setVer(d && !d.error ? d : { error: (d && d.error) || "版本不可用" }); })
          .catch((e) => { if (alive) setVer({ error: String(e?.message || e) }); });
        return () => { alive = false; };
      }, []);
      useEffect(() => injectionStore.subscribe(setInj), []);

      const state = injectState(inj);
      const stateLabel = { ok: "已注入", partial: "部分注入", wait: "注入中" }[state];
      const slotLine = Object.keys(SLOT_LABEL)
        .map((n) => `${SLOT_LABEL[n]}${inj.slots[n] === "ok" ? "✓" : inj.slots[n] === "fail" ? "✕" : "…"}`)
        .join(" ");
      const svcLine = Object.keys(SERVICE_LABEL)
        .map((n) => `${SERVICE_LABEL[n]}${inj.services[n] ? "✓" : "…"}`)
        .join(" ");
      // 版本号来源是 git tag（Taskfile 的 git describe），可能自带 v 前缀；
      // 徽标只显示到第一个「-」前（v0.6.2-993-g4fa6dac5 → v0.6.2）——完整
      // 构建戳太长，徽标放不下，完整版本仍可在悬停提示里看到。
      const rawVer = ver ? (ver.cli || ver.panel || "—") : "…";
      const verText = ver && ver.error ? "v—" : `v${String(rawVer).replace(/^v/i, "").split("-")[0]}`;
      // 三套版本坐标系各有其主：cli=git 代际（构建注入）、
      // panel=嵌入资产静态值、project=updater 版本戳。悬停一次看全三值
      // 与语义，排查「什么版本在跑」不再跑三条命令。
      const parityLine = ver && ver.parity === "stale"
        ? `⚠ 代际不一致：资产由 ${ver.stamped} 铺装，CLI 在跑 ${ver.cli}——跨代组合会半失效，请对齐（重跑 init --dsh 或更新全局 CLI）`
        : ver && ver.parity === "ok" ? "代际一致 ✓" : "";
      const verTip = ver && !ver.error
        ? `SpecRune CLI ${ver.cli || "—"}（git 代际）\n面板包 ${ver.panel || "—"}（资产静态值） · 样式 ${STYLE_REV}\n项目版本戳 ${ver.project || "—"}（updater 坐标系）${parityLine ? "\n" + parityLine : ""}`
        : "版本不可用：宿主路由未响应（面板仍可正常使用）";
      const injTip = `注入 ${stateLabel}\n${slotLine}\n宿主服务 ${svcLine}`;

      const onInjectClick = () => {
        const now = Date.now();
        const t = tapsRef.current;
        if (now - t.at > 700) t.n = 0;
        t.at = now;
        t.n += 1;
        if (t.n < 5) return;
        t.n = 0;
        setEaster(true);
        window.setTimeout(() => setEaster(false), 700);
        introStore.replay();
      };

      return h("span", { className: "sp-brand" },
        h(Tooltip, { portal: true, label: verTip, side: "bottom", align: "end", maxWidth: 360 },
          h("span", { className: "sp-brandchip sp-ver", ...(ver && ver.error ? { "data-empty": "" } : {}) }, verText)),
        h(Tooltip, { portal: true, label: injTip, side: "bottom", align: "end", maxWidth: 380 },
          h("button", {
            type: "button",
            className: "sp-brandchip sp-inj",
            "data-state": state,
            ...(easter ? { "data-easter": "" } : {}),
            onClick: onInjectClick,
            "aria-label": `注入状态：${stateLabel}`,
          },
            h("span", { className: "sp-injdot", "aria-hidden": "true" }),
            h("span", null, stateLabel))));
    }

    function SpecRunePage() {
      const [meta, setMeta] = useState({ loading: true }); // {projects, active}
      // 宿主管理：host -> {installed, files, error}。装宿主是独立
      // 操作，不跟着 init 走；dsh 只显示，codex 走项目卡（dir 是活跃项目）。
      const [hosts, setHosts] = useState(null);           // null = 还没取
      // 正在动作的宿主 → 动词（install / uninstall）。存动词是为了让按钮在
      // 进行中能写「安装中」「卸载中」，而不是一律一个「…」。dir 区分项目级
      // 与全局：同名的全局行与项目行各自置灰，互不牵连。
      const [hostBusy, setHostBusy] = useState(null);     // {host, dir, verb} | null
      const [uninstallTarget, setUninstallTarget] = useState(null); // {host, dir, pscope, out, err, force}
      // 宿主卡默认展开（进来就是要看它），收起只是让列表长时能折掉。
      // 宿主卡不随项目变，展开态走全局一份。
      const [hostsOpen, setHostsOpen] = useState(true);
      // 服务端 UI 状态表：null = 还没取到（此时滚动还原必须按住不动，见下）。
      const [uiState, setUiState] = useState(null);
      // 水合完成旗：apply 把存档套用并提交后才置位。写 effect 只认它——
      // 不能认 uiState：水合那一拍 uiState 先到、apply 的值下一拍才进
      // state，写 effect 在同拍跑时拿到的还是初始值，会把存档覆盖掉。
      const [hydrated, setHydrated] = useState(false);
      const [tasksBy, setTasksBy] = useState({});          // dir -> {loading|data|error}
      // 默认全部展开，所以记的是「被收起的卡片」集合——
      // 空集合 = 全展开。
      // 持久化：键就是项目目录，收起过谁就记谁，展开即删除。跨项目共用一张
      // 表没问题——表里的键本身就是目录，各项目互不相干。
      const [collapsedCards, setCollapsedCards] = useState(() => new Set());
      // 取回后应用一次：收起集合、宿主卡折叠。取失败落 {}，等价「没存过」。
      useEffect(() => {
        // no-store 双保险：服务端已带头，这里再显式声明，内存缓存别回放旧值。
        fetch("/specrune/ui-state", { cache: "no-store" }).then((r) => r.json())
          .then((d) => setUiState(d && typeof d === "object" && !d.error ? d : {}))
          .catch(() => setUiState({}));
      }, []);
      useEffect(() => {
        if (!uiState) return;
        const c = uiState[storeKey("collapsed", "")];
        if (Array.isArray(c)) setCollapsedCards(new Set(c));
        setHostsOpen(uiState[storeKey("hostsOpen", "")] !== false);
        // 套用值下一拍进 state，与 hydrated=true 同拍提交——那一拍写
        // effect 看到的已是存档值，写回同值无害；真正的用户操作在其后。
        setHydrated(true);
      }, [uiState]);
      // 新建分支弹层：提到页面级，由卡头 ＋ 打开；卡体里的行菜单「＋子分支」
      // 也往这里塞（base 预填），同一个弹层实例，不随卡卸载而丢。
      const [composer, setComposer] = useState(null); // {repo, base} | null
      const setComposerFor = (repo) => setComposer({ repo, base: "" });
      // worktree 数据缓存 dir -> {loading, wts, refs}：展开时才拉（懒加载），
      // 收起不清缓存——重开不重新请求；reload(force) 用于操作后刷新。
      const [wtBy, setWtBy] = useState({});
      // 展开区的持久态：归档折叠、月组折叠、互跳高亮——都提到页面级，
      // 进出任务详情不重置。按 repo 分桶，互不干扰。
      const [arcOpenBy, setArcOpenBy] = useState({});        // repo -> bool
      const [monthsBy, setMonthsBy] = useState({});          // repo -> Set<month>
      const [hlBy, setHlBy] = useState({});                  // repo -> {path, at}
      const [kidsBy, setKidsBy] = useState({});              // repo -> Set<dir> 收起的子任务父行
      // 排序方向：默认从晚到早；会话级，所有卡共用。
      const [sortDesc, setSortDesc] = useState(true);
      const [pendScroll, setPendScroll] = useState("");    // 待滚动定位的项目 dir
      // 版本升级：真检缓存 dir -> {status, summary, detail}（detail
      // 是 dry-run 全文，预览弹层直接用）；in-flight 用 ref 不进渲染。终态
      // 写入后 effect 不重查——重查只发生在升级成功后的显式失效，避免每次
      // meta 变化重复 spawn。
      const [upgradableBy, setUpgradableBy] = useState({});
      const checkInFlight = useRef(new Set());
      // 升级弹层（二段式）：{repo, title, summary, detail, phase: "preview"|
      // "running"|"done", exitCode, out, err}。preview 展示 dry-run 全文，
      // 确认后才执行写盘。
      const [updater, setUpdater] = useState(null);
      // 实时输出区：每次追加新内容都贴到底，用户不用手滚。
      const scrollOutRef = useRef(null);
      useEffect(() => {
        const el = scrollOutRef.current;
        if (el && updater?.phase === "running") el.scrollTop = el.scrollHeight;
      }, [updater?.out, updater?.phase]);
      // 列表滚动容器/偏移：进详情前存列表滚动
      // 位置，退回列表后恢复。
      const listScrollRef = useRef(null);

      // 折叠集合写回本地。放进 effect 而不是塞进每个 setter：收起/展开的
      // 入口有四五处，散着写迟早漏一个。值没变时 React 不重渲染，这里不会
      // 空转。
      useEffect(() => {
        if (!hydrated) return;
        writeUi(storeKey("collapsed", ""), [...collapsedCards]);
      }, [collapsedCards, hydrated]);
      // 宿主卡展开态写回，同一把 hydrated 闸。
      useEffect(() => {
        if (!hydrated) return;
        writeUi(storeKey("hostsOpen", ""), hostsOpen);
      }, [hostsOpen, hydrated]);


      // 列表滚动位置：离开时记、回来时还原。存的是像素偏移，
      // 不是每次 scroll 都写盘（滚动事件很密）。
      //
      // 依赖 meta.active，切项目时先存旧的再读新的。
      useEffect(() => {
        const el = listScrollRef.current;
        // uiState 没到不动：现在还原会被 0 高度夹回顶，还触发 scroll 把 0
        // 写回去毁掉存档。
        if (!el || !uiState) return;
        const root = meta.active || "";
        const saved = uiState[storeKey("scroll", root)];
        // 还原窗口：内容长够（能容纳存档偏移）才落位——铺开中的列表高度
        // 不足，设了也会被夹回，夹回的 scroll 事件再把 0 写回存档。窗口内
        // 的滚动事件一律不写；90 帧（约 1.5s）后放弃，落在当前高度上限。
        let settling = typeof saved === "number" && saved > 0;
        let raf = 0, tries = 0;
        const settle = () => {
          const room = el.scrollHeight - el.clientHeight;
          if (room >= saved || ++tries > 90) {
            el.scrollTop = Math.min(saved, Math.max(room, 0));
            settling = false;
            lastGood = el.scrollTop;
            writeUi(storeKey("scroll", root), el.scrollTop);
            return;
          }
          raf = requestAnimationFrame(settle);
        };
        // 写盘策略：滚动事件的来源无法可靠区分（用户滚轮/
        // 布局钳位/scrollIntoView 都长一样），所以滚动**不直接写盘**，只更
        // 新内存里的「最后有效位置」，且必须同时满足：1.5s 内有真实输入
        //（滚轮/触摸/按键——程序定位没有）；高度没收缩（钳位只发生在变矮
        // 时）。存档只在离开面板（cleanup）写最后有效位置。
        let lastInput = 0;
        let lastH = el.scrollHeight;
        let lastGood = settling ? 0 : el.scrollTop;
        const markInput = () => { lastInput = Date.now(); };
        const onScroll = () => {
          if (settling) return;
          const h = el.scrollHeight;
          const shrank = h < lastH;
          lastH = h;
          if (Date.now() - lastInput > 1500 || shrank) return;
          lastGood = el.scrollTop;
        };
        el.addEventListener("wheel", markInput, { passive: true });
        el.addEventListener("touchmove", markInput, { passive: true });
        el.addEventListener("keydown", markInput);
        el.addEventListener("scroll", onScroll, { passive: true });
        if (settling) raf = requestAnimationFrame(settle);
        return () => {
          if (raf) cancelAnimationFrame(raf);
          // 离开面板才落盘：写最后有效位置，不写当前（可能已被钳到顶）。
          writeUi(storeKey("scroll", root), lastGood);
          el.removeEventListener("scroll", onScroll);
          el.removeEventListener("wheel", markInput);
          el.removeEventListener("touchmove", markInput);
          el.removeEventListener("keydown", markInput);
        };
      }, [meta.active, uiState]);

      const savedEntry = useRef(null);    // 进详情时打开的条目 ref（行锚点）
      const [viewStack, setViewStack] = useState(() =>
        viewStore.value?.taskRef ? [viewStore.value] : []);   // 任务详情导航栈
      const view = viewStack[viewStack.length - 1] || null;    // null=列表 | {repo, taskRef}
      // 只有从列表进详情（栈从空变 1）才存；详情间跳转不动它。
      const pushView = (repo, taskRef) => {
        if (viewStack.length === 0) savedEntry.current = taskRef;
        setViewStack((s) => [...s, { repo, taskRef }]);
      };
      const popView = () => setViewStack((s) => s.slice(0, -1));
      // 退回列表：把进详情前打开的那一行滚回视野。scrollIntoView 不依赖
      // 「谁在滚」——scrollTop 方案两版都没生效（滚动可能发生在插件 DOM
      // 之外的层级），锚点定位对任意滚动容器都成立。双 rAF 等列表重挂
      // 与行高稳定；行找不到（任务被移走）就静默放弃。
      useEffect(() => {
        if (viewStack.length > 0) return;
        const ref = savedEntry.current;
        if (!ref) return;
        savedEntry.current = null;
        let raf2 = 0;
        const raf1 = requestAnimationFrame(() => {
          raf2 = requestAnimationFrame(() => {
            const el = document.querySelector(`[data-sp-task="${CSS.escape(ref)}"]`);
            if (el) el.scrollIntoView({ block: "center" });
          });
        });
        return () => { cancelAnimationFrame(raf1); cancelAnimationFrame(raf2); };
      }, [viewStack.length]);
      const [adding, setAdding] = useState(false);
      const [wizardDir, setWizardDir] = useState("");
      // 详情页当前维度（概览 / PRD / 设计 / 实施 / 记录 / 调研）：住在页面级，
      // header 的标签条与正文读同一份状态——放在 TaskDetail 内部会导致
      // header 改了、正文读不到。
      const [detailTab, setDetailTab] = useState("overview");

      // 已拉取目录的会话内标记（ref 而非 state：防重入用，不驱动渲染）——
      // fetch 副作用不放 setState updater（StrictMode 双调 updater 会重复请求）。
      const wtLoadedRef = useRef(new Set());
      // 纯取数：拉 worktree/refs/任务，不动收起集合。给「进面板预热」用——
      // 预热的本意是数据就绪，不是把用户收起的卡展开。
      const ensureWtLoaded = useCallback((dir) => {
        if (!wtLoadedRef.current.has(dir)) {
          wtLoadedRef.current.add(dir);
          setWtBy((m) => ({ ...m, [dir]: { loading: true, wts: null, refs: [] } }));
          api.wtList(dir)
            .then((d) => {
              setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], loading: false, wts: d.error ? { error: d.error } : { data: d } } }));
              if (!d.error) for (const w of d.worktrees || []) {
                if (!w.main && !w.detached && w.path) loadTasks(w.path);
              }
            })
            .catch((e) => setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], loading: false, wts: { error: String(e?.message || e) } } })));
          api.wtRefs(dir)
            .then((d) => setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], refs: d.refs || [] } })))
            .catch(() => {});
        }
      }, []);
      // 展开某项目（幂等）+ 懒拉数据 + 记一条待滚动定位。
      const expandProject = useCallback((dir, scroll) => {
        setCollapsedCards((s) => { if (!s.has(dir)) return s; const n = new Set(s); n.delete(dir); return n; });
        if (!wtLoadedRef.current.has(dir)) {
          wtLoadedRef.current.add(dir);
          setWtBy((m) => ({ ...m, [dir]: { loading: true, wts: null, refs: [] } }));
          api.wtList(dir)
            .then((d) => {
              setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], loading: false, wts: d.error ? { error: d.error } : { data: d } } }));
              // 分支任务：worktree 列表一到就补拉
              // 各分支的任务清单（loadTasks 幂等，tasksBy 按目录缓存）。卡片工作
              // 流区随后把它们并进主检出列表——主检出有的（按 dir 去重）不重复。
              if (!d.error) for (const w of d.worktrees || []) {
                if (!w.main && !w.detached && w.path) loadTasks(w.path);
              }
            })
            .catch((e) => setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], loading: false, wts: { error: String(e?.message || e) } } })));
          api.wtRefs(dir)
            .then((d) => setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], refs: d.refs || [] } })))
            .catch(() => {});
        }
        if (scroll) setPendScroll(dir);
      }, []);

      // 强制重拉（merge/删除/创建后的 reload）。
      const reloadWt = useCallback((dir) => {
        // 保留旧 wts：清空会让树闪回「加载 worktrees…」，操作提示也跟着
        // 消失。
        setWtBy((m) => ({ ...m, [dir]: { ...m[dir], loading: true } }));
        api.wtList(dir)
          .then((d) => {
            setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], loading: false, wts: d.error ? { error: d.error } : { data: d } } }));
            // 强刷同样补拉分支任务（新建 worktree 后立即可见，不等下次进页）。
            if (!d.error) for (const w of d.worktrees || []) {
              if (!w.main && !w.detached && w.path) loadTasks(w.path);
            }
          })
          .catch((e) => setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], loading: false, wts: { error: String(e?.message || e) } } })));
        api.wtRefs(dir)
          .then((d) => setWtBy((mm) => ({ ...mm, [dir]: { ...mm[dir], refs: d.refs || [] } })))
          .catch(() => {});
      }, []);

      const toggleProject = (dir) => {
        if (collapsedCards.has(dir)) expandProject(dir, false);
        else setCollapsedCards((s) => new Set(s).add(dir));
      };

      useEffect(() => viewStore.subscribe((v) => {
        if (!v) { setViewStack([]); return; }
        if (v.taskRef) { setViewStack([v]); return; }
        setViewStack([]);
        expandProject(v.repo, true);
      }), [expandProject]);

      // 待定位滚动：等展开动画走完再量位置（0.25s 过渡期间 scrollIntoView
      // 算的是半程高度，会定位偏）。找不到目标（项目已移除）就丢弃。
      useEffect(() => {
        if (!pendScroll) return;
        const dir = pendScroll;
        const t = setTimeout(() => {
          const el = document.querySelector(`[data-sp-proj="${CSS.escape(dir)}"]`);
          if (el) el.scrollIntoView({ block: "nearest" });
          setPendScroll("");
        }, 300);
        return () => clearTimeout(t);
      }, [pendScroll]);

      const refreshProjects = useCallback(() => {
        let alive = true;
        api.projects()
          .then((d) => alive && (d.error ? setMeta({ error: d.error }) : setMeta(d)))
          .catch((e) => alive && setMeta({ error: String(e?.message || e) }));
        return () => { alive = false; };
      }, []);
      useEffect(refreshProjects, [refreshProjects]);

      // 宿主状态：跟着活跃项目走（codex 的探测需要项目目录）。取不到就把
      // 整块降级成一句说明，不挡项目列表。
      const refreshHosts = useCallback((dir) => {
        api.hosts(dir || "")
          .then((d) => setHosts(d && Array.isArray(d.hosts) ? d.hosts : []))
          .catch(() => setHosts([]));
      }, []);
      useEffect(() => { refreshHosts(meta.active); }, [meta.active, refreshHosts]);

      // 装/卸一个宿主。成功后用宿主半侧回的新状态就地更新，并重查一次整块
      // （卸载 codex 会影响项目卡，装完也可能连带技能变化）。项目级动作还要
      // 重取项目列表：平台区读的是 projects.platforms 的目录事实。
      const actOnHost = (host, verb, opts) => {
        setHostBusy({ host, dir: opts?.dir || "", verb });
        api.host(host, verb, opts)
          .then((r) => {
            if (r.error) showPanelToast(r.error);
            else if (!r.ok) showPanelToast(`${verb === "install" ? "安装" : "卸载"} ${host} 失败：${String(r.err || "").trim().split("\n").filter(Boolean).slice(-1)[0] || `退出码 ${r.exitCode}`}`);
            if (opts?.dir) refreshProjects();
            return refreshHosts(meta.active);
          })
          .catch((e) => showPanelToast(String(e?.message || e)))
          .finally(() => setHostBusy(null));
      };
      // 卸载先拿 --dry-run 计划再弹确认：默认不强制，改过的文件保留并列出。
      // pscope 必须跟着透传：项目卡的卸载若丢了它，会被落成全局卸载。
      const askUninstall = (host, dir, pscope) => {
        // dry 也是卸载流程的一步：标 uninstall，按钮才显示「卸载中」而不是
        // 落进默认分支的「安装中」。
        setHostBusy({ host, dir: dir || "", verb: "uninstall" });
        api.host(host, "uninstall", { dir, pscope, dry: true })
          .then((r) => setUninstallTarget({ host, dir, pscope, out: r.out || "", err: r.err || "", force: false }))
          .catch((e) => showPanelToast(String(e?.message || e)))
          .finally(() => setHostBusy(null));
      };

      const loadTasks = (dir) => {
        if (tasksBy[dir]?.data || tasksBy[dir]?.loading) return;
        setTasksBy((m) => ({ ...m, [dir]: { loading: true } }));
        api.tasks(dir)
          .then((d) => setTasksBy((m) => ({ ...m, [dir]: d.error ? { error: d.error } : { data: d } })))
          .catch((e) => setTasksBy((m) => ({ ...m, [dir]: { error: { error: String(e?.message || e) } } })));
      };
      // 项目数不多，列表页直接拉全部任务计数（详情页复用同一份缓存）。
      // worktree 列表与分支名一起预拉（卡片默认全展开，展开区要立即可见，
      // 不能再等到点开才拉——那会先看到空卡再补内容）。
      useEffect(() => {
        if (meta.loading || meta.error) return;
        (meta.projects || []).filter((p) => p.hasSpecrune).forEach((p) => {
          loadTasks(p.dir);
          // 只预热数据，不 expand：收起状态由持久化水合决定。
          ensureWtLoaded(p.dir);
          checkUpgrade(p.dir);
        });
      }, [meta, ensureWtLoaded]);
      // 升级弹层：先预览后执行——预览段展示 dry-run 全文
      // （哪些文件将升级/被改过/新增，来自真检缓存的 detail），用户确认才
      // 写盘。预览期可随时关闭（未动盘）；执行期同项目按钮 disabled、弹层
      // 不可关。成功后先失效真检缓存再重拉列表，徽标与提示同帧更新。
      const openUpdater = (p) => {
        if (updater?.phase === "running") return; // 执行中不开第二个预览
        const u = upgradableBy[p.dir];
        setUpdater({
          repo: p.dir, title: p.title,
          summary: u?.summary || "", detail: u?.detail || "",
          downgrade: u?.status === "downgrade",
          stampOnly: !!u?.stampOnly,
          stampPinned: !!u?.stampPinned,
          phase: "preview",
        });
      };
      // 从 CLI 的「--- 汇总 ---」段解析人话摘要。失败只给退出码，别拿整段
      // 原始日志糊用户（其中大半是「未变化（将跳过）」）。
      const summarizeOut = (text) => {
        const tail = String(text || "").split("--- 汇总 ---")[1] || "";
        const picked = [];
        for (const line of tail.split("\n")) {
          const m = line.match(/^\s+(新增|自动更新|覆盖|跳过|生成 \.new 副本|清理废弃文件): (\d+) 个文件/);
          if (m && m[2] !== "0") picked.push(`${m[1]} ${m[2]}`);
        }
        return picked;
      };

      // 确认执行：POST 拿 runId 后开始轮询日志，边跑边把新行追加进弹层。
      // 超时不是终局——面板拿到的是"还在跑 + 最新输出"，用户可以看着它
      // 卡在哪一步（wallpaper 项目卡在备份阶段的实录）。
      // pass：第几轮。技能迁移分代（11→setup→清空）每次 update 走一代，
      // 一轮跑完真检仍有活就自动续下一轮，用户只点一次「确认」（引导继续，不要让徽标反复出现逼人再找按钮）。上限 3 轮——
      // 版本偏差（dev CLI vs npm 包）会造出永远有活的假象，不能无限跑。
      const confirmUpdate = (dir, pass = 1) => {
        setUpdater((s) => (s && s.repo === dir)
          // 续跑不清输出：分代迁移是同一次升级的连续两段，第 1 段的日志
          // 得留在弹层里，用户才看得见完整过程。
          ? { ...s, phase: "running", out: pass > 1 ? (s.out || "") : "", exitCode: null, secs: 0, pass }
          : s);
        // 秒表：状态行只靠它表达“还在动”，短任务基本看不见（秒级即完）。
        const tickStart = Date.now();
        const secTimer = setInterval(() => {
          const secs = Math.floor((Date.now() - tickStart) / 1000);
          setUpdater((s) => (s && s.repo === dir && s.phase === "running") ? { ...s, secs } : s);
        }, 1000);
        // 统一的收尾：停表 + 落终态。三处结束路径都走它，秒表不会漏停。
        const finish = (patch) => {
          clearInterval(secTimer);
          setUpdater((s) => (s && s.repo === dir)
            ? { ...s, phase: "done", exitCode: patch.exitCode, err: patch.err || s.err, out: patch.out ?? s.out }
            : s);
        };
        api.runUpdate(dir)
          .then((r) => {
            if (r.error || !r.runId) {
              // 路由守卫的 400 只带 { error }：原样交给弹层，别让它显示成
              // 「退出码 -1 / (无输出)」把原因（如「不是 SpecRune 项目」）丢掉。
              finish({ exitCode: -1, out: "", err: r.error || "启动失败" });
              return;
            }
            let offset = 0;
            const tick = () => {
              api.get(`/specrune/project/update-status?runId=${encodeURIComponent(r.runId)}&offset=${offset}`)
                .then((d) => {
                  if (!d || d.error) throw new Error(d?.error || "轮询失败");
                  if (d.text) {
                    offset = d.offset;
                    // 归一换行：Windows 的 CLI 写 CRLF，而 <pre> 已经按换行
                    // 断行，多余的 \r 会渲染成行尾空行。offset 用服务端的字节
                    // 数，所以这里只动展示串、不动游标。
                    setUpdater((s) => (s && s.repo === dir) ? { ...s, out: (s.out || "") + String(d.text).replace(/\r\n?/g, "\n") } : s);
                  }
                  if (d.done) {
                    if (d.exitCode === 0 && pass < 3) {
                      // 立即真检：仍有活（下一分代）就续跑，弹层保持 running，
                      // 输出区隔一行说明，用户看到的是一次连续的升级。
                      api.updateCheck(dir)
                        .then((chk) => {
                          const more = chk && (chk.status === "upgradable" || chk.status === "downgrade");
                          if (!more) {
                            finish({ exitCode: d.exitCode ?? -1 });
                            setUpgradableBy((m) => { const n = { ...m }; delete n[dir]; return n; });
                            refreshProjects();
                            return;
                          }
                          setUpdater((s) => (s && s.repo === dir)
                            ? { ...s, out: (s.out || "") + `\n[面板] 检测到仍有待处理项（技能迁移分代），自动继续第 ${pass + 1} 轮…\n` }
                            : s);
                          clearInterval(secTimer); // 旧秒表让位给新一轮的
                          confirmUpdate(dir, pass + 1);
                        })
                        .catch(() => finish({ exitCode: d.exitCode ?? -1 }));
                      return;
                    }
                    finish({ exitCode: d.exitCode ?? -1 });
                    if (d.exitCode === 0) {
                      setUpgradableBy((m) => {
                        const n = { ...m };
                        delete n[dir];
                        return n;
                      });
                      refreshProjects();
                    }
                    return;
                  }
                  setTimeout(tick, 400);
                })
                .catch((e) => finish({ exitCode: -1, err: String(e?.message || e) }));
            };
            setTimeout(tick, 200);
          })
          .catch((e) => finish({ exitCode: -1, out: "", err: String(e?.message || e) }));
      };
      // 版本真检：fire-and-forget，与 loadTasks 同批；终态缓存命中
      // 或在飞就跳过——meta 每次 refresh 都会重跑本 effect，没有这两道闸
      // 就变成「每次面板刷新逐项目 spawn dry-run」。失败静默归 unknown，
      // Pill 显示「…」并 Tooltip 说明，不打扰列表首屏。
      const checkUpgrade = (dir) => {
        const known = upgradableBy[dir];
        if (known && known.status && known.status !== "checking") return;
        if (checkInFlight.current.has(dir)) return;
        checkInFlight.current.add(dir);
        setUpgradableBy((m) => ({ ...m, [dir]: { status: "checking" } }));
        api.updateCheck(dir)
          .then((d) => setUpgradableBy((m) => ({ ...m, [dir]: d && d.status ? d : { status: "unknown", error: d && d.error } })))
          .catch(() => setUpgradableBy((m) => ({ ...m, [dir]: { status: "unknown" } })))
          .finally(() => checkInFlight.current.delete(dir));
      };

      const projects = meta.projects || [];
      const specProjects = projects.filter((p) => p.hasSpecrune);
      const otherProjects = projects.filter((p) => !p.hasSpecrune);
      // 「跟随中」= 活跃项目已在展开态（展开即「正在看它」，无详情页可进）。
      const following = !!meta.active && !collapsedCards.has(meta.active);

      const openWizard = (d) => { setWizardDir(d || ""); setAdding(true); };
      // 向导完成：展开新项目。
      const afterAdd = (dir) => {
        setAdding(false); setWizardDir(""); setTasksBy({});
        refreshProjects();
        expandProject(dir, true);
      };

      let body;
      // 详情视图整体是 TaskDetailView（内部 head + body 同帧）；列表视图头部
      // 是下方那条固定头。两者互斥渲染，页面不跨组件传值。
      let detail = null;
      if (meta.loading) body = h("div", { className: "sp-note", style: { padding: "40px 0" } }, "…");
      else if (meta.error) body = h("div", { className: "sp-err", style: { padding: "40px 0" } }, "项目列表加载失败：", meta.error);
      else if (view) {
        detail = h(TaskDetailView, {
          repo: view.repo, taskRef: view.taskRef,
          siblings: [...(tasksBy[view.repo]?.data?.tasks || []), ...(tasksBy[view.repo]?.data?.archive || [])],
          // 共享规范任务 → push 一层；返回 pop 回上一个任务（层级后退）。
          onOpenTask: (ref) => pushView(view.repo, ref),
          onBack: popView,
          onGoBack: popView,
          tab: detailTab,
          onTab: setDetailTab,
          sortDesc, onSortDesc: setSortDesc,
        });
        body = detail;
      }
      else if (projects.length === 0) body = h("div", { className: "sp-empty" },
        h(DocArt, null),
        h("div", null, "还没有 SpecRune 项目"),
        h(Button, { variant: "primary", size: "sm", className: "sp-keep", icon: h(IconPlusOutlineRegular, { size: 13 }),
          onClick: () => openWizard("") }, "添加项目"));
      else body = h(Fragment, null,
        // 卡片流：一个项目一张卡。卡头恒显（项目名 + 计数 + 项目级
        // 动作），卡体用 grid track 收起——内容常驻，树内折叠/菜单/滚动不丢。
        h("div", { className: "sp-cards" }, specProjects.map((p) => {
          const open = !collapsedCards.has(p.dir);
          const ts = tasksBy[p.dir]?.data;
          const wts = wtBy[p.dir]?.wts?.data;
          const nBr = wts?.worktrees?.length || 0;
          const nTask = ts?.tasks?.length || 0;
          // 平台接入状态：宿主半侧按目录事实回的平台表；旧版宿主半侧没有这个
          // 字段时按「全部未接入」兜底，不报错。
          const plats = p.platforms || {};
          const nPlat = PROJECT_PLATFORMS.filter((x) => plats[x.key]).length;
          // 版本徽标：全量与判定语义进 Tooltip。status 来自 dry-run 真检，不是标记比对。
          const ustat = upgradableBy[p.dir];
          // 可执行 = upgradable（向前升，含纯刷戳）或 downgrade（宿主 CLI 比
          // 项目旧的真降级）——两者都要能点，只是提示方向不同。downgrade
          // 方向明说成「强制」：版本戳会朝下走，不靠用户从版本号自己猜。
          const actionable = ustat?.status === "upgradable" || ustat?.status === "downgrade";
          const forced = ustat?.status === "downgrade";
          // 徽标保留完整串（截到第一个 - 会抹平同 tag 不同 commit 的差异），
          // 太长由 CSS 省略号收口，悬停给全量。
          const vshort = p.version ? p.version.replace(/^v?/, "v") : null;
          // 版本戳被钉住（devBuild）时点完状态不变：悬停说明白，别让用户
          // 反复点着找原因。
          const pinnedTip = ustat?.stampPinned ? "\nCLI 是开发构建，版本戳不会推进——点完状态仍是这里" : "";
          const verTip = !p.version ? "项目无版本戳（旧版安装）"
            : ustat?.status === "checking" ? `版本 ${p.version}\n正在比对项目文件与 CLI 模板…`
            : ustat?.status === "upgradable" ? (ustat.stampOnly
                ? `可更新版本标记：${ustat.summary}\n文件已与模板一致，仅版本戳落后，不会改动任何文件`
                : `可升级：${ustat.summary}\n当前标记 ${p.version}\n以 dry-run 文件比对为准`) + pinnedTip
            : ustat?.status === "downgrade" ? `可强制对齐到当前 CLI：${ustat.summary}\n当前标记 ${p.version}\nCLI 比项目记录旧，强制后版本戳朝下走（另有备份）${pinnedTip}`
            : ustat?.status === "latest" ? `已是最新（${p.version}）`
            : ustat?.status === "unknown" ? `版本 ${p.version}\n差异判定不可用：${ustat?.error || "dry-run 输出无法解析"}`
            : `版本 ${p.version}`;
          return h("div", { key: p.dir, className: "sp-card", "data-sp-proj": p.dir },
            h("div", {
              className: "sp-cardhead", role: "button", tabIndex: 0,
              "aria-expanded": open ? "true" : "false",
              "aria-controls": "sp-cardbody-" + p.dir,
              ...(open ? { "data-open": "" } : {}),
              onClick: () => toggleProject(p.dir),
              onKeyDown: (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); toggleProject(p.dir); } } },
              h("span", { className: "sp-pchev" }, h(IconChevronRightOutlineRegular, { size: 11 })),
              p.dir === meta.active && h(Tooltip, { portal: true, label: "当前工作项目", side: "bottom" },
                h("span", { className: "sp-cardlive" })),
              h(Tooltip, { portal: true, label: p.dir, side: "bottom" },
                h("span", { className: "sp-rtitle" }, p.title)),
              h("span", { className: "sp-rmeta" },
                tasksBy[p.dir]?.loading ? "…" : `${nBr} 分支 · ${nTask} 任务`),
              // 版本徽标：常显；可升级态换强调色提示用户有动作可做。
              (vshort || ustat?.status === "checking") && h(Tooltip, { portal: true, label: verTip, side: "bottom" },
                h("span", { className: "sp-badge sp-verpill" + (actionable ? " up" : "") },
                  ustat?.status === "checking" ? "…" : vshort)),
              // 项目级动作：作用于整个项目，卡头收起时也够得着。
              h("span", { className: "sp-cardacts" },
                h(Tooltip, { portal: true, label: "新建分支 / worktree", side: "bottom" },
                  h("button", { type: "button", className: "sp-cardact",
                    "aria-label": "新建分支",
                    onClick: (e) => { e.stopPropagation(); setComposerFor(p.dir); } },
                    h(IconPlusOutlineRegular, { size: 13 }))),
                h(Tooltip, { portal: true, label: "从清单移除（不删目录与会话，可重新添加）", side: "bottom" },
                  h("button", { type: "button", className: "sp-cardact",
                    "aria-label": "从清单移除项目",
                    onClick: (e) => {
                      e.stopPropagation();
                      // 可逆操作（添加项目 → 本地目录随时加回来），不弹确认框。
                      api.remove(p.dir).then((r) => {
                        if (r.error) showPanelToast(r.error);
                        else refreshProjects();
                      });
                    } },
                    h(IconMinusOutlineRegular, { size: 13 }))),
                h(Tooltip, { portal: true, label: "在 Finder 中打开项目目录", side: "bottom" },
                  h("button", { type: "button", className: "sp-cardact",
                    "aria-label": "在 Finder 中打开",
                    onClick: (e) => { e.stopPropagation(); api.open(p.dir, p.dir).catch(() => {}); } },
                    h(IconFolderOpenOutlineRegular, { size: 13 }))),
                // 升级入口：真检判定可执行时出现（向前升与
                // 降级对齐都算）；点击先开预览弹层，确认后才执行。降级方向
                // 按钮文案标「强制」，让“会退回旧版本”在点击前就可见。
                actionable && h(Tooltip, { portal: true, side: "bottom",
                  label: `${forced ? "强制对齐到 CLI" : "预览升级"} ${ustat.summary || ""}（先看变更清单，确认后执行）` },
                  h("button", { type: "button", className: "sp-cardact sp-upact",
                    "aria-label": forced ? "强制对齐到 CLI 版本" : "预览并升级项目文件",
                    disabled: updater?.phase === "running" && updater.repo === p.dir,
                    onClick: (e) => { e.stopPropagation(); openUpdater(p); } },
                    h(IconUpgradeOutlineRegular, { size: 13 }))))),
            h("div", { className: "sp-cardbody", id: "sp-cardbody-" + p.dir, ...(open ? {} : { "data-closed": "" }) },
              h("div", { className: "sp-cardclip" },
                // 平台接入：项目维度看「注册了哪些平台」，并就地装/卸项目级适配。
                // 状态取宿主半侧 projects.platforms 的目录事实，动作后重取；
                // dsh 是机器级适配（归 DSH 插件管理器），只展示状态。
                h("div", { className: "sp-platsec" },
                  h("div", { className: "sp-plathead" },
                    h("span", { className: "sp-flabel", style: { marginBottom: 0 } }, "平台接入"),
                    h(Tooltip, { portal: true, side: "bottom",
                      label: "按项目目录判断：安装器卸载后保留的未跟踪文件仍会显示为已接入" },
                      h("span", { className: "sp-rmeta" }, `${nPlat} / ${PROJECT_PLATFORMS.length} 已接入`))),
                  h("div", { className: "sp-hostgrid", style: { padding: 0 } }, PROJECT_PLATFORMS.map((pl) => {
                    const on = !!plats[pl.key];
                    const busy = hostBusy?.dir === p.dir && hostBusy?.host === pl.key;
                    const verb = busy ? hostBusy.verb : "";
                    // 状态点给「一眼扫过」用：绿=已接入（或动作中），灰=未接入。
                    const tone = on || busy ? "ok" : "";
                    return h("div", { key: pl.key, className: "sp-card sp-hostcard" },
                      h("div", { className: "sp-hostcardtop" },
                        h("span", { className: "sp-hostname" }, pl.label),
                        h("span", { className: "sp-hostdot" + (tone ? " " + tone : ""), "aria-hidden": "true" })),
                      h("div", { className: "sp-hostbody" },
                        h("span", { className: "sp-hoststate" },
                          busy ? (verb === "uninstall" ? "卸载中" : "安装中")
                            : pl.fixed ? (on ? "已接入" : "机器级")
                              : on ? "已接入" : "未接入"),
                        pl.fixed
                          ? null
                          : on
                            ? h(Button, { variant: "outline", size: "sm", disabled: busy,
                              onClick: () => askUninstall(pl.key, p.dir, true) }, "卸载")
                            : h(Button, { variant: "outline", size: "sm", disabled: busy,
                              onClick: () => actOnHost(pl.key, "install", { dir: p.dir, pscope: true }) }, "安装")));
                  }))),
                h(ProjectExpand, {
                  repo: p.dir,
                  tasksState: tasksBy[p.dir] || { loading: true },
                  wt: wtBy[p.dir] || { wts: null, refs: [] },
                  reload: () => reloadWt(p.dir),
                  onOpenTask: (repo, taskRef) => pushView(repo, taskRef),
                  composer: composer && composer.repo === p.dir ? composer : null,
                  setComposer: (c) => setComposer(c ? { repo: p.dir, ...c } : null),
                  ensureOpen: () => expandProject(p.dir, false),
                  arcOpen: !!arcOpenBy[p.dir],
                  setArcOpen: (v) => setArcOpenBy((m) => ({ ...m, [p.dir]: typeof v === "function" ? v(!!m[p.dir]) : v })),
                  openMonths: monthsBy[p.dir] || EMPTY_SET,
                  setOpenMonths: (fn) => setMonthsBy((m) => ({ ...m, [p.dir]: fn(m[p.dir] || EMPTY_SET) })),
                  highlight: hlBy[p.dir] || null,
                  setHighlight: (v) => setHlBy((m) => ({ ...m, [p.dir]: v })),
                  collapsedTasks: kidsBy[p.dir] || EMPTY_SET,
                  setCollapsedTasks: (fn) => setKidsBy((m) => ({ ...m, [p.dir]: fn(m[p.dir] || EMPTY_SET) })),
                  sortDesc, setSortDesc,
                  wtTasksBy: tasksBy,
                }))));
        })),
        otherProjects.length > 0 && h("div", { className: "sp-group", style: { marginTop: 8 } },
          h("div", { className: "sp-ghead" }, h("span", { className: "sp-gtitle" }, "未接入的工作区")),
          h("div", { className: "sp-rows" }, otherProjects.map((p) =>
            h("div", { key: p.dir, className: "sp-row", role: "button", tabIndex: 0,
              onClick: () => openWizard(p.dir),
              onKeyDown: (e) => e.key === "Enter" && openWizard(p.dir) },
              h(IconPlusOutlineRegular, { size: 11 }),
              h(Tooltip, { portal: true, label: p.dir, side: "bottom" },
                h("span", { className: "sp-rtitle" }, p.title)),
              h("span", { className: "sp-rmeta" }, "初始化"))))),
        // 宿主管理区：装宿主与升项目是两件事，装完对所有项目生效。
        // 形态跟项目卡一致——外层一张卡、可展开可收起，里面每个宿主一张小卡。
        // dsh 不列：能打开面板本身就证明它在，列出来只是噪声。
        hosts && (() => {
          // 只列全局宿主：codex 是项目级（行带 dir），入口在项目卡——混进
          // 格子的话安装按钮不带 dir，后端直接 400「需要 dir 参数」。
          const rows = hosts.filter((x) => x.manageable && !x.dir);
          if (!rows.length) return null;
          const nInstalled = rows.filter((r) => r.installed).length;
          return h("div", { className: "sp-cards", style: { marginTop: 10 } },
            h("div", { className: "sp-card" },
            h("div", {
              className: "sp-cardhead", role: "button", tabIndex: 0,
              "aria-expanded": hostsOpen ? "true" : "false",
              "aria-controls": "sp-hosts-body",
              ...(hostsOpen ? { "data-open": "" } : {}),
              onClick: () => setHostsOpen((v) => !v),
              onKeyDown: (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); setHostsOpen((v) => !v); } } },
              h("span", { className: "sp-pchev" }, h(IconChevronRightOutlineRegular, { size: 11 })),
              h("span", { className: "sp-rtitle" }, "宿主适配"),
              h("span", { className: "sp-rmeta" }, `${nInstalled} / ${rows.length} 已装`)),
            h("div", { className: "sp-cardbody", id: "sp-hosts-body", ...(hostsOpen ? {} : { "data-closed": "" }) },
              h("div", { className: "sp-cardclip" },
                h("div", { className: "sp-hostgrid" }, rows.map((row) => {
                  // busy 的 dir 维度：项目卡的同一宿主在跑，不该把全局行也置灰。
                  const busy = !hostBusy?.dir && hostBusy?.host === row.host;
                  const verb = busy ? hostBusy.verb : "";
                  // 安装器不常驻：后端按本机 CLI 版本经 npx 取用，一次点完。
                  // 进行中按钮换成「安装中 / 卸载中」并置灰——连点会并发跑两条 npx。
                  const action = row.installed || verb === "uninstall"
                    ? h(Button, { variant: "outline", size: "sm", disabled: busy,
                      onClick: () => askUninstall(row.host) },
                      verb === "uninstall" ? "卸载中" : "卸载")
                    : h(Button, { variant: "outline", size: "sm", disabled: busy,
                      onClick: () => actOnHost(row.host, "install") },
                      verb === "install" ? "安装中" : row.error ? "重试" : "安装");
                  // 状态点是给「一眼扫过」用的：绿=已装，红=出错，灰=未装。
                  const tone = busy || row.installed ? "ok" : row.error ? "err" : "";
                  return h("div", { key: row.host, className: "sp-card sp-hostcard" },
                    h("div", { className: "sp-hostcardtop" },
                      h("span", { className: "sp-hostname" }, row.host),
                      h("span", { className: "sp-hostdot" + (tone ? " " + tone : ""), "aria-hidden": "true" })),
                    h("div", { className: "sp-hostbody" },
                      h("span", { className: "sp-hoststate", title: row.error || "" },
                        busy ? (verb === "uninstall" ? "卸载中" : "安装中")
                          : row.installed ? "已装"
                            : row.error ? "状态未知" : "未装"),
                      action));
                }))))));  // map / hostgrid / cardclip / cardbody / card / cards
        })());

      // 页面骨架逐字对齐官方左侧工作区（dsh-client-ui-schedule 的 TaskManagerPage）：
      //   page → pageScroll → pageContent → pageHeading(h1 + actions)
      return h("div", { className: "sp-page" },
        h("div", { className: "sp-pageScroll", ref: listScrollRef },
          h("div", { className: "sp-pageContent" },
            // 头部随视图切换：列表页 = SpecRune + 跟随/添加项目；详情页 =
            // 返回 + 标题 + 元信息 + 维度标签（由 TaskDetail 产出，与正文同帧）。
            view ? null : h("div", { className: "sp-pageHeading" },
              h("h1", null,
                h("span", { className: "sp-brandname" }, "SpecRune"),
                h(BrandBadges, null)),
              h("div", { className: "sp-actions" },
                meta.active && h(Tooltip, { portal: true, label: following ? "最近活跃的会话项目已展开" : "展开最近活跃的会话项目", side: "bottom" },
                  h(Pill, {
                    active: following, onClick: () => meta.active && expandProject(meta.active, true),
                  }, following ? "跟随中" : "跟随当前")),
                h(Button, { variant: "outline", size: "sm", className: "sp-browse sp-headAdd",
                  icon: h(IconPlusOutlineRegular, { size: 13 }),
                  onClick: () => openWizard("") }, "添加项目"))),
            body)),
        // 卸载确认：先看 --dry-run 计划。默认不强制——改过的文件保留；勾了
        // 才带 --force 连它们一起删。与升级的 -f 不同：那是覆盖且有备份。
        uninstallTarget && h(Modal, {
          open: true,
          onClose: () => setUninstallTarget(null),
          title: `卸载 ${uninstallTarget.host}${uninstallTarget.pscope ? " 项目级" : ""} 适配`,
          className: "sp-updModal",
        },
          h("div", { className: "sp-updBody" },
            h("p", { className: "sp-updState", style: { wordBreak: "break-all" } },
              `目标：${uninstallTarget.dir || "全局（本机适配）"}`),
            h("p", { className: "sp-updState" }, "以下为 dry-run 计划，未做任何改动。确认后执行"),
            h("pre", { className: "sp-updOut" }, uninstallTarget.out || uninstallTarget.err || "(无输出)"),
            h("label", { className: "sp-updState", style: { display: "flex", gap: 6, alignItems: "center" } },
              h("input", { type: "checkbox", checked: uninstallTarget.force,
                onChange: (e) => setUninstallTarget((t) => (t ? { ...t, force: e.target.checked } : t)) }),
              "连改过的文件一起删（--force）")),
          h("div", { className: "sp-modalfoot" },
            h(Button, { variant: "ghost", size: "sm", onClick: () => setUninstallTarget(null) }, "取消"),
            h(Button, { variant: "primary", size: "sm", onClick: () => {
              const t = uninstallTarget;
              setUninstallTarget(null);
              actOnHost(t.host, "uninstall", { dir: t.dir, force: t.force, pscope: t.pscope });
            } }, "确认卸载"))),
        adding && h(AddProjectWizard, { initialDir: wizardDir,
          // 关闭也要刷新：完成态下用户可能走「关闭」而非「进入项目」，列表不能漏掉新项目。
          onClose: () => { setAdding(false); setWizardDir(""); refreshProjects(); },
          onDone: afterAdd }),
        // 新建分支弹层（页面级）：创建成功后重拉该项目的 worktree 与分支。
        composer && h(WtComposer, {
          repo: composer.repo, refs: wtBy[composer.repo]?.refs || [], busy: false,
          mainBranch: (wtBy[composer.repo]?.wts?.data?.worktrees || []).find((w) => w.main)?.branch || "",
          initialBase: composer.base,
          onClose: () => setComposer(null),
          onSubmit: async (branch, base) => {
            const r = await api.wtCreate(composer.repo, branch, base);
            if (!r.error) setComposer(null);
            return r;
          },
          onOutcome: (r) => {
            if (!r.error) reloadWt(composer.repo);
          },
        }),
        // 升级弹层：执行期不可关（CLI 在写盘，误关丢结果态；命令
        // 本身有备份兜底，等它落定）。preview 展示 dry-run 变更清单，确认后才
        // 写盘；done 后展示状态 + CLI 输出全文。
        updater && h(Modal, {
          open: true,
          onClose: () => { if (updater.phase !== "running") setUpdater(null); },
          title: updater.phase === "preview"
            ? `预览${updater.downgrade ? "强制对齐" : "升级"}「${updater.title}」`
            : `${updater.downgrade ? "强制对齐" : "升级"}「${updater.title}」`,
          className: "sp-updModal",
        },
          h("div", { className: "sp-updBody" },
            updater.phase === "preview"
              ? h(Fragment, null,
                h("p", { className: "sp-updState" },
                  updater.downgrade
                    ? "当前 CLI 比项目记录旧，本次会把项目强制对齐到 CLI 版本（版本戳朝下走，执行前自动备份）。以下为 dry-run 预览，未做任何改动——确认后执行"
                    : updater.stampOnly
                      ? "项目文件已与模板完全一致，本次仅把版本标记更新到 CLI 版本，不会改动任何文件。确认后执行"
                      : "以下为 dry-run 预览（未做任何改动）——确认后执行升级",
                  updater.summary ? `：${updater.summary}` : "",
                  updater.stampPinned ? "。CLI 是开发构建，版本标记不会推进，执行后徽标仍在" : ""),
                )
              : updater.phase === "running"
                // 短任务秒级就完，逐条滚动等于白闪；这里只留一行状态 + 秒数，
                // 正文默认收起。真卡住时点开「查看输出」能看出停在哪一步。
                ? h("p", { className: "sp-updState" },
                    `正在执行 specrune update…（${updater.secs || 0}s）`)
                : updater.exitCode === 0
                  ? h(Fragment, null,
                      h("p", { className: "sp-updState ok" },
                        updater.downgrade ? "已对齐到 CLI 版本" : "升级完成",
                        updater.summary ? `（${updater.summary}）` : ""),
                      h("p", { className: "sp-updState" },
                        (summarizeOut(updater.out).join(" · ") || "无文件变动"),
                        // 纯刷版本戳走 CLI 的提前返回（lifecycle.go:404），还没
                        // 到 CreateBackup，说「备份已建立」是谎报。
                        updater.stampOnly ? " · 完整日志见「查看输出」" : " · 备份已建立，完整日志见「查看输出」"))
                  : h(Fragment, null,
                      h("p", { className: "sp-updState err" },
                        `${updater.downgrade ? "对齐" : "升级"}失败（退出码 ${updater.exitCode}）`),
                      h("p", { className: "sp-updState" },
                        (summarizeOut(updater.out).join(" · ") || ""),
                        " 原因见「查看输出」末尾")),
            // 执行中：折叠开关 + 折叠态隐藏正文；结束/预览：始终展开。
            updater.phase !== "preview" && h("button", {
              type: "button", className: "sp-updToggle",
              onClick: () => setUpdater((s) => (s ? { ...s, showLog: !s.showLog } : s)),
            }, updater.showLog ? "收起输出" : "查看输出"),
            // 稳定 key + 固定高度：pre 跨 phase 复用同一 DOM 节点，避免
            // 每次渲染整块重排导致闪屏；高度写死也让滚动条不再反复出现。
            h("pre", {
              key: "sp-upd-out",
              className: "sp-updOut",
              ref: scrollOutRef,
              ...(updater.phase !== "preview" && !updater.showLog ? { "data-hidden": "" } : {}),
            },
              updater.phase === "preview"
                ? (updater.detail || "(无预览输出——列表加载时的真检已被清理，关闭后重试)")
                : updater.phase === "running"
                  ? ("$ specrune update -y -f --allow-downgrade\n" + (updater.out || "(等待输出…)"))
                  // 失败态 stderr 必须在前：CLI 的进度走 stdout、错误走 stderr，
                  // 先放 stdout 会把真正的原因挤到几千行之后。
                  : updater.exitCode === 0
                    ? (updater.out || "(无输出)")
                    : ([updater.err, updater.out].filter(Boolean).join("\n--- stdout ---\n") || "(无输出)")),
            updater.phase === "preview" && h("div", { className: "sp-updFoot" },
              h(Button, { variant: "outline", size: "sm",
                onClick: () => setUpdater(null) }, "取消"),
              h(Button, { variant: "primary", size: "sm",
                onClick: () => confirmUpdate(updater.repo) }, updater.downgrade ? "确认对齐" : "确认升级")),
            updater.phase === "done" && h("div", { className: "sp-updFoot" },
              h(Button, { variant: "primary", size: "sm",
                onClick: () => setUpdater(null) }, "完成")))));
    }

    function apply(ctx) {
      // slots 是 Cordis 服务：必须经 ctx.inject 声明依赖后才能访问。
      //
      // sessions 与 layout 是**软依赖**：没有它们时按钮渲染不出来 / 切不了面板，
      // 但注入与主区页面照常工作，所以不写进 inject 数组（那里缺失就整个插件不激活）。
      ctx.inject(["slots"], (inner) => {
        const slots = inner.slots;
        slotsRef = slots;
        injectionStore.set((v) => ({ ...v, slotsReady: true }));
        // 席位注册统一走这里：成功/失败都记进 injectionStore，标题徽标据此
        // 显示「已注入 / 部分注入」。软失败不报错，
        // 用户只看到少了某个部件，没有任何线索。
        const registerSlot = (slot, entry, Comp) => {
          inner.slots.inject(slot, () => {
            try {
              inner.slots.register(entry, Comp);
              injectionStore.set((v) => ({ ...v, slots: { ...v.slots, [slot]: "ok" } }));
            } catch (e) {
              injectionStore.set((v) => ({ ...v, slots: { ...v.slots, [slot]: "fail" } }));
              console.warn(`[specrune-panel] 席位注册失败：${slot}`, e);
            }
          });
        };
        // 三个软依赖：拿到就多一分能力，拿不到不影响注册与主区页面。
        // 用 ctx.inject 而非 ctx.get——cordis 的 get 对未声明服务不可靠，
        // 而 inject 在服务缺失时只是不回调（正是软依赖要的语义）。
        for (const [name, assign] of [
          ["sessions", (svc) => { sessionsRef = svc; }],
          ["layout", (svc) => { layoutRef = svc; }],
          ["uiWorkspace", (svc) => { uiWorkspaceRef = svc; }],
        ]) {
          try {
            ctx.inject([name], (s) => {
              assign(s[name]);
              injectionStore.set((v) => ({ ...v, services: { ...v.services, [name]: true } }));
            });
          } catch { /* 无此服务 */ }
        }

        // 会话行尾的动作按钮：官方把会话行开放成 list 子席位，SpecRune 跟着会话走。
        // 席位由官方 workspace 插件在注册 sidebar.workspaces 时用 children 表声明，
        // 故用 inject 等它就绪——apply 那一刻它还没声明（实测直接 register 会抛
        // 「slot is not declared」）。
        registerSlot("sidebar.workspaces.session.row.action",
          { name: "sidebar.workspaces.session.row.action", id: PANEL_ID }, SessionRowAction);

        // 会话行首的常显标记：会话目录是 SpecRune 项目时露一个小符文。
        registerSlot("sidebar.session.row.leading",
          { name: "sidebar.session.row.leading", id: PANEL_ID + "-lead" }, SessionRowLead);

        // 主区：项目树 + 任务详情（会话行按钮点开后在这里展开）。
        registerSlot("main", { name: "main", key: PANEL_ID }, SpecRunePage);

        // app 级欢迎层：第一次打开整个 app 就播（不等点开面板）。
        // shell.overlay 是官方 list slot：覆盖全 app、可叠加、默认点击穿透
        // ——组件自身在激活态吃指针事件（全屏遮罩本来就要吃点击），静态时
        // 渲染 null 保持穿透。绝不注册进 root（官方明示会顶掉整个 AppFrame）。
        registerSlot("shell.overlay",
          { name: "shell.overlay", id: PANEL_ID + "-welcome" }, AppWelcome);

        registerSlot("sidebar.panellist",
          { name: "sidebar.panellist", id: PANEL_ID, order: 50, label: "SpecRune" }, RuneGlyph);
      });
    }
    exports.apply = apply;
    return module.exports;
  },
});
