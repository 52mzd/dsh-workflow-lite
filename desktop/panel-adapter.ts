import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import type { Plugin } from 'vite'

const vendor = fileURLToPath(new URL('./panel/vendor/panel/lib/client.js', import.meta.url))
const id = 'virtual:specrune-panel'

// The upstream client is a DSH module factory. Extract its lexical body at build
// time, keeping DOM, CSS, hooks, and animations intact. Never evaluate strings
// at runtime, attach a global module loader or override the browser's fetch.
export function adapt(source: string) {
  function anchor(s: string) {
    const i = source.indexOf(s)
    if (i < 0 || i !== source.lastIndexOf(s)) throw Error('SpecRune 面板接口变动，请检查 ' + s)
    return i
  }
  function replace(s: string, text: string) {
    const i = anchor(s)
    source = source.slice(0, i) + text + source.slice(i + s.length)
  }
  function between(start: string, end: string, text: string) {
    const a = anchor(start),
      b = anchor(end)
    if (a >= b) throw Error('SpecRune 面板结构变动 ' + start)
    source = source.slice(0, a) + text + source.slice(b)
  }
  source = source.slice(
    anchor('    const h = React.createElement;'),
    anchor('    function apply(ctx) {'),
  )
  replace('const P = require("@deepseek-ai/dsh-client-ui-primitives");', '')
  replace('useState("dae")', 'useState("")')
  replace('const afterAdd = (dir) => {', 'const afterAdd = (dir) => { desktop.activate(dir);')
  replace(
    'if (busy) return;\n        setBusy(true); setError("");\n        let d = mode',
    `if (busy) return;
        if (!developer.trim() && (mode !== "local" || (!inspect?.hasSpecrune && !inspect?.hasTrellis)) && !steps.every(s=>s.aux)) {setError("请填写开发者名");return}
        setBusy(true); setError("");
        let d = mode`,
  )
  replace('当前宿主，适配为机器级安装（已就绪）', '在「宿主安装」中管理 DSH 配置')
  replace(
    'const on = p.fixed || platforms.includes(p.key);',
    'const on = platforms.includes(p.key);',
  )
  replace('const plats = p.platforms || {};', 'const plats = {...p.platforms, dsh: false};')
  replace('{ key: "dsh", label: "DSH", fixed: true },', '')
  // The pinned DSH panel also serves other products. Limit both its setup
  // wizard and its host picker to the desktop application's adapters.
  replace(
    '{ key: "claude", label: "Claude Code", hint: "项目级装配 .claude/（全局装配请去「宿主适配」区）" },',
    '',
  )
  replace('{ key: "claude", label: "Claude Code" },', '')
  replace('useEffect(() => { refreshHosts(meta.active); }, [meta.active, refreshHosts]);', '')
  // Global installers are only queried from the desktop host sheet, on demand.
  replace('return refreshHosts(meta.active);', '')
  replace('最近活跃的会话项目已展开', '当前工作区已展开')
  replace('展开最近活跃的会话项目', '展开当前工作区')
  replace('let sessionsRef = null;', 'let sessionsRef = {create: ({cwd}) => desktop.open(cwd)};')
  replace(
    '把该工作树目录加入 DSH 工作区清单——之后在工作区列表点它即开对话（已注册则无操作）',
    '将工作树加入工作区，切换到工作流',
  )
  replace('onClick: () => run("开对话"', 'onClick: () => run("打开工作区"')
  replace('}) }, "开对话"))', '}) }, "打开编排"))')
  between(
    'return { ok: true, warning: `已建好工作区',
    '} catch (e) {\n                    return { error: String(e?.message || e) };',
    'return {ok: true}; ',
  )
  // Destructive operations use native confirmation at the command boundary.
  between('if (!window.confirm(`删除 worktree', 'run("删除", () => api.wtDelete', '')
  replace(
    'h("span", { className: "sp-cardacts" },',
    `h("span", { className: "sp-cardacts" },
    h(Button, {variant:"ghost", size:"sm", className:"wl-enter-project",
      onKeyDown: e=>e.stopPropagation(),
      onClick: e=>{e.stopPropagation();desktop.open(p.dir)}}, "打开编排"),`,
  )
  replace(
    'h("h1", { className: "sp-dheadTitle" }, t.title)),',
    `h("h1", { className: "sp-dheadTitle" }, t.title)),
    h(Button, {variant:"outline",size:"sm", className:"wl-enter-task",onClick:()=>desktop.open(repo,taskRef)}, "查看绑定与编排"),`,
  )
  // A standalone app has no DSH slot-injection status. Preserve the version
  // badge and the original welcome animation, available via the adjacent chip.
  between(
    'const injTip = `注入',
    'return h("span", { className: "sp-brand" },',
    'const injTip = "重播 SpecRune 开场动画"; const onInjectClick = () => {setEaster(true);setTimeout(()=>setEaster(false),700);introStore.replay()}; ',
  )
  replace('"data-state": state,', '"data-state": "ok",')
  replace('"aria-label": `注入状态：${stateLabel}`', '"aria-label": injTip')
  replace('h("span", null, stateLabel)', 'h("span", null, "桌面版")')
  replace('window.localStorage.removeItem(INTRO_KEY)', 'window.localStorage.setItem(INTRO_KEY,"1")')
  if (/\brequire\(|\bwindow\.confirm\(/.test(source)) throw Error('未适配的 SpecRune 宿主 API')
  return (
    'export function createPanel(React, P, fetch, desktop) {\n' +
    source +
    '\nreturn () => h(Fragment, null, h(SpecRunePage), h(AppWelcome))\n}'
  )
}
export function specRunePanel(): Plugin {
  return {
    name: 'specrune-panel',
    resolveId(s) {
      if (s === id) return '\0' + id
    },
    load(key) {
      if (key !== '\0' + id) return
      this.addWatchFile(vendor)
      return adapt(readFileSync(vendor, 'utf8'))
    },
  }
}
