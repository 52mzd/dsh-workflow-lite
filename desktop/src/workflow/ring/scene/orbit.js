/*
  Agent 战术大屏 v10.0 · DEVELOPED BY @赛博老爸
  SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
  Required Notice: Copyright (c) 2026 赛博老爸
  非商业用途可免费使用；商业使用需另行获得授权，联系 cyberdaddyleo@outlook.com。许可证全文见仓库 LICENSE 文件或 https://polyformproject.org/licenses/noncommercial/1.0.0
Adapted for SpecRune Ring. See ../LICENSE.txt.
*/
import * as THREE from 'three'
import { EffectComposer } from 'three/examples/jsm/postprocessing/EffectComposer.js'
import { RenderPass } from 'three/examples/jsm/postprocessing/RenderPass.js'
import { UnrealBloomPass } from 'three/examples/jsm/postprocessing/UnrealBloomPass.js'
import { createFrameLoop } from './orbitLifecycle.js'
import { createCanvasOrbit } from './orbitCanvas.js'
import { visitNeighbours } from './orbitNeighbors.js'
import {
  createCanvasSurface,
  createOrbitSurface,
  manageTargets,
  parkWhenHidden,
  syncOrbitSize,
  watchDensity,
} from './orbitResources.js'
import { createSignalBuffers } from './orbitSignals.js'
export function createOrbit(host, SR, ui, signal) {
  'use strict'

  /* ================= 0. 工具 ================= */
  const {
    back,
    closeChat,
    goHome,
    jump,
    leaveTask,
    liveN,
    pageBy,
    paintHeat,
    paintRows,
    paintStats,
    pickRow,
    resizeUI,
    setFlow,
    toggleList,
  } = ui
  const $ = (s) => SR.querySelector(s),
    $$ = (s) => SR.querySelectorAll(s)
  const desktop = ui.desktop
  const study = true
  const TAU = Math.PI * 2
  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches
  const rnd = (a, b) => a + Math.random() * (b - a)
  const pick = (a) => a[(Math.random() * a.length) | 0]
  const clamp = (v, a, b) => (v < a ? a : v > b ? b : v)
  const wrapPI = (a) => ((((a + Math.PI) % TAU) + TAU) % TAU) - Math.PI
  const pad = (n, w = 2) => String(n).padStart(w, '0')
  const fmt = (n) => Math.round(n).toLocaleString('en-US')
  const fmtTok = (n) =>
    n >= 1e6
      ? (n / 1e6).toFixed(2) + 'M'
      : n >= 1e3
        ? (n / 1e3).toFixed(1) + 'k'
        : String(Math.round(n))
  const hms = (d) => `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
  const hex3 = (h) => {
    const n = parseInt(h.slice(1), 16)
    return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255]
  }
  const rgba = (h, a) => {
    const n = parseInt(h.slice(1), 16)
    return `rgba(${(n >> 16) & 255},${(n >> 8) & 255},${n & 255},${a})`
  }
  function mulberry32(a) {
    return function () {
      a |= 0
      a = (a + 0x6d2b79f5) | 0
      let t = Math.imul(a ^ (a >>> 15), 1 | a)
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296
    }
  }
  const R = mulberry32(20261020) // 几何用固定种子：每次打开星环长得一样
  const rg = () => {
    let u = 0,
      v = 0
    while (!u) u = R()
    while (!v) v = R()
    return Math.sqrt(-2 * Math.log(u)) * Math.cos(TAU * v)
  }
  const CJK = '"Noto Sans SC","PingFang SC","Microsoft YaHei UI","Microsoft YaHei",sans-serif'
  const MONO = '"Ring Mono",' + CJK

  /* ================= 1. 配置：和蜘蛛款同一套智能体 / 工作流（换成你自己的即可） ================= */

  const AG = [
    '#ffffff',
    '#35e1a3',
    '#ac83ff',
    '#ff5967',
    '#ff66b5',
    '#5589ff',
    '#25d6f0',
    '#ffa438',
    '#ffdb5b',
    '#ff805e',
    '#b5ef3a',
    '#62e6c7',
    '#aab2ff',
    '#45e6f5',
  ].map((col, i) => ({ col, k: '', zh: '', label: '', role: '', tag: '', sp: 1 }))
  const CRAWLER = 13,
    NCL = 13,
    BAD = '#ff4d5e',
    CYAN = '#45e6f5'
  const WF = Array.from({ length: 12 }, (_, i) => ({ path: [i + 1, ((i + 1) % 12) + 1] }))
  const CH = [
    ['TASK', '创建'],
    ['PLAN', '规划'],
    ['BUILD', '实现'],
    ['REVIEW', '审查'],
    ['FIX', '修复'],
    ['END', '收尾'],
  ].map(([en, zh], i) => ({ en, zh, col: AG[1 + i * 2].col }))
  const AGC = AG.map((a) => hex3(a.col))

  /* ================= 2. 模拟状态（接真实数据时替换这一段） ================= */
  let simT = 0,
    animT = 0,
    paused = reduce

  let chiefT = 0,
    chiefDur = 1
  AG.forEach((a, i) =>
    Object.assign(a, { i, inbox: [], cur: null, prog: 0, act: 0.05, flash: 0, bad: 0, hitT: 0 }),
  )
  const workers = AG.slice(1, 13),
    signals = [],
    feed = [],
    tape = []
  let feedDirty = false,
    capDirty = false,
    tapeDirty = false
  const rateBins = new Array(12).fill(0)
  let rateCur = 0
  const NSEG = 72,
    SEG_SLOT = 1.4 // 条码环：每块 = 1.4 秒内的 token 量
  const slotVals = Array(NSEG).fill(0.22),
    slotDisp = slotVals.slice()
  let slotHead = 0,
    slotAcc = 0
  const crawl = { target: 3 }
  const chanN = CH.map(() => 0),
    chanFlash = CH.map(() => 0)
  let boost = 0,
    lastHand = null,
    bunHot = new Float32Array(48)

  const inFlight = () => signals.length
  const probe = { p: null, a: null, b: null, c: null, u: 1, dur: 2, dwell: 1.2, trail: [] }
  function crawlerStep(dt) {
    if (!probe.p) return
    if (probe.u < 1) {
      probe.u = Math.min(1, probe.u + dt / probe.dur)
      const u = probe.u,
        v = 1 - u
      probe.p.set(
        v * v * probe.a.x + 2 * v * u * probe.c.x + u * u * probe.b.x,
        v * v * probe.a.y + 2 * v * u * probe.c.y + u * u * probe.b.y,
        v * v * probe.a.z + 2 * v * u * probe.c.z + u * u * probe.b.z,
      )
      if (probe.u >= 1) probeArrive()
    } else if ((probe.dwell -= dt) <= 0) probeNext()
  }
  function probeNext() {
    const busy = workers.filter((a) => a.cur && a.i !== crawl.target)
    const k = busy.length && Math.random() < 0.8 ? pick(busy).i : 1 + ((Math.random() * 12) | 0)
    crawl.target = k
    probe.a.copy(probe.p)
    const C = CL[k],
      out = new THREE.Vector3(C.x, C.y, 0).normalize()
    probe.b.set(C.x + out.x * 0.1, C.y + out.y * 0.1, C.z + 0.12)
    const mid = probe.a.clone().add(probe.b).multiplyScalar(0.5),
      m = Math.hypot(mid.x, mid.y) || 0.01
    probe.c.set((mid.x / m) * 1.72, (mid.y / m) * 1.72, mid.z + rnd(-0.3, 0.5))
    probe.u = 0
    probe.dur = clamp(probe.a.distanceTo(probe.b) / 1.5, 0.9, 2.4)
  }
  function probeArrive() {
    probe.dwell = rnd(1, 2.2)
    scanAt(crawl.target)
  }
  function simStep(dt) {
    simT += dt
    // 信号前进；到站时把任务交给下一个
    for (let i = signals.length - 1; i >= 0; i--) {
      const s = signals[i]
      s.u += dt / s.dur
      if (s.bun >= 0) bunHot[s.bun] = 1
      if (s.mid && !s.midDone && s.u >= s.mid) {
        s.midDone = true
        s.onMid()
      }
      if (s.kind === 'ray' && glOK && !s.hit && s.u <= 1) {
        s.path(s.u, tmpV)
        const r = Math.hypot(tmpV.x, tmpV.y)
        if ((s.lr || 0) < HIT_R && r >= HIT_R) {
          s.hit = true
          hitRing(Math.atan2(tmpV.y, tmpV.x) + spin.rotation.z, s.col)
        }
        s.lr = r
      }
      if (s.u >= 1 && !s.done) {
        s.done = true
        if (s.to >= 0) {
          AG[s.to].flash = 1
        }
        if (s.cb) s.cb()
      }
      if (s.u >= 1 + s.tr * s.gap) signals.splice(i, 1)
    }
    slotAcc += dt
    if (slotAcc >= SEG_SLOT) {
      slotAcc = 0
      slotHead++
    }
    crawlerStep(dt)
    partStep(dt)
  }

  /* ================= 3. 3D 场景 ================= */

  const glLife = new AbortController()
  let cv = $('#gl')
  let renderer = null,
    software,
    loop,
    scene,
    camera,
    composer = null,
    bloomPass = null,
    world,
    hud,
    spin // spin：神经网 + 智能体扇区环，一起慢转
  let signalBuffers,
    coreSpr,
    brainLines,
    brainPts,
    sigMat,
    streaks,
    dust,
    barcode,
    tapeRing,
    ringRing,
    dashRing,
    sweep,
    tickA,
    tickB,
    arcsA,
    arcsB
  let ringTex, tapeTex, ringCtx, tapeCtx
  const AF = new Float32Array(96) // 每组 (活跃度, 聚焦系数)：0..12 神经团，13 背景，14+ 突触束
  const focT = new Float32Array(48).fill(1)
  for (let i = 0; i < 48; i++) {
    AF[i * 2] = 0.1
    AF[i * 2 + 1] = 1
  }
  // The neural mesh has 13 clusters. The monitor can label a fourteenth
  // sector (the probe) without rebuilding that mesh or changing its topology.
  const sectorCount = () => desktop?.sectorCount ?? NCL
  const secAng = (k) => Math.PI / 2 - (k * TAU) / sectorCount()
  const sectorIndex = (angle) => {
    const count = sectorCount()
    return ((Math.round(((Math.PI / 2 - angle) * count) / TAU) % count) + count) % count
  }
  const CL = []
  const BUN = [],
    BMAP = {}
  const chanAng = CH.map((_, j) => Math.PI / 2 - ((j + 0.5) * TAU) / 6 - 0.12)
  let chanPos = [],
    chanSpr = [],
    scans = []
  const HIT_R = 2.05 // 能量格那一圈的半径
  const segFlash = new Float32Array(NSEG),
    segCol = Array.from({ length: NSEG }, () => [1, 1, 1])
  const hits = []
  let NEU = 0,
    SYN = 0,
    NX = null,
    NY = null,
    NZ = null,
    MEM = null
  let glOK = false
  let showTargets,
    contextLost = false,
    densityLimit = 1.75
  let mono = 0,
    bloomOn = true,
    pr = 1 // 全程彩色 + 辉光

  function spriteTexture() {
    const c = document.createElement('canvas')
    c.width = c.height = 64
    const x = c.getContext('2d'),
      g = x.createRadialGradient(32, 32, 0, 32, 32, 32)
    g.addColorStop(0, 'rgba(255,255,255,1)')
    g.addColorStop(0.18, 'rgba(255,255,255,.85)')
    g.addColorStop(0.42, 'rgba(255,255,255,.22)')
    g.addColorStop(1, 'rgba(255,255,255,0)')
    x.fillStyle = g
    x.fillRect(0, 0, 64, 64)
    const t = new THREE.CanvasTexture(c)
    return t
  }
  let SPRITE = null

  const BRAIN_VS_L = `
attribute vec3 col; attribute float grp; attribute float shade;
uniform vec2 af[48]; uniform float uMono; uniform float uFade; uniform float uGain;
varying vec3 vCol; varying float vA;
void main(){
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  vec2 q = af[int(grp + 0.5)];
  float a = clamp(q.x, 0.0, 1.5);
  vec3 silver = vec3(0.74, 0.81, 0.92);
  vec3 base = mix(col, silver, uMono);
  vec3 lit = mix(col * 1.3 + 0.06, vec3(1.0), 0.2);
  vCol = mix(base, lit, clamp(a, 0.0, 1.0) * (0.35 + 0.65 * uMono));
  float depth = clamp((-mv.z - uFade) / 5.0, 0.0, 1.0);
  vA = shade * (0.55 + a * 1.3) * (1.0 - depth * 0.5) * q.y * uGain;
  gl_Position = projectionMatrix * mv;
}`
  const BRAIN_FS_L = `
varying vec3 vCol; varying float vA;
void main(){ gl_FragColor = vec4(vCol, vA); }`
  const BRAIN_VS_P = `
attribute vec3 col; attribute float grp; attribute float sz; attribute float ph;
uniform vec2 af[48]; uniform float uMono; uniform float uTime; uniform float uPx; uniform float uFade; uniform float uGain;
varying vec3 vCol; varying float vA;
void main(){
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  vec2 q = af[int(grp + 0.5)];
  float a = clamp(q.x, 0.0, 1.5);
  float tw = 0.62 + 0.38 * sin(uTime * (0.9 + ph * 2.2) + ph * 40.0);
  vec3 silver = vec3(0.86, 0.9, 0.98);
  vCol = mix(mix(col, silver, uMono), col * 1.25 + 0.22, clamp(a, 0.0, 1.0) * (0.3 + 0.7 * uMono));
  float depth = clamp((-mv.z - uFade) / 5.0, 0.0, 1.0);
  vA = (0.42 + a * 1.1) * tw * (1.0 - depth * 0.55) * q.y * (0.4 + 0.6 * uGain);
  gl_PointSize = max(1.0, sz * uPx * (1.0 + a * 0.55) / -mv.z);
  gl_Position = projectionMatrix * mv;
}`
  const PT_FS = `
uniform sampler2D map; varying vec3 vCol; varying float vA;
void main(){ vec4 t = texture2D(map, gl_PointCoord); gl_FragColor = vec4(vCol, t.a * vA); }`
  const SIG_VS = `
attribute vec3 col; attribute float sz; attribute float al;
uniform float uPx;
varying vec3 vCol; varying float vA;
void main(){
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  vCol = col; vA = al;
  gl_PointSize = sz <= 0.0 ? 0.0 : max(1.5, sz * uPx / -mv.z);
  gl_Position = projectionMatrix * mv;
}`
  const STREAK_VS = `
attribute vec3 dir; attribute float r0; attribute float len; attribute float spd; attribute float endp;
uniform float uTime; uniform float uBoost;
varying float vA;
void main(){
  float span = 15.0;
  float r = 3.1 + mod(r0 + uTime * spd * (1.0 + uBoost * 2.5), span);
  float rr = r + endp * len * (1.0 + uBoost * 1.6);
  vA = smoothstep(3.1, 4.6, r) * (1.0 - smoothstep(11.0, 18.1, r)) * (0.25 + 0.75 * endp);
  gl_Position = projectionMatrix * modelViewMatrix * vec4(dir * rr, 1.0);
}`
  const STREAK_FS = `
varying float vA;
void main(){ gl_FragColor = vec4(0.72, 0.84, 1.0, vA * 0.42); }`

  function randUnit() {
    let x, y, z, d
    do {
      x = R() * 2 - 1
      y = R() * 2 - 1
      z = R() * 2 - 1
      d = x * x + y * y + z * z
    } while (d > 1 || d < 0.01)
    d = Math.sqrt(d)
    return new THREE.Vector3(x / d, y / d, z / d)
  }

  function buildBrain() {
    SPRITE = spriteTexture()
    const V = THREE.Vector3
    CL.push(new V(0, 0, 0))
    for (let i = 1; i <= 12; i++) {
      const a = secAng(i),
        r = 1.1 + (R() - 0.5) * 0.12
      CL.push(new V(Math.cos(a) * r, Math.sin(a) * r, (i % 2 ? 1 : -1) * (0.14 + R() * 0.26)))
    }
    const px = [],
      py = [],
      pz = [],
      ng = [],
      nc = [],
      ns = [],
      members = Array.from({ length: NCL }, () => [])
    function addN(x, y, z, g, c, s) {
      const r = Math.hypot(x, y, z),
        lim = 1.8
      if (r > lim) {
        const k = (lim - R() * 0.12) / r
        x *= k
        y *= k
        z *= k
      }
      const i = px.length
      px.push(x)
      py.push(y)
      pz.push(z)
      ng.push(g)
      nc.push(c)
      ns.push(s)
      if (g < NCL) members[g].push(i)
      return i
    }
    for (let c = 0; c < NCL; c++) {
      const C = CL[c],
        chief = c === 0
      const n = chief ? 620 : 380,
        sig = chief ? 0.2 : 0.14
      for (let k = 0; k < (chief ? 5 : 3); k++)
        addN(C.x + rg() * 0.025, C.y + rg() * 0.025, C.z + rg() * 0.025, c, c, chief ? 0.09 : 0.068)
      const core = Math.round(n * 0.4)
      for (let k = 0; k < core; k++)
        addN(C.x + rg() * sig, C.y + rg() * sig, C.z + rg() * sig * 0.9, c, c, 0.016 + R() * 0.016)
      const nd = chief ? 18 : 11,
        per = Math.round((n - core) / nd)
      for (let d = 0; d < nd; d++) {
        const dir = randUnit(),
          len = chief ? 0.68 + R() * 0.6 : 0.32 + R() * 0.42
        const perp = randUnit().cross(dir).normalize(),
          bend = (R() - 0.5) * 0.3
        for (let k = 0; k < per; k++) {
          const u = Math.pow(R(), 0.8),
            off = Math.sin(u * Math.PI) * bend,
            j = 0.018 + 0.035 * u
          addN(
            C.x + dir.x * len * u + perp.x * off + rg() * j,
            C.y + dir.y * len * u + perp.y * off + rg() * j,
            C.z + dir.z * len * u + perp.z * off + rg() * j,
            c,
            c,
            0.012 + R() * 0.012,
          )
        }
      }
    }
    // 背景灰质：中心更密，铺满整个球，让星云连成一片
    for (let k = 0; k < 4200; k++) {
      let x, y, z
      do {
        x = R() * 2 - 1
        y = R() * 2 - 1
        z = R() * 2 - 1
      } while (x * x + y * y + z * z > 1)
      const dd = Math.hypot(x, y, z) || 1,
        rr = Math.pow(dd, 1.35) / dd
      x *= 1.78 * rr
      y *= 1.78 * rr
      z *= 1.45 * rr
      let best = 0,
        bd = 1e9
      for (let c = 0; c < NCL; c++) {
        const d = (x - CL[c].x) ** 2 + (y - CL[c].y) ** 2 + (z - CL[c].z) ** 2
        if (d < bd) {
          bd = d
          best = c
        }
      }
      addN(x, y, z, 13, best, 0.009 + R() * 0.011)
    }
    const N = px.length
    NEU = N
    NX = Float32Array.from(px)
    NY = Float32Array.from(py)
    NZ = Float32Array.from(pz)
    MEM = members
    const ncol = (i) => {
      const c = AGC[nc[i]],
        k = ng[i] === 13 ? 0.72 : 1
      return [c[0] * k, c[1] * k, c[2] * k]
    }

    // 局部连接：空间网格找最近邻
    const LP = [],
      LC = [],
      LG = [],
      LS = []
    function seg(x1, y1, z1, x2, y2, z2, c1, c2, g, s) {
      LP.push(x1, y1, z1, x2, y2, z2)
      LC.push(c1[0], c1[1], c1[2], c2[0], c2[1], c2[2])
      LG.push(g, g)
      LS.push(s, s)
    }
    let syn = 0
    visitNeighbours(px, py, pz, ng, (i, j) => {
      const same = ng[i] === ng[j] && ng[i] < NCL
      seg(
        px[i],
        py[i],
        pz[i],
        px[j],
        py[j],
        pz[j],
        ncol(i),
        ncol(j),
        same ? ng[i] : 13,
        same ? 0.55 : 0.32,
      )
      syn++
    })
    // 远程细丝：让网更密、更乱一点
    for (let k = 0; k < 12000; k++) {
      const i = (R() * N) | 0,
        j = (R() * N) | 0
      const d = Math.hypot(px[i] - px[j], py[i] - py[j], pz[i] - pz[j])
      if (d < 0.22 || d > 0.6) continue
      seg(px[i], py[i], pz[i], px[j], py[j], pz[j], ncol(i), ncol(j), 13, 0.15)
      syn++
    }
    // 突触束：工作流里相邻的两个智能体之间、CHIEF 到每条流程的第一棒
    const pairs = new Map(),
      addPair = (a, b) => {
        const lo = Math.min(a, b),
          hi = Math.max(a, b),
          k = lo + '-' + hi
        if (!pairs.has(k)) pairs.set(k, { a: lo, b: hi })
      }
    WF.forEach((w) => {
      addPair(0, w.path[0])
      for (let k = 0; k < w.path.length - 1; k++) addPair(w.path[k], w.path[k + 1])
    })
    ;[...pairs.values()].forEach((p, bi) => {
      const g = 14 + bi
      if (g >= 48) return
      const strands = [],
        ns2 = p.a === 0 ? 10 : 14
      for (let s = 0; s < ns2; s++) {
        const i0 = members[p.a][(R() * members[p.a].length) | 0],
          i1 = members[p.b][(R() * members[p.b].length) | 0]
        const p0 = new V(px[i0], py[i0], pz[i0]),
          p1 = new V(px[i1], py[i1], pz[i1])
        const mid = p0.clone().add(p1).multiplyScalar(0.5)
        let c
        if (p.a === 0) c = mid.clone().add(randUnit().multiplyScalar(0.14))
        else {
          const m = Math.hypot(mid.x, mid.y) || 0.01,
            push = 0.17 + R() * 0.24 + (1 - Math.min(1, m / 1.2)) * 0.26
          c = new V(
            mid.x + (mid.x / m) * push,
            mid.y + (mid.y / m) * push,
            mid.z + (R() - 0.5) * 0.5,
          )
        }
        strands.push({ p0, c, p1, len: p0.distanceTo(c) + c.distanceTo(p1) })
        const ca = AGC[p.a],
          cb = AGC[p.b],
          SEG = 12
        let lx = p0.x,
          ly = p0.y,
          lz = p0.z
        for (let k = 1; k <= SEG; k++) {
          const u = k / SEG,
            v = 1 - u
          const x = v * v * p0.x + 2 * v * u * c.x + u * u * p1.x,
            y = v * v * p0.y + 2 * v * u * c.y + u * u * p1.y,
            z = v * v * p0.z + 2 * v * u * c.z + u * u * p1.z
          const u0 = (k - 1) / SEG
          seg(
            lx,
            ly,
            lz,
            x,
            y,
            z,
            [
              ca[0] + (cb[0] - ca[0]) * u0,
              ca[1] + (cb[1] - ca[1]) * u0,
              ca[2] + (cb[2] - ca[2]) * u0,
            ],
            [ca[0] + (cb[0] - ca[0]) * u, ca[1] + (cb[1] - ca[1]) * u, ca[2] + (cb[2] - ca[2]) * u],
            g,
            0.16,
          )
          lx = x
          ly = y
          lz = z
        }
        syn++
      }
      const b = { a: p.a, b: p.b, g, strands }
      BUN.push(b)
      BMAP[p.a + '-' + p.b] = b
    })
    SYN = syn

    const lg = new THREE.BufferGeometry()
    lg.setAttribute('position', new THREE.Float32BufferAttribute(LP, 3))
    lg.setAttribute('col', new THREE.Float32BufferAttribute(LC, 3))
    lg.setAttribute('grp', new THREE.Float32BufferAttribute(LG, 1))
    lg.setAttribute('shade', new THREE.Float32BufferAttribute(LS, 1))
    const uni = {
      af: { value: AF },
      uMono: { value: 0 },
      uFade: { value: 8 },
      uTime: { value: 0 },
      uPx: { value: 800 },
      uGain: { value: 1 },
      map: { value: SPRITE },
    }
    brainLines = new THREE.LineSegments(
      lg,
      new THREE.ShaderMaterial({
        uniforms: uni,
        vertexShader: BRAIN_VS_L,
        fragmentShader: BRAIN_FS_L,
        transparent: true,
        depthWrite: false,
        blending: THREE.AdditiveBlending,
      }),
    )
    spin.add(brainLines)

    const pg = new THREE.BufferGeometry(),
      pos = new Float32Array(N * 3),
      col = new Float32Array(N * 3),
      grp = new Float32Array(N),
      sz = new Float32Array(N),
      ph = new Float32Array(N)
    for (let i = 0; i < N; i++) {
      pos[i * 3] = px[i]
      pos[i * 3 + 1] = py[i]
      pos[i * 3 + 2] = pz[i]
      const c = ncol(i)
      col.set(c, i * 3)
      grp[i] = ng[i]
      sz[i] = ns[i]
      ph[i] = R()
    }
    pg.setAttribute('position', new THREE.BufferAttribute(pos, 3))
    pg.setAttribute('col', new THREE.BufferAttribute(col, 3))
    pg.setAttribute('grp', new THREE.BufferAttribute(grp, 1))
    pg.setAttribute('sz', new THREE.BufferAttribute(sz, 1))
    pg.setAttribute('ph', new THREE.BufferAttribute(ph, 1))
    brainPts = new THREE.Points(
      pg,
      new THREE.ShaderMaterial({
        uniforms: uni,
        vertexShader: BRAIN_VS_P,
        fragmentShader: PT_FS,
        transparent: true,
        depthWrite: false,
        blending: THREE.AdditiveBlending,
      }),
    )
    spin.add(brainPts)

    // 信号脉冲：一个点缓冲，头亮尾暗
    signalBuffers = createSignalBuffers()
    sigMat = new THREE.ShaderMaterial({
      uniforms: { map: { value: SPRITE }, uPx: uni.uPx },
      vertexShader: SIG_VS,
      fragmentShader: PT_FS,
      transparent: true,
      depthWrite: false,
      blending: THREE.AdditiveBlending,
    })
    const sp = new THREE.Points(signalBuffers.points, sigMat)
    sp.frustumCulled = false
    spin.add(sp)
    const tl = new THREE.LineSegments(
      signalBuffers.trails,
      new THREE.LineBasicMaterial({
        vertexColors: true,
        transparent: true,
        blending: THREE.AdditiveBlending,
        depthWrite: false,
      }),
    )
    tl.frustumCulled = false
    spin.add(tl)

    probe.p = new V(CL[3].x, CL[3].y, CL[3].z + 0.12)
    probe.a = probe.p.clone()
    probe.b = probe.p.clone()
    probe.c = probe.p.clone()
  }

  /* ---------- HUD 星环 ---------- */
  function lineMat(op, col) {
    return new THREE.LineBasicMaterial({
      color: col || 0xd4e8ff,
      transparent: true,
      opacity: op,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
    })
  }
  function circle(r, z, op, seg = 320) {
    const a = new Float32Array(seg * 3)
    for (let i = 0; i < seg; i++) {
      const t = (i / seg) * TAU
      a[i * 3] = Math.cos(t) * r
      a[i * 3 + 1] = Math.sin(t) * r
      a[i * 3 + 2] = z
    }
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.BufferAttribute(a, 3))
    return new THREE.LineLoop(g, lineMat(op))
  }
  function ticks(r, n, len, every, long, op) {
    const a = []
    for (let i = 0; i < n; i++) {
      const t = (i / n) * TAU,
        l = i % every === 0 ? long : len
      a.push(Math.cos(t) * r, Math.sin(t) * r, 0, Math.cos(t) * (r + l), Math.sin(t) * (r + l), 0)
    }
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(a, 3))
    return new THREE.LineSegments(g, lineMat(op))
  }
  function arcs(r, list, op) {
    const a = []
    list.forEach(([t0, t1]) => {
      const n = Math.max(4, Math.round((t1 - t0) / 0.02))
      for (let i = 0; i < n; i++) {
        const u0 = t0 + ((t1 - t0) * i) / n,
          u1 = t0 + ((t1 - t0) * (i + 1)) / n
        a.push(Math.cos(u0) * r, Math.sin(u0) * r, 0, Math.cos(u1) * r, Math.sin(u1) * r, 0)
      }
    })
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(a, 3))
    return new THREE.LineSegments(g, lineMat(op))
  }
  function polarRing(r0, r1, seg, tex, op) {
    const pos = [],
      uv = [],
      idx = []
    for (let i = 0; i <= seg; i++) {
      const t = (i / seg) * TAU,
        u = 1 - i / seg
      pos.push(Math.cos(t) * r0, Math.sin(t) * r0, 0, Math.cos(t) * r1, Math.sin(t) * r1, 0)
      uv.push(u, 0, u, 1)
    }
    for (let i = 0; i < seg; i++) {
      const a = i * 2
      idx.push(a, a + 2, a + 1, a + 1, a + 2, a + 3)
    }
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3))
    g.setAttribute('uv', new THREE.Float32BufferAttribute(uv, 2))
    g.setIndex(idx)
    return new THREE.Mesh(
      g,
      new THREE.MeshBasicMaterial({
        map: tex,
        transparent: true,
        opacity: op == null ? 1 : op,
        blending: THREE.AdditiveBlending,
        depthWrite: false,
        side: THREE.DoubleSide,
      }),
    )
  }
  const RW = 4096,
    RH = 112,
    TW = 4096,
    TH = 32
  const uOf = (th) => {
    let u = 1 - th / TAU
    return ((u % 1) + 1) % 1
  }

  function buildHud() {
    hud = new THREE.Group()
    world.add(hud)
    hud.add(circle(1.9, 0, 0.55))
    hud.add(circle(1.885, 0, 0.2))
    tickA = ticks(1.915, 240, 0.016, 10, 0.034, 0.55)
    hud.add(tickA)
    // 写入头：条码环正上方的小三角
    {
      const g = new THREE.BufferGeometry()
      g.setAttribute(
        'position',
        new THREE.Float32BufferAttribute(
          [0, 1.962, 0.01, -0.022, 1.94, 0.01, 0.022, 1.94, 0.01],
          3,
        ),
      )
      hud.add(
        new THREE.Mesh(
          g,
          new THREE.MeshBasicMaterial({
            color: 0xa6f1ff,
            transparent: true,
            opacity: 0.9,
            blending: THREE.AdditiveBlending,
            depthWrite: false,
            side: THREE.DoubleSide,
          }),
        ),
      )
    }
    // 条码块环：72 块 × 6 道，每块是 1.4 秒的 token 量；新数据从正上方写入，顺时针流走
    {
      const NST = 6,
        SEG_A = TAU / NSEG,
        w = SEG_A * 0.58,
        pos = [],
        col = [],
        idx = []
      for (let s = 0; s < NSEG; s++)
        for (let k = 0; k < NST; k++) {
          const a0 = Math.PI / 2 + s * SEG_A - w / 2,
            a1 = a0 + w,
            r0 = 1.965 + k * 0.033,
            r1 = r0 + 0.02,
            b = pos.length / 3
          pos.push(
            Math.cos(a0) * r0,
            Math.sin(a0) * r0,
            0,
            Math.cos(a1) * r0,
            Math.sin(a1) * r0,
            0,
            Math.cos(a0) * r1,
            Math.sin(a0) * r1,
            0,
            Math.cos(a1) * r1,
            Math.sin(a1) * r1,
            0,
          )
          for (let q = 0; q < 4; q++) col.push(0.1, 0.1, 0.1)
          idx.push(b, b + 1, b + 2, b + 2, b + 1, b + 3)
        }
      const g = new THREE.BufferGeometry()
      g.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3))
      g.setAttribute(
        'color',
        new THREE.Float32BufferAttribute(col, 3).setUsage(THREE.DynamicDrawUsage),
      )
      g.setIndex(idx)
      barcode = new THREE.Mesh(
        g,
        new THREE.MeshBasicMaterial({
          vertexColors: true,
          transparent: true,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
          side: THREE.DoubleSide,
        }),
      )
      hud.add(barcode)
    }
    // 圆柱框：让环有厚度
    hud.add(circle(2.165, 0.12, 0.3))
    hud.add(circle(2.165, -0.12, 0.3))
    {
      const a = []
      for (let i = 0; i < 90; i++) {
        const t = (i / 90) * TAU
        a.push(
          Math.cos(t) * 2.165,
          Math.sin(t) * 2.165,
          0.12,
          Math.cos(t) * 2.165,
          Math.sin(t) * 2.165,
          -0.12,
        )
      }
      const g = new THREE.BufferGeometry()
      g.setAttribute('position', new THREE.Float32BufferAttribute(a, 3))
      hud.add(new THREE.LineSegments(g, lineMat(0.14)))
    }
    // 雷达扫描弧
    {
      const n = 60,
        a = [],
        c = []
      for (let i = 0; i < n; i++) {
        const t0 = (i / n) * 0.75,
          t1 = ((i + 1) / n) * 0.75
        a.push(
          Math.cos(t0) * 1.87,
          Math.sin(t0) * 1.87,
          0.005,
          Math.cos(t1) * 1.87,
          Math.sin(t1) * 1.87,
          0.005,
        )
        const k = Math.pow(i / n, 2.2)
        c.push(0.65 * k, 0.95 * k, 1 * k, 0.65 * k, 0.95 * k, 1 * k)
      }
      const g = new THREE.BufferGeometry()
      g.setAttribute('position', new THREE.Float32BufferAttribute(a, 3))
      g.setAttribute('color', new THREE.Float32BufferAttribute(c, 3))
      sweep = new THREE.LineSegments(
        g,
        new THREE.LineBasicMaterial({
          vertexColors: true,
          transparent: true,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
        }),
      )
      hud.add(sweep)
    }
    // 文字带：滚动执行记录
    const tc = document.createElement('canvas')
    tc.width = TW
    tc.height = TH
    tapeCtx = tc.getContext('2d')
    tapeTex = new THREE.CanvasTexture(tc)
    tapeTex.anisotropy = renderer?.capabilities.getMaxAnisotropy() ?? 1
    tapeRing = polarRing(2.18, 2.28, 360, tapeTex, 0.85)
    tapeRing.position.z = 0.03
    hud.add(tapeRing)
    // 扇区 + 通道环（静止）
    const rc = document.createElement('canvas')
    rc.width = RW
    rc.height = RH
    ringCtx = rc.getContext('2d')
    ringTex = new THREE.CanvasTexture(rc)
    ringTex.anisotropy = tapeTex.anisotropy
    ringRing = polarRing(2.31, 2.69, 512, ringTex, 1)
    ringRing.position.z = -0.04
    spin.add(ringRing)
    // 虚线轨
    {
      const dc = document.createElement('canvas')
      dc.width = 2048
      dc.height = 8
      const x = dc.getContext('2d')
      x.fillStyle = '#fff'
      for (let px = 0; px < 2048;) {
        const w = 4 + R() * 40,
          gap = 3 + R() * 22
        if (R() < 0.82) {
          x.globalAlpha = 0.3 + R() * 0.6
          x.fillRect(px, 1, w, 6)
        }
        px += w + gap
      }
      const dt = new THREE.CanvasTexture(dc)
      dashRing = polarRing(2.71, 2.73, 360, dt, 0.55)
      dashRing.position.z = -0.07
      hud.add(dashRing)
    }
    tickB = ticks(2.765, 360, 0.015, 10, 0.035, 0.42)
    tickB.position.z = -0.1
    hud.add(tickB)
    hud.add(circle(2.76, -0.1, 0.25))
    arcsA = arcs(
      2.85,
      [
        [0.1, 0.9],
        [1.3, 1.5],
        [2.2, 3.4],
        [3.9, 4.2],
        [4.6, 5.8],
      ],
      0.45,
    )
    arcsA.position.z = -0.14
    hud.add(arcsA)
    arcsB = arcs(
      2.91,
      [
        [0.5, 0.62],
        [1.0, 2.1],
        [2.7, 2.8],
        [3.2, 4.4],
        [5.1, 5.3],
        [5.6, 6.1],
      ],
      0.3,
    )
    arcsB.position.z = -0.18
    hud.add(arcsB)
    // 通道落点：交付光束打到这里会闪
    CH.forEach((ch, j) => {
      const p = new THREE.Vector3(Math.cos(chanAng[j]) * 2.614, Math.sin(chanAng[j]) * 2.614, -0.04)
      chanPos.push(p)
      const s = new THREE.Sprite(
        new THREE.SpriteMaterial({
          map: SPRITE,
          color: new THREE.Color(ch.col),
          transparent: true,
          opacity: 0,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
        }),
      )
      s.position.copy(p)
      s.scale.setScalar(0.1)
      spin.add(s)
      chanSpr.push(s)
    })
    // 中心核：CHIEF 越忙越亮
    coreSpr = new THREE.Sprite(
      new THREE.SpriteMaterial({
        map: SPRITE,
        color: 0xcfe0ff,
        transparent: true,
        opacity: 0.16,
        blending: THREE.AdditiveBlending,
        depthWrite: false,
      }),
    )
    coreSpr.scale.setScalar(2.5)
    world.add(coreSpr)
    // 流星命中点的闪光
    for (let k = 0; k < 16; k++) {
      const sp = new THREE.Sprite(
        new THREE.SpriteMaterial({
          map: SPRITE,
          color: 0xffffff,
          transparent: true,
          opacity: 0,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
        }),
      )
      sp.visible = false
      hud.add(sp)
      hits.push({ s: sp, t: 9 })
    }
    // 巡检扫描圈
    for (let k = 0; k < 4; k++) {
      const m = new THREE.Mesh(
        new THREE.RingGeometry(0.93, 1, 64),
        new THREE.MeshBasicMaterial({
          color: 0x45e6f5,
          transparent: true,
          opacity: 0,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
          side: THREE.DoubleSide,
        }),
      )
      m.visible = false
      spin.add(m)
      scans.push({ m, t: 9 })
    }
  }

  function buildSky() {
    // 速度线：从环外往远处飞，交付时加速
    const n = 300,
      dir = [],
      r0 = [],
      len = [],
      spd = [],
      endp = [],
      pos = []
    for (let i = 0; i < n; i++) {
      let d
      if (R() < 0.78) {
        const t = R() * TAU,
          e = (R() - 0.5) * 0.9
        d = [Math.cos(t) * Math.cos(e), Math.sin(t) * Math.cos(e), Math.sin(e)]
      } else {
        const u = randUnit()
        d = [u.x, u.y, u.z]
      }
      const r = R() * 15,
        l = 0.2 + R() * 0.9,
        s = 0.25 + R() * 0.7
      for (let e = 0; e < 2; e++) {
        dir.push(...d)
        r0.push(r)
        len.push(l)
        spd.push(s)
        endp.push(e)
        pos.push(0, 0, 0)
      }
    }
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3))
    g.setAttribute('dir', new THREE.Float32BufferAttribute(dir, 3))
    g.setAttribute('r0', new THREE.Float32BufferAttribute(r0, 1))
    g.setAttribute('len', new THREE.Float32BufferAttribute(len, 1))
    g.setAttribute('spd', new THREE.Float32BufferAttribute(spd, 1))
    g.setAttribute('endp', new THREE.Float32BufferAttribute(endp, 1))
    streaks = new THREE.LineSegments(
      g,
      new THREE.ShaderMaterial({
        uniforms: { uTime: { value: 0 }, uBoost: { value: 0 } },
        vertexShader: STREAK_VS,
        fragmentShader: STREAK_FS,
        transparent: true,
        depthWrite: false,
        blending: THREE.AdditiveBlending,
      }),
    )
    streaks.frustumCulled = false
    scene.add(streaks)
    const dn = 1400,
      dp = new Float32Array(dn * 3)
    for (let i = 0; i < dn; i++) {
      const u = randUnit(),
        r = 7 + R() * 26
      dp[i * 3] = u.x * r
      dp[i * 3 + 1] = u.y * r
      dp[i * 3 + 2] = u.z * r
    }
    const dg = new THREE.BufferGeometry()
    dg.setAttribute('position', new THREE.BufferAttribute(dp, 3))
    dust = new THREE.Points(
      dg,
      new THREE.PointsMaterial({
        size: 0.06,
        map: SPRITE,
        color: 0x7f93b0,
        transparent: true,
        opacity: 0.55,
        blending: THREE.AdditiveBlending,
        depthWrite: false,
        sizeAttenuation: true,
      }),
    )
    scene.add(dust)
  }

  /* ---------- 建场景，主窗口可在没有 WebGL 时沿用同一份几何和镜头 ---------- */
  function useCanvas(ctx) {
    software = createCanvasOrbit(ctx, {
      brainLines,
      brainPts,
      signalBuffers,
      spin,
      hud,
      barcode,
      bands: [tapeRing, ringRing, dashRing],
    })
    loop = createFrameLoop(frame, 20)
    showTargets = parkWhenHidden(signal, software.release)
    densityLimit = Math.min(densityLimit, 1.25)
    cv.dataset.renderer = 'canvas'
  }
  try {
    const surface = createOrbitSurface(cv, desktop)
    cv = surface.canvas
    renderer = surface.renderer
    scene = new THREE.Scene()
    camera = new THREE.PerspectiveCamera(38, 16 / 9, 0.05, 200)
    camera.position.set(0, 0, 10)
    world = new THREE.Group()
    scene.add(world)
    spin = new THREE.Group()
    world.add(spin)
    buildBrain()
    buildHud()
    if (!desktop && renderer) buildSky()
    if (surface.ctx) useCanvas(surface.ctx)
    if (renderer && EffectComposer && UnrealBloomPass && RenderPass) {
      composer = new EffectComposer(renderer)
      composer.addPass(new RenderPass(scene, camera))
      bloomPass = new UnrealBloomPass(new THREE.Vector2(512, 512), 0.62, 0.42, 0.3)
      composer.addPass(bloomPass)
      if (desktop) composer.addPass(desktop.composite)
      showTargets = manageTargets(composer, bloomPass, glLife.signal)
    } else bloomOn = false
    if (renderer) cv.dataset.renderer = 'webgl'
    glOK = true
  } catch (e) {
    console.error(e)
    $('#glFail').hidden = false
  }

  /* ---------- 信号 ---------- */
  const tmpV = glOK ? new THREE.Vector3() : null,
    tmpW = glOK ? new THREE.Vector3() : null
  const signalPosition = (slot) => (slot === CRAWLER ? probe.p : CL[slot])
  function clearPulses() {
    signals.length = 0
    for (const a of AG) a.flash = a.hitT = 0
    for (const scan of scans) scan.m.visible = false
  }
  function sendSignal(a, b, colHex, cb, kind) {
    rateCur++
    lastHand = { a, b, col: colHex, t: 3 }
    if (!glOK) {
      setTimeout(cb, 1100)
      return
    }
    const bun = BMAP[Math.min(a, b) + '-' + Math.max(a, b)]
    const col = hex3(colHex)
    if (!bun) {
      const A = signalPosition(a).clone(),
        B = signalPosition(b).clone()
      signals.push({
        kind,
        path: (u, o) => o.lerpVectors(A, B, u),
        u: 0,
        dur: 1.2,
        col,
        cb,
        tr: 9,
        gap: 0.022,
        head: 0.085,
        bun: -1,
        to: b,
      })
      return
    }
    const s = bun.strands[(Math.random() * bun.strands.length) | 0],
      fwd = bun.a === a
    const path = (u, o) => {
      const t = fwd ? u : 1 - u,
        v = 1 - t
      o.set(
        v * v * s.p0.x + 2 * v * t * s.c.x + t * t * s.p1.x,
        v * v * s.p0.y + 2 * v * t * s.c.y + t * t * s.p1.y,
        v * v * s.p0.z + 2 * v * t * s.c.z + t * t * s.p1.z,
      )
    }
    signals.push({
      kind,
      path,
      u: 0,
      dur: clamp(s.len / 1.5, 0.8, 1.8),
      col,
      cb,
      tr: 10,
      gap: 0.024,
      head: kind === 'bad' ? 0.1 : 0.085,
      bun: bun.g,
      to: b,
    })
  }
  function sendRay(ai, ch) {
    rateCur++

    if (!glOK) return
    const A = CL[ai].clone(),
      M = chanPos[ch].clone(),
      F = M.clone().multiplyScalar(2.3)
    signals.push({
      kind: 'ray',
      path: (u, o) => {
        if (u < 0.5) o.lerpVectors(A, M, u / 0.5)
        else o.lerpVectors(M, F, (u - 0.5) / 0.5)
      },
      u: 0,
      dur: 1.9,
      col: hex3(CH[ch].col),
      cb: null,
      tr: 14,
      gap: 0.018,
      head: 0.1,
      bun: -1,
      to: -1,
      mid: 0.5,
      onMid: () => {
        chanFlash[ch] = 1
      },
    })
    meteorBurst(ai, ch)
  }
  function scanAt(k) {
    if (!glOK) return
    const s = scans.find((q) => q.t > 1.2) || scans[0]
    s.t = 0
    s.m.visible = true
    s.m.position.copy(signalPosition(k))
  }

  /* ---------- 算力粒子：忙碌的智能体之间来回跑的小光点 + 冲出星环的流星 ---------- */
  // m=0 团内火花（直线）、m=1 突触束上的算力流（沿束弯曲）、m=2 流星（从神经团冲出星环外）
  const PMAX = 1800
  // 背景粒子密度：0 = 第一版的样子（只有任务脉冲）。想更热闹就把数字调大，比如 {chatter: 20, spark: 10, meteor: 1.2, burst: 2}
  const AMBIENT = { chatter: 0, spark: 0, meteor: 0, burst: 0 }
  // Keep the same pool limit and reuse order without reserving dormant particles.
  const parts = []
  const createParticle = () => ({
    on: false,
    m: 0,
    ax: 0,
    ay: 0,
    az: 0,
    cx: 0,
    cy: 0,
    cz: 0,
    bx: 0,
    by: 0,
    bz: 0,
    u: 0,
    dur: 1,
    col: [1, 1, 1],
    sz: 0.03,
    al: 1,
    tr: 4,
    gap: 0.03,
  })
  let pFree = 0,
    partAlive = 0,
    partScale = 1,
    chatAcc = 0,
    sparkAcc = 0,
    metAcc = 0
  const busy = (i) => i === 0 || !!AG[i].cur
  const whiten = (c, k) => [c[0] + (1 - c[0]) * k, c[1] + (1 - c[1]) * k, c[2] + (1 - c[2]) * k]
  function pGet() {
    for (let n = 0; n < PMAX; n++) {
      const i = (pFree + n) % PMAX
      const particle = (parts[i] ??= createParticle())
      if (!particle.on) {
        pFree = (i + 1) % PMAX
        particle.on = true
        particle.u = 0
        return particle
      }
    }
    return null
  }
  function busyList() {
    const l = []
    for (let i = 0; i < NCL; i++) if (busy(i)) l.push(i)
    return l
  }
  function spawnChatter() {
    // 挑一条两端至少有一个在忙的突触束，从忙的那头往外送
    let b = null
    for (let t = 0; t < 6; t++) {
      const q = BUN[(Math.random() * BUN.length) | 0]
      if (busy(q.a) || busy(q.b)) {
        b = q
        break
      }
    }
    if (!b) b = BUN[(Math.random() * BUN.length) | 0]
    const s = b.strands[(Math.random() * b.strands.length) | 0],
      fwd = busy(b.a) && (!busy(b.b) || Math.random() < 0.5)
    const p = pGet()
    if (!p) return
    const A = fwd ? s.p0 : s.p1,
      B = fwd ? s.p1 : s.p0
    p.m = 1
    p.ax = A.x
    p.ay = A.y
    p.az = A.z
    p.cx = s.c.x
    p.cy = s.c.y
    p.cz = s.c.z
    p.bx = B.x
    p.by = B.y
    p.bz = B.z
    p.dur = clamp(s.len / rnd(1.9, 3.4), 0.35, 1.2)
    p.col = whiten(AGC[fwd ? b.a : b.b], 0.22)
    p.sz = rnd(0.05, 0.075)
    p.al = rnd(0.7, 1)
    p.tr = 6
    p.gap = 0.04
  }
  function spawnSpark(l) {
    const c = l.length ? l[(Math.random() * l.length) | 0] : 0,
      mem = MEM[c]
    const i0 = mem[(Math.random() * mem.length) | 0],
      i1 = mem[(Math.random() * mem.length) | 0]
    const p = pGet()
    if (!p) return
    p.m = 0
    p.ax = NX[i0]
    p.ay = NY[i0]
    p.az = NZ[i0]
    p.bx = NX[i1]
    p.by = NY[i1]
    p.bz = NZ[i1]
    p.dur = rnd(0.25, 0.6)
    p.col = whiten(AGC[c], 0.35)
    p.sz = rnd(0.04, 0.06)
    p.al = rnd(0.6, 1)
    p.tr = 3
    p.gap = 0.06
  }
  function spawnMeteor(c, ang) {
    const p = pGet()
    if (!p) return
    const C = CL[c],
      th =
        ang != null
          ? ang + rnd(-0.28, 0.28)
          : c === 0
            ? Math.random() * TAU
            : Math.atan2(C.y, C.x) + rnd(-0.6, 0.6)
    const ox = C.x + rnd(-0.18, 0.18),
      oy = C.y + rnd(-0.18, 0.18),
      oz = C.z + rnd(-0.15, 0.15)
    const ez = rnd(-0.35, 0.35),
      L = rnd(4.6, 7.2),
      dx = Math.cos(th) * Math.cos(ez),
      dy = Math.sin(th) * Math.cos(ez),
      dz = Math.sin(ez),
      bend = rnd(-0.5, 0.5)
    p.m = 2
    p.ax = ox
    p.ay = oy
    p.az = oz
    p.bx = ox + dx * L
    p.by = oy + dy * L
    p.bz = oz + dz * L
    p.cx = ox + dx * L * 0.5 - dy * bend
    p.cy = oy + dy * L * 0.5 + dx * bend
    p.cz = oz + dz * L * 0.5
    p.dur = rnd(1.3, 2.3)
    p.col = whiten(AGC[c], 0.12)
    p.sz = rnd(0.08, 0.11)
    p.al = 1
    p.tr = 12
    p.gap = 0.018
    p.lr = 0
    p.hit = false
  }
  function hitRing(th, col) {
    // 世界角度换成能量格自己的格子编号（能量格本身在转）
    const local = th - barcode.rotation.z - Math.PI / 2,
      SA = TAU / NSEG
    const s0 = ((Math.round(local / SA) % NSEG) + NSEG) % NSEG
    ;[
      [0, 1],
      [-1, 0.45],
      [1, 0.45],
    ].forEach(([d, k]) => {
      const s = (s0 + d + NSEG) % NSEG
      if (k >= segFlash[s]) {
        segFlash[s] = k
        segCol[s] = col
      }
    })
    const h = hits.find((q) => q.t >= 0.55) || hits[0]
    if (!h) return
    h.t = 0
    h.s.visible = true
    h.s.material.color.setRGB(col[0], col[1], col[2])
    h.s.position.set(Math.cos(th) * HIT_R, Math.sin(th) * HIT_R, 0.02)
  }
  function meteorBurst(c, ch) {
    if (!glOK) return
    for (let k = 0; k < AMBIENT.burst; k++) spawnMeteor(c, chanAng[ch])
  }
  function partStep(dt) {
    if (!glOK || !(parts.length || AMBIENT.chatter || AMBIENT.spark || AMBIENT.meteor)) return
    const live = liveN(),
      l = busyList()
    chatAcc += dt * AMBIENT.chatter * (1 + 0.2 * live) * partScale
    sparkAcc += dt * AMBIENT.spark * (1 + 0.2 * live) * partScale
    metAcc += dt * AMBIENT.meteor * (1 + 0.2 * live) * partScale
    for (; chatAcc >= 1; chatAcc--) spawnChatter()
    for (; sparkAcc >= 1; sparkAcc--) spawnSpark(l)
    for (; metAcc >= 1; metAcc--) spawnMeteor(l.length ? l[(Math.random() * l.length) | 0] : 0)
    let n = 0
    for (const p of parts) {
      if (!p.on) continue
      p.u += dt / p.dur
      if (p.m === 2 && !p.hit && p.u <= 1) {
        pEval(p, p.u, tmpV)
        const r = Math.hypot(tmpV.x, tmpV.y)
        if (p.lr < HIT_R && r >= HIT_R) {
          p.hit = true
          hitRing(Math.atan2(tmpV.y, tmpV.x) + spin.rotation.z, p.col)
        }
        p.lr = r
      }
      if (p.u >= 1 + p.tr * p.gap) p.on = false
      else n++
    }
    partAlive = n
  }
  function pEval(p, u, o) {
    if (p.m === 0) {
      o.set(p.ax + (p.bx - p.ax) * u, p.ay + (p.by - p.ay) * u, p.az + (p.bz - p.az) * u)
      return
    }
    const v = 1 - u
    o.set(
      v * v * p.ax + 2 * v * u * p.cx + u * u * p.bx,
      v * v * p.ay + 2 * v * u * p.cy + u * u * p.by,
      v * v * p.az + 2 * v * u * p.cz + u * u * p.bz,
    )
  }

  /* ---------- 镜头 ---------- */
  const MODES = [
    { id: 'orbit', zh: '环绕' },
    { id: 'front', zh: '正视' },
    { id: 'tilt', zh: '斜看' },
    { id: 'close', zh: '贴近' },
  ]
  let modeI = reduce ? 1 : 0
  const cam = glOK
    ? {
        pos: new THREE.Vector3(0, 0.4, 14),
        tgt: new THREE.Vector3(),
        want: new THREE.Vector3(),
        wantT: new THREE.Vector3(),
        yaw: 0,
        pitch: 0,
        zoom: 1,
        userT: 0,
      }
    : null
  let initialFit = false,
    manual = false,
    fixedT = 0
  let fitD = 10,
    W = 1,
    H = 1,
    narrow = false,
    bs = 0.5,
    sizeGain = 1
  function camWant(t) {
    if (manual) t = fixedT
    const D = fitD * cam.zoom
    let az = 0,
      el = 0,
      r = D,
      tx = 0,
      ty = 0
    switch (MODES[modeI].id) {
      case 'orbit':
        az = desktop ? 0.32 + 0.05 * Math.sin(t * 0.3) : 0.42 * Math.sin(t * 0.07)
        el = 0.2 + 0.12 * Math.sin(t * 0.051)
        break
      case 'front':
        az = 0.03 * Math.sin(t * 0.13)
        el = 0.025 * Math.cos(t * 0.11)
        break
      case 'tilt':
        az = desktop ? 0.65 + 0.045 * Math.sin(t * 0.18) : 0.8 + 0.06 * Math.sin(t * 0.09)
        el = 0.28 + 0.05 * Math.sin(t * 0.07)
        r = D
        tx = desktop ? -0.04 : -0.15
        ty = desktop ? 0.04 : 0.14
        break
      case 'close':
        az = 1.02 + 0.12 * Math.sin(t * 0.05)
        el = -0.16 + 0.07 * Math.sin(t * 0.07)
        if (!desktop) {
          r = D * 0.45
          tx = 1.1
          ty = 0.35
        }
        break
    }
    az += cam.yaw
    el = clamp(el + cam.pitch, -1.25, 1.25)
    cam.want.set(
      r * Math.sin(az) * Math.cos(el) + tx,
      r * Math.sin(el) + ty,
      r * Math.cos(az) * Math.cos(el),
    )
    cam.wantT.set(tx, ty, 0)
  }

  /* ================= 4. DOM 面板 ================= */
  const nr = $('#nr'),
    board = $('#board'),
    fitIn = $('#fitIn')
  const clsEl = $('#cls'),
    feedEl = $('#feed'),
    tip = $('#tip')
  const rows = AG.map((a, i) => {
    const el = document.createElement('div')
    el.className = 'cl idle'
    el.style.setProperty('--c', a.col)
    el.innerHTML = `<span class="sw"></span><b class="k">${a.k}</b><span class="z">${a.zh} · ${a.role}</span><span class="pc">—</span><span class="bar"><i></i></span><span class="st">—</span>`
    clsEl.appendChild(el)
    return {
      el,
      pc: el.querySelector('.pc'),
      bar: el.querySelector('.bar i'),
      st: el.querySelector('.st'),
    }
  })
  let rowY = AG.map((_, i) => 31 + i * 48 + 22) // 每行中心的 y，布局变了会重新量
  $('#ltMeta').textContent = `13 团 + 1 探针 · ${fmt(NEU)} 神经元`

  function renderList() {
    paintRows()
  }
  function renderFeed() {
    feedDirty = false
  }
  function renderCap() {
    capDirty = false
  }
  const heatCv = $('#heat'),
    heatX = heatCv.getContext('2d')
  const sparkCv = $('#spark'),
    sparkX = sparkCv.getContext('2d')
  // 画板被整体缩放过，按「缩放后的实际像素」出图才清楚
  function sizeCv(cv, x) {
    const w = cv.clientWidth || 1,
      h = cv.clientHeight || 1,
      k = clamp((window.devicePixelRatio || 1) * bs, 1, 3)
    if (cv.width !== Math.round(w * k)) cv.width = Math.round(w * k)
    if (cv.height !== Math.round(h * k)) cv.height = Math.round(h * k)
    x.setTransform(k, 0, 0, k, 0, 0)
    return [w, h]
  }
  let heatWH = [1, 1],
    sparkWH = [1, 1]
  function heatCol(v) {
    // 暗 → 冰蓝 → 琥珀：越烧 token 越热
    if (v < 0.04) return 'rgba(186,212,240,.05)'
    if (v < 1) {
      const k = v
      return `rgba(${Math.round(30 + 136 * k)},${Math.round(70 + 171 * k)},${Math.round(100 + 155 * k)},${(0.25 + 0.65 * k).toFixed(2)})`
    }
    const k = clamp(v - 1, 0, 0.5) * 2
    return `rgb(${Math.round(166 + 89 * k)},${Math.round(241 - 60 * k)},${Math.round(255 - 184 * k)})`
  }
  function renderHeat() {
    paintHeat()
  }
  function renderSpark() {
    const [w, h] = sparkWH,
      x = sparkX,
      n = rateBins.length,
      mx = Math.max(6, ...rateBins)
    x.clearRect(0, 0, w, h)
    x.strokeStyle = 'rgba(186,212,240,.12)'
    x.lineWidth = 1
    for (let k = 1; k < 3; k++) {
      x.beginPath()
      x.moveTo(0, (h * k) / 3 + 0.5)
      x.lineTo(w, (h * k) / 3 + 0.5)
      x.stroke()
    }
    const pt = (i) => [(i / (n - 1)) * (w - 4), h - 3 - (rateBins[i] / mx) * (h - 8)]
    const g = x.createLinearGradient(0, 0, 0, h)
    g.addColorStop(0, 'rgba(166,241,255,.28)')
    g.addColorStop(1, 'rgba(166,241,255,0)')
    x.beginPath()
    x.moveTo(0, h)
    for (let i = 0; i < n; i++) x.lineTo(...pt(i))
    x.lineTo(w - 4, h)
    x.closePath()
    x.fillStyle = g
    x.fill()
    x.beginPath()
    for (let i = 0; i < n; i++) {
      const [px, py] = pt(i)
      i ? x.lineTo(px, py) : x.moveTo(px, py)
    }
    x.strokeStyle = '#a6f1ff'
    x.lineWidth = 1.2
    x.stroke()
    const [ex, ey] = pt(n - 1)
    x.fillStyle = '#fff'
    x.beginPath()
    x.arc(ex, ey, 2.4, 0, TAU)
    x.fill()
  }
  let fps = 60,
    fpsN = 0,
    fpsT = 0,
    lowT = 0,
    autoNote = ''
  function renderBottom() {
    paintStats()
  }
  function drawAt(c, x, y, flip, fn) {
    for (const xx of [x, x - RW, x + RW]) {
      if (xx < -420 || xx > RW + 420) continue
      c.save()
      c.translate(xx, y)
      if (flip) c.rotate(Math.PI)
      fn(c)
      c.restore()
    }
  }
  const spinA = () => (spin ? spin.rotation.z : 0)
  let lastFlips
  function drawRing(force = true) {
    if (!glOK || !playing) return
    // The mesh rotates in WebGL. Between data, hover and font updates the
    // engraving changes only when a label flips or a highlight is fading.
    const angle = spinA()
    const flips = chanAng.map((th) => Math.sin(th + angle) < 0)
    for (let k = 0; k < sectorCount(); k++) flips.push(Math.sin(secAng(k) + angle) < -1e-4)
    const fading = AG.some((a) => a.hitT > 0 || a.bad > 0.05) || chanFlash.some((f) => f > 0)
    if (!force && !fading && lastFlips && flips.every((flip, i) => flip === lastFlips[i])) return
    lastFlips = fading ? null : flips
    const c = ringCtx
    c.clearRect(0, 0, RW, RH)
    // 外圈刻度
    c.fillStyle = 'rgba(200,225,255,.22)'
    for (let x = 0; x < RW; x += 16) c.fillRect(x, 2, 1.5, x % 128 === 0 ? 9 : 4)
    c.fillRect(0, 44, RW, 1)
    // 通道
    CH.forEach((ch, j) => {
      const th = chanAng[j],
        f = chanFlash[j]
      drawAt(c, uOf(th) * RW, 25, flips[j], (q) => {
        q.strokeStyle = rgba(ch.col, 0.5 + 0.5 * f)
        q.lineWidth = 2
        q.beginPath()
        q.moveTo(-150, -9)
        q.lineTo(-150, -13)
        q.lineTo(150, -13)
        q.lineTo(150, -9)
        q.moveTo(-150, 9)
        q.lineTo(-150, 13)
        q.lineTo(150, 13)
        q.lineTo(150, 9)
        q.stroke()
        if (f > 0.02) {
          q.fillStyle = rgba(ch.col, 0.32 * f)
          q.fillRect(-150, -13, 300, 26)
        }
        q.font = `700 19px ${MONO}`
        q.textAlign = 'center'
        q.textBaseline = 'middle'
        q.fillStyle = f > 0.3 ? '#ffffff' : 'rgba(225,236,250,.82)'
        q.fillText(`${ch.en} ${ch.zh} · ${fmt(chanN[j])}`, 0, 1)
      })
    })
    // 智能体扇区
    const sw = RW / sectorCount()
    for (let k = 0; k < sectorCount(); k++) {
      const a = AG[k],
        th = secAng(k),
        on = k === 0 || !!a.cur,
        flip = flips[CH.length + k]
      const prog = k === 0 ? 1 - clamp(chiefT / chiefDur, 0, 1) : a.cur ? a.prog : 0,
        hit = clamp(a.hitT, 0, 1)
      drawAt(c, uOf(th) * RW, 78, flip, (q) => {
        const w = sw * 0.93,
          y0 = 26
        if (hit > 0) {
          q.fillStyle = rgba(a.col, 0.12 * hit)
          q.fillRect(-w / 2, -30, w, 60)
        }
        q.fillStyle = 'rgba(200,225,255,.14)'
        q.fillRect(-w / 2, y0, w, 4)
        q.fillStyle =
          a.bad > 0.05 ? rgba('#ff4d5e', 0.6 + 0.4 * a.bad) : rgba(a.col, on ? 0.95 : 0.4)
        q.fillRect(-w / 2, y0, w * (on ? prog : 0), 4)
        const tone = desktop?.engrave(q, w, k)
        q.fillStyle = rgba(tone?.ink ?? a.col, 0.9)
        q.fillRect(-w / 2, -24, 3, 46)
        q.textBaseline = 'middle'
        q.textAlign = 'left'
        q.font = `800 24px ${MONO}`
        q.fillStyle = on ? '#ffffff' : 'rgba(225,236,250,.5)'
        q.fillText(a.k, -w / 2 + 14, -10)
        const kw = q.measureText(a.k).width
        q.font = `600 21px ${CJK}`
        q.fillStyle = tone?.color ?? (on ? 'rgba(225,236,250,.8)' : 'rgba(225,236,250,.4)')
        q.fillText(tone?.title ?? a.zh, -w / 2 + 24 + kw, -9, w - 32 - kw)
        q.font = `500 17px ${MONO}`
        q.fillStyle = 'rgba(200,220,240,.62)'
        const st = tone?.detail ?? a.label
        q.fillText(st, -w / 2 + 14, 13, w - 22)
        q.textAlign = 'right'
        for (let p = 0; p < Math.min(6, a.inbox.length); p++) {
          q.fillStyle = rgba(a.col, 0.85)
          q.fillRect(w / 2 - 12 - p * 11, 8, 7, 7)
        }
      })
    }
    ringTex.needsUpdate = true
  }
  function drawTape() {
    if (!glOK || !playing) return
    tapeDirty = false
    const c = tapeCtx
    c.clearRect(0, 0, TW, TH)
    c.font = `600 20px ${MONO}`
    c.textBaseline = 'middle'
    const items = tape.length ? tape : [(desktop?.title ?? 'SPECRUNE RING') + ' · 等待本机会话']
    let x = 6,
      k = 0
    while (x < TW) {
      const s = items[k % items.length]
      k++
      c.fillStyle = 'rgba(166,241,255,.85)'
      c.fillRect(x, 9, 2, 14)
      c.fillStyle = 'rgba(225,236,250,.78)'
      c.fillText(s, x + 10, 16.5)
      x += c.measureText(s).width + 40
      c.fillStyle = 'rgba(200,225,255,.3)'
      for (let t = 0; t < 4; t++) c.fillRect(x - 26 + t * 5, 14, 2, 5)
      if (k > 200) break
    }
    tapeTex.needsUpdate = true
  }

  /* ================= 5. 主循环 ================= */
  let focus = -1,
    hover = -1,
    needsT = 1,
    uiAcc = 0,
    tapeAcc = 0
  loop ??= createFrameLoop(frame, desktop?.fps)
  let playing = false,
    hasSize = false,
    projected = false
  function canRender() {
    return playing && hasSize && glOK && !contextLost && !ui.graphMode
  }
  function redraw(seconds) {
    needsT = seconds
    const active = canRender()
    showTargets?.(active)
    if (active) loop.wake()
    else {
      loop.stop()
      projected = false
      if (drag || hover >= 0) cancelGesture()
    }
  }
  function writeSignals() {
    const { points: sigGeo, trails: trGeo } = signalBuffers
    const P = sigGeo.attributes.position.array,
      C = sigGeo.attributes.col.array,
      S = sigGeo.attributes.sz.array,
      A = sigGeo.attributes.al.array
    const LP = trGeo.attributes.position.array,
      LC = trGeo.attributes.color.array
    let n = 0,
      m = 0
    const put = (p, col, sz, al) => {
      if (n >= S.length) return
      P[n * 3] = p.x
      P[n * 3 + 1] = p.y
      P[n * 3 + 2] = p.z
      C[n * 3] = col[0]
      C[n * 3 + 1] = col[1]
      C[n * 3 + 2] = col[2]
      S[n] = sz
      A[n] = al
      n++
    }
    // 拖尾光线：两端亮度不同，叠加混合下就是一条渐隐的彗尾
    const line = (p, q, col, a0, a1) => {
      if (m * 6 >= LP.length) return
      const o = m * 6
      LP[o] = p.x
      LP[o + 1] = p.y
      LP[o + 2] = p.z
      LP[o + 3] = q.x
      LP[o + 4] = q.y
      LP[o + 5] = q.z
      LC[o] = col[0] * a0
      LC[o + 1] = col[1] * a0
      LC[o + 2] = col[2] * a0
      LC[o + 3] = col[0] * a1
      LC[o + 4] = col[1] * a1
      LC[o + 5] = col[2] * a1
      m++
    }
    const cy = hex3(CYAN),
      pt = probe.trail,
      pl = pt.length
    pt.forEach((q, k) => {
      const f = 1 - k / pl
      put(q, cy, k === 0 ? 0.14 : 0.06 * f, k === 0 ? 1.6 : 0.6 * f)
      if (k) line(pt[k - 1], q, cy, 1.2 * (f + 1 / pl), 1.2 * f)
    })
    // 任务脉冲：最大最亮，一眼能和背景粒子分开
    for (const s of signals) {
      const col = s.col
      for (let k = 0; k < s.tr; k++) {
        const u = s.u - k * s.gap
        if (u < 0) break
        s.path(Math.min(1, u), tmpV)
        const f = 1 - k / s.tr
        put(tmpV, col, k === 0 ? s.head : s.head * 0.45 * f, k === 0 ? 1.9 : 0.9 * f)
        if (k) line(tmpW, tmpV, col, 1.3 * (f + 1 / s.tr), 1.3 * f)
        tmpW.copy(tmpV)
      }
    }
    // 算力粒子
    for (const q of parts) {
      if (!q.on) continue
      for (let k = 0; k < q.tr; k++) {
        const u = q.u - k * q.gap
        if (u < 0) break
        const uu = Math.min(1, u)
        pEval(q, uu, tmpV)
        const f = 1 - k / q.tr,
          fade = q.m === 2 ? Math.min(1, uu * 5) * (uu > 0.72 ? (1 - uu) / 0.28 : 1) : 1
        if (k === 0) put(tmpV, q.col, q.sz, 1.6 * q.al * fade)
        else if (q.m === 0) put(tmpV, q.col, q.sz * 0.55 * f, 0.8 * f * q.al)
        else line(tmpW, tmpV, q.col, (f + 1 / q.tr) * q.al * fade, f * q.al * fade)
        tmpW.copy(tmpV)
      }
    }
    signalBuffers.update(n, m)
  }

  function updateScene(dt) {
    // 神经团活跃度：干活时按节律放电，刚收到信号时闪一下
    for (let i = 0; i < NCL; i++) {
      const a = AG[i]
      let t =
        i === 0
          ? 0.45 + 0.1 * Math.sin(animT * 2.2)
          : a.cur
            ? 0.48 + 0.26 * Math.sin(animT * 7 + i * 1.7)
            : a.inbox.length
              ? 0.14
              : 0.05
      t += a.flash * 1.4 + a.bad * 0.7
      AF[i * 2] += (t - AF[i * 2]) * (1 - Math.exp(-dt * 6))
    }
    AF[26] = 0.16 + boost * 0.12
    for (const b of BUN) {
      const g = b.g,
        cur = AF[g * 2] * Math.exp(-dt * 1.6)
      AF[g * 2] = Math.max(cur, bunHot[g] * 0.85)
      bunHot[g] = 0
    }
    // 聚焦：其他神经团和突触束压暗
    for (let g = 0; g < 48; g++) {
      let tgt = 1
      if (focus >= 0) {
        if (g < NCL) tgt = g === focus ? 1 : 0.2
        else if (g === 13) tgt = 0.35
        else {
          const b = BUN[g - 14]
          tgt = b && (b.a === focus || b.b === focus) ? 1.4 : 0.1
        }
      }
      AF[g * 2 + 1] += (tgt - AF[g * 2 + 1]) * (1 - Math.exp(-dt * 4))
    }
    const u = brainLines.material.uniforms
    u.uMono.value = mono
    u.uTime.value = animT
    u.uFade.value = camera.position.length() - 1.7
    u.uGain.value +=
      ((bloomOn && composer ? 0.62 : 1) * sizeGain - u.uGain.value) * (1 - Math.exp(-dt * 4)) // 开辉光时线条收一点，避免中心糊成一团
    // 探针拖尾
    probe.trail.unshift(probe.p.clone())
    if (probe.trail.length > 16) probe.trail.pop()
    writeSignals()
    // HUD 转动
    spin.rotation.z = desktop ? 0.062 * Math.sin(animT * 0.25) : animT * 0.035
    tickA.rotation.z = animT * 0.02
    tickB.rotation.z = -animT * 0.008
    tapeRing.rotation.z = -animT * 0.028
    dashRing.rotation.z = animT * 0.05
    arcsA.rotation.z = animT * 0.09
    arcsB.rotation.z = -animT * 0.06
    sweep.rotation.z = -animT * 0.85
    barcode.rotation.z = -(slotHead + slotAcc / SEG_SLOT) * (TAU / NSEG)
    const bc = barcode.geometry.attributes.color.array,
      cur = slotHead % NSEG
    const SA = TAU / NSEG,
      rot = barcode.rotation.z
    for (let s = 0; s < NSEG; s++) {
      slotDisp[s] += (slotVals[s] - slotDisp[s]) * (1 - Math.exp(-dt * 5))
      const v = slotDisp[s],
        live = s === cur
      // 这一格此刻转到了哪个智能体的扇区下面
      const th = Math.PI / 2 + s * SA + rot
      const ag = sectorIndex(th - spin.rotation.z),
        A = AG[ag],
        ac = AGC[ag]
      const load = ag === 0 ? 0.5 : A.cur ? 0.55 + 0.45 * A.prog : A.inbox.length ? 0.22 : 0.06
      // 均衡器式跳动：扇区里的智能体越忙，跳得越高越快
      const jit =
        load * (0.55 + 0.45 * Math.sin(animT * (1.1 + ((s * 7) % 6) * 0.22) + s * 2.3)) * 1.8
      // 两道充能波沿环反向扫过
      const w =
        Math.exp(-(wrapPI(th - animT * 0.42) ** 2) / 0.045) +
        Math.exp(-(wrapPI(th + animT * 0.27 + 2.1) ** 2) / 0.03)
      const lit = Math.min(6, v * 4.8 + jit + w * 2.2)
      const tint = A.cur || ag === 0 ? 0.35 * load : 0
      for (let k = 0; k < 6; k++) {
        // 外圈那道常亮当底座，往圆心方向充能（k=0 是最里面那道）
        const on = clamp(lit - (5 - k), 0, 1)
        let r, g, b
        if (v > 0.86 && k === 0) {
          r = 1
          g = 0.66
          b = 0.26
        } else {
          r = 0.78 + (ac[0] - 0.78) * tint
          g = 0.9 + (ac[1] - 0.9) * tint
          b = 1 + (ac[2] - 1) * tint
        }
        let br = 0.07 + on * (live ? 0.75 + 0.25 * Math.sin(animT * 6) : 0.85) * (1 + w * 0.6)
        const fl = segFlash[s]
        if (fl > 0.01) {
          const fc = segCol[s],
            mk = fl * 0.7
          r += (fc[0] - r) * mk
          g += (fc[1] - g) * mk
          b += (fc[2] - b) * mk
          br = Math.max(br, fl * 1.5)
        }
        for (let q = 0; q < 4; q++) {
          const o = ((s * 6 + k) * 4 + q) * 3
          bc[o] = r * br
          bc[o + 1] = g * br
          bc[o + 2] = b * br
        }
      }
    }
    barcode.geometry.attributes.color.needsUpdate = true
    for (let s = 0; s < NSEG; s++) segFlash[s] *= Math.exp(-dt * 3.2)
    hits.forEach((h) => {
      if (!h.s.visible) return
      h.t += dt
      const k = h.t / 0.55
      if (k >= 1) {
        h.s.visible = false
        return
      }
      h.s.scale.setScalar(0.1 + 0.32 * k)
      h.s.material.opacity = 1 - k
    })
    coreSpr.material.opacity = 0.1 + AF[0] * 0.14 + boost * 0.05
    chanSpr.forEach((s, j) => {
      const f = chanFlash[j]
      s.material.opacity = f
      s.scale.setScalar(0.12 + 0.55 * f)
    })
    scans.forEach((s) => {
      if (!s.m.visible) return
      s.t += dt
      const k = s.t / 1.2
      if (k >= 1) {
        s.m.visible = false
        return
      }
      s.m.scale.setScalar(0.07 + 0.38 * k)
      s.m.material.opacity = (1 - k) * 0.9
      s.m.lookAt(camera.position)
    })
    if (desktop || software) return
    streaks.material.uniforms.uTime.value = animT
    streaks.material.uniforms.uBoost.value = boost
    dust.rotation.y = animT * 0.004
    dust.rotation.x = animT * 0.002
  }
  function decay(dt) {
    AG.forEach((a) => {
      a.flash *= Math.exp(-dt * 2.4)
      a.bad *= Math.exp(-dt * 1.6)
      a.hitT = Math.max(0, a.hitT - dt)
    })
    for (let j = 0; j < chanFlash.length; j++) chanFlash[j] *= Math.exp(-dt * 1.8)
    boost *= Math.exp(-dt * 0.9)
    if (lastHand) lastHand.t -= dt
  }
  function frame(real) {
    if (!canRender() || signal.aborted) return false
    const dt = Math.min(0.1, real)
    if (!paused) {
      simStep(dt)
      decay(dt)
      animT += dt
    }
    uiAcc += dt
    tapeAcc += dt
    if (uiAcc >= 0.3 && (!paused || needsT > 0)) {
      uiAcc = 0
      renderList()
      renderBottom()
      drawRing(false)
      if (feedDirty) renderFeed()
      if (capDirty) renderCap()
      if (tapeDirty && tapeAcc > 1) {
        tapeAcc = 0
        drawTape()
      }
    }
    if (cam.userT > 0) cam.userT -= dt
    else if (!manual) {
      cam.yaw *= Math.exp(-dt * 0.7)
      cam.pitch *= Math.exp(-dt * 0.7)
    }
    camWant(animT)
    const k = reduce ? 1 : 1 - Math.exp(-dt * (manual ? 15 : desktop ? 6.5 : 2.6))
    cam.pos.lerp(cam.want, k)
    cam.tgt.lerp(cam.wantT, k)
    const moving = cam.pos.distanceToSquared(cam.want) > 1e-5 || cam.userT > 0
    if (paused && !moving && needsT <= 0) return false
    needsT -= dt
    camera.position.copy(cam.pos)
    camera.lookAt(cam.tgt)
    updateScene(dt)
    if (desktop) {
      camera.clearViewOffset()
      camera.updateMatrixWorld()
      spin.updateWorldMatrix(true, false)
      desktop.onProjection(camera)
    }
    if (software) software.render(scene, camera)
    else if (bloomOn && composer) composer.render()
    else renderer.render(scene, camera)
    projected = true
    // 帧率 + 自动降档
    fpsN++
    fpsT += Math.min(real, 2)
    if (fpsT >= 1) {
      fps = Math.round(fpsN / fpsT)
      fpsN = 0
      fpsT = 0
      if (!paused && fps < (software ? 10 : desktop ? desktop.fps * 0.47 : 30)) lowT++
      else lowT = 0
      if (lowT >= 3) {
        lowT = 0
        if (pr > 1) {
          densityLimit = 1
          autoNote = ' · 已自动降清晰度'
          layout()
        } else if (pr > 0.75) {
          densityLimit = 0.75
          autoNote = ' · 已自动降清晰度'
          layout()
        } else if (partScale > 0.5) {
          partScale = 0.5
          autoNote = ' · 已自动减少粒子'
        }
      }
    }
    if (hover >= 0 && !tip.hidden) showTip(hover)
    return !paused || moving || needsT > 0
  }

  /* ---------- 尺寸 ---------- */
  function layout() {
    hasSize = !host.hidden && host.clientWidth >= 2 && host.clientHeight >= 2
    if (!hasSize) return redraw(0)
    const r = host.getBoundingClientRect()
    W = Math.max(1, r.width)
    H = Math.max(1, r.height)
    narrow = W < 820 || H < 470 || W / H < 1.05
    nr.classList.toggle('narrow', narrow)
    host.classList.toggle('compact', narrow)
    if (!narrow && ui.listOpen) toggleList()
    const fr = desktop ? r : fitIn.getBoundingClientRect()
    const fit = Math.min(fr.width / 1920, fr.height / 1080)
    // The HUD reflows before its controls become too small. The camera
    // continues to fit the same scene across projects, steps and documents.
    bs = desktop || narrow ? fit : Math.max(0.86, fit)
    // 画板不锁 16:9：宽度或高度多出来的部分直接让画板变大，四周的面板贴着屏幕边
    const BW = fr.width / bs,
      BH = fr.height / bs
    board.style.width = BW + 'px'
    board.style.height = BH + 'px'
    board.style.setProperty('--s', bs)
    const clearWidth = resizeUI()
    rowY = rows.map((r) => r.el.offsetTop + r.el.offsetHeight / 2)
    heatWH = sizeCv(heatCv, heatX)
    sparkWH = sizeCv(sparkCv, sparkX)
    renderHeat()
    renderSpark()
    if (feed.length) renderFeed()
    if (!glOK || contextLost) return
    // Assigning even the same canvas dimensions resets its drawing buffer.
    pr = Math.min(window.devicePixelRatio || 1, densityLimit)
    if (software) {
      pr = Math.min(pr, Math.sqrt(2_000_000 / (W * H)))
      software.resize(W, H, pr)
    } else syncOrbitSize(renderer, composer, W, H, pr)
    camera.aspect = W / H
    const t = Math.tan((camera.fov * Math.PI) / 360),
      Rr = 2.95
    if (desktop) {
      // A local square in the transparent monitor. Leave enough room for
      // the near rim when a tilted orbit is seen in perspective.
      fitD = (Rr * H) / (Math.min(W, H) * t)
      camera.clearViewOffset()
    } else if (narrow) {
      fitD = Math.max((Rr * H) / (0.94 * W * t), Rr / (0.6 * t))
      camera.setViewOffset(W, H, 0, H * 0.02, W, H)
    } else {
      const ringPx = Math.min(fr.height - 136 * bs, fr.width - 856 * fit, clearWidth ?? Infinity)
      fitD = (Rr * H) / (ringPx * t)
      camera.setViewOffset(W, H, 0, 30 * fit, W, H)
    }
    camera.updateProjectionMatrix()
    if (!initialFit) {
      camWant(animT)
      cam.pos.copy(cam.want)
      cam.tgt.copy(cam.wantT)
      initialFit = true
    }
    brainLines.material.uniforms.uPx.value = (H * pr) / (2 * t)
    // 星环在屏幕上越小，线条叠得越密，按尺寸减淡，免得小屏糊成一团白
    sizeGain = clamp((Rr * H) / (fitD * t) / 900, 0.32, 1)
    redraw(0.6)
  }

  /* ---------- 交互 ---------- */
  const v3 = glOK ? new THREE.Vector3() : null
  // The monitor supplies its own projection inside frame(). The main
  // window must wait until the restored canvas actually has a frame.
  const canPick = () => (desktop ? glOK : projected)
  function screenOf(p) {
    v3.copy(p).applyMatrix4(spin.matrixWorld).project(camera)
    return [((v3.x + 1) / 2) * W, ((1 - v3.y) / 2) * H]
  }
  function pickAt(x, y) {
    if (!canPick()) return -1
    let best = -1,
      bd = desktop ? clamp(Math.min(W, H) * 0.096, 13, 44) ** 2 : 44 * 44
    const test = (i, p) => {
      const [sx, sy] = screenOf(p)
      const d = (sx - x) ** 2 + (sy - y) ** 2
      if (d < bd) {
        bd = d
        best = i
      }
    }
    for (let i = 0; i < NCL; i++) test(i, CL[i])
    if (!desktop || AG[CRAWLER].item) test(CRAWLER, probe.p)
    return best
  }
  function showTip(i) {
    const a = AG[i]
    if (!a.item) {
      tip.hidden = true
      return
    }
    tip.style.setProperty('--c', a.col)
    tip.textContent = [a.role, a.label].filter(Boolean).join(' · ')
    tip.hidden = false
    const [sx, sy] = screenOf(i === CRAWLER ? probe.p : CL[i])
    const tw = tip.offsetWidth,
      th = tip.offsetHeight
    let x = sx + 18,
      y = sy - th / 2
    if (x + tw > W - 12) x = sx - tw - 18
    tip.style.left = clamp(x, 8, W - tw - 8) + 'px'
    tip.style.top = clamp(y, 8, H - th - 8) + 'px'
  }
  // Orbit / free camera. Hit-test against the actual projected sector as well as the clusters.
  function sectorAt(x, y, inner = 2.3, outer = 2.63) {
    if (!canPick()) return -1
    const ray = new THREE.Raycaster()
    ray.setFromCamera({ x: (x * 2) / W - 1, y: 1 - (y * 2) / H }, camera)
    const local = ray.ray.applyMatrix4(spin.matrixWorld.clone().invert())
    const pt = local.intersectPlane(
      new THREE.Plane(new THREE.Vector3(0, 0, 1), 0.04),
      new THREE.Vector3(),
    )
    if (!pt || Math.hypot(pt.x, pt.y) < inner || Math.hypot(pt.x, pt.y) > outer) return -1
    return sectorIndex(Math.atan2(pt.y, pt.x))
  }
  function hitNode(x, y) {
    // In an oblique view the rim can overlap a cluster. Prefer the
    // projected text at that position in the small desktop monitor.
    if (desktop) {
      const sector = sectorAt(x, y)
      return sector < 0 ? pickAt(x, y) : sector
    }
    const c = pickAt(x, y)
    return c < 0 ? sectorAt(x, y) : c
  }
  function clearHint() {
    hover = -1
    tip.hidden = true
    cv.classList.remove('hov')
  }
  function selectCluster(i) {
    clearHint()
    if (i === 0) {
      back()
      return
    }
    if (AG[i]?.item) pickRow(i - 1)
  }
  const touches = new Map()
  let drag = null,
    pinch = 0
  function cancelGesture() {
    for (const id of touches.keys()) {
      if (cv.hasPointerCapture?.(id)) cv.releasePointerCapture(id)
    }
    touches.clear()
    drag = null
    pinch = 0
    cv.classList.remove('drag')
    clearHint()
  }
  function fingerDistance() {
    const [a, b] = touches.values()
    return Math.max(1, Math.hypot(a.x - b.x, a.y - b.y))
  }
  function adjustZoom(factor) {
    cam.zoom = desktop ? clamp(cam.zoom * factor, 0.94, 1.65) : clamp(cam.zoom * factor, 0.46, 1.95)
    redraw(0.9)
    clearHint()
  }
  function startTouch(e) {
    if (e.button !== 0) return
    const x = e.clientX,
      y = e.clientY
    touches.set(e.pointerId, { x, y })
    drag = { x, y, sx: x, sy: y, moved: touches.size > 1 }
    if (touches.size === 2) pinch = fingerDistance()
    try {
      cv.setPointerCapture(e.pointerId)
    } catch {}
  }
  function moveTouch(e) {
    const x = e.clientX,
      y = e.clientY
    if (drag && touches.has(e.pointerId)) {
      touches.set(e.pointerId, { x, y })
      if (touches.size === 2) {
        const d = fingerDistance()
        adjustZoom(pinch / d)
        pinch = d
        drag.moved = true
        return
      }
      const dx = x - drag.x,
        dy = y - drag.y
      drag.x = x
      drag.y = y
      if (Math.abs(x - drag.sx) + Math.abs(y - drag.sy) > 4) drag.moved = true
      if (drag.moved) {
        if (!manual) {
          manual = true
          fixedT = animT
          syncButtons()
        }
        cam.yaw -= dx * 0.0055
        cam.pitch = clamp(cam.pitch + dy * 0.0048, -1.52, 1.52)
        cam.userT = 0.45
        redraw(0.6)
        cv.classList.add('drag')
        clearHint()
      }
      return
    }
    if (e.pointerType === 'touch') return
    const i = hitNode(x, y)
    hover = i
    cv.classList.toggle('hov', i >= 0)
    if (i >= 0) showTip(i)
    else tip.hidden = true
  }
  function endTouch(e) {
    if (!touches.delete(e.pointerId)) return
    if (touches.size) {
      const pt = touches.values().next().value
      drag = { ...pt, sx: pt.x, sy: pt.y, moved: true }
      return
    }
    const click = drag && !drag.moved && e.type === 'pointerup'
    drag = null
    cv.classList.remove('drag')
    if (click) selectCluster(hitNode(e.clientX, e.clientY))
  }
  function bindCanvas(signal) {
    const onCanvas = (type, handler, options) =>
      cv.addEventListener(type, (event) => canPick() && handler(event), { ...options, signal })
    onCanvas('pointerdown', startTouch)
    onCanvas('pointermove', moveTouch)
    for (const t of ['pointerup', 'pointercancel', 'lostpointercapture']) onCanvas(t, endTouch)
    onCanvas('pointerleave', () => {
      if (!drag) clearHint()
    })
    onCanvas(
      'wheel',
      (e) => {
        e.preventDefault()
        adjustZoom(Math.exp(e.deltaY * (e.deltaMode === 1 ? 0.025 : e.ctrlKey ? 0.01 : 0.0013)))
      },
      { passive: false },
    )
  }
  bindCanvas(renderer ? glLife.signal : signal)
  function syncButtons() {
    $$('[data-f="mode"]').forEach((b) => (b.textContent = manual ? '自由' : MODES[modeI].zh))
    $$('[data-act="pause"]').forEach((b) => {
      b.textContent = paused ? '播放' : '暂停'
      b.setAttribute('aria-pressed', String(paused))
    })

    host.classList.toggle('paused', paused)
  }
  function chooseCamera(index) {
    modeI = index
    manual = false
    redraw(1.8)
    focus = -1
    clearHint()
    if (cam) {
      cam.yaw = cam.pitch = cam.userT = 0
      cam.zoom = 1
    }
    syncButtons()
  }
  function action(name) {
    switch (name) {
      case 'mode':
        chooseCamera((modeI + 1) % MODES.length)
        break
      case 'reset':
        chooseCamera(1)
        break
      case 'pause':
        paused = !paused
        redraw(0.1)
        syncButtons()
        renderBottom()
        break
      case 'back':
        back()
        break
      case 'list':
        toggleList()
        break
      case 'history':
        goHome('history')
        break
      case 'live':
        goHome('live')
        break
      case 'return-list':
        leaveTask()
        break
      case 'orbit':
        setFlow(false)
        break
      case 'graph':
        setFlow(true)
        break
      case 'closechat':
        closeChat()
        break
      case 'prev':
        jump(-1)
        break
      case 'next':
        jump(1)
        break
      case 'older':
        pageBy(-1)
        break
      case 'newer':
        pageBy(1)
        break
      case 'full': {
        const el = document.documentElement
        if (document.fullscreenElement || document.webkitFullscreenElement)
          (document.exitFullscreen || document.webkitExitFullscreen)?.call(document)
        else (el.requestFullscreen || el.webkitRequestFullscreen)?.call(el)?.catch(() => {})
        break
      }
      case 'info':
        $('#about').showModal()
        break
      case 'closeinfo':
        $('#about').close()
        break
    }
  }
  function syncFull() {
    const b = $('[data-f="full"]')
    b.textContent =
      document.fullscreenElement || document.webkitFullscreenElement ? '退出全屏' : '全屏'
    b.hidden = !(document.fullscreenEnabled || document.webkitFullscreenEnabled)
  }
  for (const t of ['fullscreenchange', 'webkitfullscreenchange'])
    document.addEventListener(t, syncFull, { signal })
  syncFull()
  SR.addEventListener(
    'click',
    (e) => {
      const b = e.target.closest('[data-act]')
      if (b) action(b.dataset.act)
    },
    { signal },
  )
  document.addEventListener(
    'keydown',
    (e) => {
      if (
        !playing ||
        !ui.acceptsSceneKey(e) ||
        host.hidden ||
        e.metaKey ||
        e.ctrlKey ||
        e.altKey ||
        $('#about').open
      )
        return
      const key = e.key.toLowerCase()
      if (key === 'escape') {
        if (ui.activeStep || ui.listOpen || ui.task) ui.escapeScene(e)
        else {
          focus = -1
          redraw(0.6)
        }
      } else if (key === 'v') action('mode')
      else if (key === '0') action('reset')
      else if (key === 'f') action('full')
      else if (key === ' ') {
        e.preventDefault()
        if (!e.repeat) action('pause')
      } else if (ui.activeStep && ['arrowleft', 'arrowright'].includes(key)) {
        e.preventDefault()
        jump(key === 'arrowleft' ? -1 : 1)
      }
    },
    { signal },
  )
  matchMedia('(prefers-reduced-motion: reduce)').addEventListener?.(
    'change',
    (e) => {
      if (e.matches) {
        paused = true
        chooseCamera(1)
      }
    },
    { signal },
  )

  const sizeWatch = new ResizeObserver(() => {
    if (playing) layout()
  })
  sizeWatch.observe(host)
  watchDensity(signal, () => {
    if (playing) layout()
  })
  if (!desktop && renderer && glOK) {
    let fallbackTimer
    const cancelFallback = () => clearTimeout(fallbackTimer)
    glLife.signal.addEventListener('abort', cancelFallback, { once: true })
    function resume() {
      cancelFallback()
      contextLost = false
      $('#glFail').hidden = true
      if (!playing) return redraw(0)
      layout()
      drawRing()
      renderBottom()
    }
    function fallback() {
      const surface = createCanvasSurface(cv, true)
      if (!surface) return
      releaseWebGL()
      cv = surface.canvas
      useCanvas(surface.ctx)
      bindCanvas(signal)
      fps = fpsN = fpsT = lowT = 0
      resume()
    }
    cv.addEventListener(
      'webglcontextlost',
      (event) => {
        event.preventDefault()
        if (contextLost) return
        contextLost = true
        // Three can recover a transient loss. Some hosts never restore it.
        fallbackTimer = setTimeout(fallback, 3000)
        redraw(0)
        clearPulses()
        if (playing) {
          renderList()
          renderBottom()
        }
        $('#glFail').hidden = false
      },
      { signal: glLife.signal },
    )
    cv.addEventListener('webglcontextrestored', resume, { signal: glLife.signal })
  }
  // The first scene can arrive after fonts.ready. Canvas labels must refresh
  // when a later inscription requests an additional weight, even while paused.
  document.fonts.addEventListener(
    'loadingdone',
    () => {
      if (!playing) return
      drawRing()
      drawTape()
      layout()
    },
    { signal },
  )
  function play(enabled) {
    if (enabled === playing) return
    playing = enabled
    if (!playing) return redraw(0)
    layout()
    drawRing()
    drawTape()
    renderList()
    renderFeed()
    renderCap()
    renderBottom()
    syncButtons()
  }
  function releaseWebGL() {
    if (glLife.signal.aborted) return
    glLife.abort()
    // Dispose GPU storage and detach Three's listeners while retaining
    // the CPU geometry and texture sources used by the software renderer.
    const disposed = new Set()
    function release(value) {
      if (value && !disposed.has(value)) {
        disposed.add(value)
        value.dispose?.()
      }
    }
    scene?.traverse((node) => {
      release(node.geometry)
      for (const mat of [node.material].flat()) {
        release(mat?.map)
        release(mat)
      }
    })
    release(SPRITE)
    release(tapeTex)
    release(ringTex)
    release(desktop?.composite)
    // UnrealBloomPass.dispose in Three r147 omits its high-pass material.
    release(bloomPass?.materialHighPassFilter)
    release(bloomPass)
    release(composer)
    release(renderer)
    if (!contextLost) renderer?.forceContextLoss()
    if (!software) cv.width = cv.height = 1
    renderer = composer = bloomPass = null
  }
  signal.addEventListener(
    'abort',
    () => {
      play(false)
      sizeWatch.disconnect()
      releaseWebGL()
      software?.release()
      // WebKit may defer reclaiming detached backing stores for several
      // subsequent visits, well after the scene has released its textures.
      for (const canvas of [heatCv, sparkCv, ringCtx?.canvas, tapeCtx?.canvas]) {
        if (canvas) canvas.width = canvas.height = 1
      }
    },
    { once: true },
  )
  return {
    play,
    chooseCamera,
    action,
    hitNode,
    sectorAt,
    scanAt,
    clearPulses,
    pulseVisit(origin, dest, bad) {
      // Polling continues while WebGL is lost, but only simStep drains signals.
      if (!canRender() || paused) return
      AG[dest].hitT = 1
      sendSignal(origin, dest, bad ? BAD : AG[dest].col, null, bad ? 'bad' : 'pulse')
    },
    project(slot, radius) {
      const a = secAng(slot)
      return screenOf(new THREE.Vector3(Math.cos(a) * radius, Math.sin(a) * radius, -0.04))
    },
    AG,
    CJK,
    MODES,
    MONO,
    NEU,
    NSEG,
    SYN,
    chanN,
    clamp,
    clearHint,
    clsEl,
    drawRing,
    drawTape,
    feedEl,
    fmt,
    get glOK() {
      return glOK && !contextLost
    },
    get software() {
      return !!software
    },
    heatX,
    hms,
    pad,
    rows,
    sendSignal,
    slotVals,
    syncButtons,
    tape,
    workers,
    get W() {
      return W
    },
    get H() {
      return H
    },
    get bs() {
      return bs
    },
    get narrow() {
      return narrow
    },
    get paused() {
      return paused
    },
    get manual() {
      return manual
    },
    get pr() {
      return pr
    },
    get fps() {
      return fps
    },
    get modeI() {
      return modeI
    },
    get heatWH() {
      return heatWH
    },
    get focus() {
      return focus
    },
    set focus(index) {
      focus = index
    },
    set needsT(value) {
      redraw(value)
    },
  }
}
