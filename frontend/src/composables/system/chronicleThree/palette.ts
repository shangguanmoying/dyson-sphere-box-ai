import * as THREE from 'three'

// =============== 星纪 Three.js 透明前景轨道调色板（与首页戴森球及全局主题同源） ===============
// 说明：背景直接复用主壳层全局 CosmicBackdrop，此处仅维护主干轨道、3D 螺旋丝、微星尘与分支曲线的日/夜色阶：
//       夜间对齐戴森球框架炫蓝 #3a9cff / 能量青 #5fe0ff / 炽白高光 #dff4ff / 里程碑金 #f0b842；
//       日间对齐全局无彩色白灰黑基调，以石墨黑 #3a3a3e -> #111113 为主，辅以低饱和松绿与古铜金。
// 使用：由 useAboutChronicleThree.ts 持有并在主题切换时执行 0.38s 线性空间插值过渡。
// 边界：不包含背景底色或独立星云参数，确保与其它系统页面完全共享同一底景。

export interface ChroniclePalette {
  mainCore: THREE.Color
  mainHot: THREE.Color
  helixPrimary: THREE.Color
  helixSecondary: THREE.Color
  swarm: THREE.Color
  swarmHot: THREE.Color
  swarmAlpha: number
  toneCyan: THREE.Color
  toneCyanHot: THREE.Color
  toneTeal: THREE.Color
  toneTealHot: THREE.Color
  toneGold: THREE.Color
  toneGoldHot: THREE.Color
  tonePurple: THREE.Color
  tonePurpleHot: THREE.Color
  currentAccent: THREE.Color
  over: number
}

interface ChroniclePaletteSource {
  readonly mainCore: string
  readonly mainHot: string
  readonly helixPrimary: string
  readonly helixSecondary: string
  readonly swarm: string
  readonly swarmHot: string
  readonly swarmAlpha: number
  readonly toneCyan: string
  readonly toneCyanHot: string
  readonly toneTeal: string
  readonly toneTealHot: string
  readonly toneGold: string
  readonly toneGoldHot: string
  readonly tonePurple: string
  readonly tonePurpleHot: string
  readonly currentAccent: string
  readonly over: number
}

const DARK_SOURCE: ChroniclePaletteSource = {
  mainCore: '#3a9cff',
  mainHot: '#dff4ff',
  helixPrimary: '#5fe0ff',
  helixSecondary: '#6f8dff',
  swarm: '#63b0ff',
  swarmHot: '#e2f2ff',
  swarmAlpha: 0.42,
  toneCyan: '#3a9cff',
  toneCyanHot: '#dff4ff',
  toneTeal: '#42d8c8',
  toneTealHot: '#dcfff8',
  toneGold: '#f0b842',
  toneGoldHot: '#fff3d4',
  tonePurple: '#7a8cff',
  tonePurpleHot: '#e6ecff',
  currentAccent: '#5fe0ff',
  over: 0.0,
}

const LIGHT_SOURCE: ChroniclePaletteSource = {
  mainCore: '#3a3a3e',
  mainHot: '#111113',
  helixPrimary: '#55555a',
  helixSecondary: '#84848a',
  swarm: '#48484d',
  swarmHot: '#18181a',
  swarmAlpha: 0.36,
  toneCyan: '#3a3a3e',
  toneCyanHot: '#111113',
  toneTeal: '#0e8f7e',
  toneTealHot: '#085249',
  toneGold: '#a88418',
  toneGoldHot: '#5c4308',
  tonePurple: '#5c5c62',
  tonePurpleHot: '#1c1c1e',
  currentAccent: '#94682a',
  over: 1.0,
}

export function resolveChroniclePalette(isDark: boolean): ChroniclePalette {
  const s = isDark ? DARK_SOURCE : LIGHT_SOURCE
  return {
    mainCore: new THREE.Color(s.mainCore),
    mainHot: new THREE.Color(s.mainHot),
    helixPrimary: new THREE.Color(s.helixPrimary),
    helixSecondary: new THREE.Color(s.helixSecondary),
    swarm: new THREE.Color(s.swarm),
    swarmHot: new THREE.Color(s.swarmHot),
    swarmAlpha: s.swarmAlpha,
    toneCyan: new THREE.Color(s.toneCyan),
    toneCyanHot: new THREE.Color(s.toneCyanHot),
    toneTeal: new THREE.Color(s.toneTeal),
    toneTealHot: new THREE.Color(s.toneTealHot),
    toneGold: new THREE.Color(s.toneGold),
    toneGoldHot: new THREE.Color(s.toneGoldHot),
    tonePurple: new THREE.Color(s.tonePurple),
    tonePurpleHot: new THREE.Color(s.tonePurpleHot),
    currentAccent: new THREE.Color(s.currentAccent),
    over: s.over,
  }
}

export function cloneChroniclePalette(p: ChroniclePalette): ChroniclePalette {
  return {
    mainCore: p.mainCore.clone(),
    mainHot: p.mainHot.clone(),
    helixPrimary: p.helixPrimary.clone(),
    helixSecondary: p.helixSecondary.clone(),
    swarm: p.swarm.clone(),
    swarmHot: p.swarmHot.clone(),
    swarmAlpha: p.swarmAlpha,
    toneCyan: p.toneCyan.clone(),
    toneCyanHot: p.toneCyanHot.clone(),
    toneTeal: p.toneTeal.clone(),
    toneTealHot: p.toneTealHot.clone(),
    toneGold: p.toneGold.clone(),
    toneGoldHot: p.toneGoldHot.clone(),
    tonePurple: p.tonePurple.clone(),
    tonePurpleHot: p.tonePurpleHot.clone(),
    currentAccent: p.currentAccent.clone(),
    over: p.over,
  }
}

export function lerpChroniclePalette(
  out: ChroniclePalette,
  a: ChroniclePalette,
  b: ChroniclePalette,
  t: number,
): void {
  out.mainCore.copy(a.mainCore).lerp(b.mainCore, t)
  out.mainHot.copy(a.mainHot).lerp(b.mainHot, t)
  out.helixPrimary.copy(a.helixPrimary).lerp(b.helixPrimary, t)
  out.helixSecondary.copy(a.helixSecondary).lerp(b.helixSecondary, t)
  out.swarm.copy(a.swarm).lerp(b.swarm, t)
  out.swarmHot.copy(a.swarmHot).lerp(b.swarmHot, t)
  out.swarmAlpha = THREE.MathUtils.lerp(a.swarmAlpha, b.swarmAlpha, t)
  out.toneCyan.copy(a.toneCyan).lerp(b.toneCyan, t)
  out.toneCyanHot.copy(a.toneCyanHot).lerp(b.toneCyanHot, t)
  out.toneTeal.copy(a.toneTeal).lerp(b.toneTeal, t)
  out.toneTealHot.copy(a.toneTealHot).lerp(b.toneTealHot, t)
  out.toneGold.copy(a.toneGold).lerp(b.toneGold, t)
  out.toneGoldHot.copy(a.toneGoldHot).lerp(b.toneGoldHot, t)
  out.tonePurple.copy(a.tonePurple).lerp(b.tonePurple, t)
  out.tonePurpleHot.copy(a.tonePurpleHot).lerp(b.tonePurpleHot, t)
  out.currentAccent.copy(a.currentAccent).lerp(b.currentAccent, t)
  out.over = THREE.MathUtils.lerp(a.over, b.over, t)
}
