import * as THREE from 'three'
import { applyPremultBlending, mulberry32 } from '../../../packages/dyson-sphere/src/internal/utils'
import type { AboutAccentTone } from '../../../types/about'
import {
  cloneChroniclePalette,
  lerpChroniclePalette,
  resolveChroniclePalette,
  type ChroniclePalette,
} from './palette'
import {
  sample3DStandingHelix,
  sampleAdaptiveSCurve,
  sampleFutureHelixTail,
  sampleGapGravityWave,
  sampleLineSegment,
  writeRibbonBatchGeometry,
  type RibbonSamplePoint,
  type RibbonSpec,
} from './ribbonGeometry'
import {
  CHRONICLE_BEACON_FRAG,
  CHRONICLE_BEACON_VERT,
  CHRONICLE_RIBBON_FRAG,
  CHRONICLE_RIBBON_VERT,
  CHRONICLE_SWARM_FRAG,
  CHRONICLE_SWARM_VERT,
} from './shaders'

// =============== 星纪 Three.js 透明前景轨道渲染引擎 ===============
// 说明：背景完全交由主壳层的全局 CosmicBackdrop（与设置/日志等所有系统页完全一致），
//       本引擎采用透明预乘 WebGL 画布（alpha: true, antialias: true）与前景 SVG 1:1 像素对齐，
//       专注绘制 3D 驻波双螺旋 MAIN 主干、GPU 太阳帆微星尘、开发者分支光学曲线、悬停能量脉冲与发版微星晕。
// 使用：由 orbital-timeline.vue 挂载时创建，在视口变更、平移缩放、悬停聚焦与主题切换时同步场景数据。
// 边界：不绘制独立背景底色或星云；WebGL 不可用时 supported 为 false 静默降级；失活或关闭动效时暂停循环。

export interface ThreeBranchInput {
  readonly forkStartX: number
  readonly forkEndX: number
  readonly mergeStartX: number
  readonly mergeEndX: number
  readonly laneY: number
  readonly tone: AboutAccentTone
  readonly dimmed: boolean
  readonly emphasized: boolean
}

export interface ThreeActivePulseInput {
  readonly startX: number
  readonly forkStartX: number
  readonly forkEndX: number
  readonly targetX: number
  readonly targetY: number
  readonly isMain: boolean
  readonly tone: AboutAccentTone | 'main-origin' | 'main-update'
}

export interface ThreeMainSegmentInput {
  readonly kind: 'solid' | 'gap' | 'future'
  readonly x1: number
  readonly x2: number
  readonly startWx: number
  readonly endWx: number
}

export interface ThreeBeaconInput {
  readonly x: number
  readonly y: number
  readonly major: boolean
  readonly isCurrent: boolean
}

export interface ChronicleThreeScenePayload {
  readonly width: number
  readonly height: number
  readonly panX: number
  readonly scale: number
  readonly my: number
  readonly xStart: number
  readonly solidEnd: number
  readonly futureEnd: number
  readonly mainNodeWxs: readonly number[]
  readonly worldToScreenX: (wx: number) => number
  readonly mainSegments: readonly ThreeMainSegmentInput[]
  readonly branches: readonly ThreeBranchInput[]
  readonly beacons: readonly ThreeBeaconInput[]
  readonly activePulse: ThreeActivePulseInput | null
}

export interface AboutChronicleThreeController {
  readonly supported: boolean
  setTheme(isDark: boolean, instant?: boolean): void
  setMotion(enabled: boolean): void
  setActive(active: boolean): void
  syncScene(payload: ChronicleThreeScenePayload): void
  dispose(): void
}

const THEME_TRANSITION_SEC = 0.38
const SWARM_COUNT = 130

export function createAboutChronicleThree(
  canvas: HTMLCanvasElement,
  initialDark: boolean,
): AboutChronicleThreeController {
  let renderer: THREE.WebGLRenderer
  try {
    renderer = new THREE.WebGLRenderer({
      canvas,
      alpha: true,
      antialias: true,
      premultipliedAlpha: true,
      powerPreference: 'high-performance',
    })
  } catch {
    return {
      supported: false,
      setTheme() {},
      setMotion() {},
      setActive() {},
      syncScene() {},
      dispose() {},
    }
  }

  renderer.toneMapping = THREE.NoToneMapping
  renderer.outputColorSpace = THREE.SRGBColorSpace
  renderer.setClearColor(0x000000, 0)

  const scene = new THREE.Scene()
  const camera = new THREE.OrthographicCamera(0, 1080, 0, 520, -400, 400)
  camera.position.set(0, 0, 200)
  camera.lookAt(0, 0, 0)

  // 调色板与平滑主题过渡状态
  const darkPalette = resolveChroniclePalette(true)
  const lightPalette = resolveChroniclePalette(false)
  let targetDark = initialDark
  const palette: ChroniclePalette = cloneChroniclePalette(initialDark ? darkPalette : lightPalette)
  let themeFrom: ChroniclePalette | null = null
  let themeT = 1

  // 1) 光学丝带批次（开发者分支 + MAIN 主轴 + 3D 双螺旋驻波丝 + 悬停能量脉冲）
  const ribbonUniforms = {
    uTime: { value: 0 },
    uOver: { value: palette.over },
    uMotion: { value: 1 },
  }
  const ribbonMat = applyPremultBlending(
    new THREE.ShaderMaterial({
      uniforms: ribbonUniforms,
      vertexShader: CHRONICLE_RIBBON_VERT,
      fragmentShader: CHRONICLE_RIBBON_FRAG,
      side: THREE.DoubleSide,
      depthTest: false,
      depthWrite: false,
    }),
  )
  const ribbonGeo = new THREE.BufferGeometry()
  const ribbonMesh = new THREE.Mesh(ribbonGeo, ribbonMat)
  ribbonMesh.frustumCulled = false
  ribbonMesh.renderOrder = 10
  scene.add(ribbonMesh)

  // 2) 全 GPU 太阳帆主干微星尘粒子流
  const swarmRand = mulberry32(20261118)
  const swarmGeo = new THREE.BufferGeometry()
  const swarmPos = new Float32Array(SWARM_COUNT * 3)
  const swarmSeed = new Float32Array(SWARM_COUNT * 4)
  for (let i = 0; i < SWARM_COUNT; i++) {
    swarmPos[i * 3] = 0
    swarmPos[i * 3 + 1] = 0
    swarmPos[i * 3 + 2] = 0
    const tier = swarmRand()
    swarmSeed[i * 4] = swarmRand()
    swarmSeed[i * 4 + 1] = 10 + swarmRand() * 18
    swarmSeed[i * 4 + 2] = 2.8 + 10.5 * Math.pow(tier, 0.85)
    swarmSeed[i * 4 + 3] = swarmRand()
  }
  swarmGeo.setAttribute('position', new THREE.BufferAttribute(swarmPos, 3))
  swarmGeo.setAttribute('aSeed', new THREE.BufferAttribute(swarmSeed, 4))
  const swarmUniforms = {
    uTime: { value: 0 },
    uMotion: { value: 1 },
    uPanX: { value: 0 },
    uScale: { value: 1 },
    uPixelRatio: { value: 1 },
    uMainY: { value: 260 },
    uVisStart: { value: 0 },
    uVisSpan: { value: 1080 },
    uSolidEnd: { value: 900 },
    uFutureEnd: { value: 1040 },
    uXStart: { value: 100 },
    uGap0: { value: new THREE.Vector4(0, 0, 0, 0) },
    uGap1: { value: new THREE.Vector4(0, 0, 0, 0) },
    uColor: { value: palette.swarm.clone() },
    uHot: { value: palette.swarmHot.clone() },
    uAlpha: { value: palette.swarmAlpha },
    uOver: { value: palette.over },
  }
  const swarmMat = applyPremultBlending(
    new THREE.ShaderMaterial({
      uniforms: swarmUniforms,
      vertexShader: CHRONICLE_SWARM_VERT,
      fragmentShader: CHRONICLE_SWARM_FRAG,
      depthTest: false,
      depthWrite: false,
    }),
  )
  const swarmPoints = new THREE.Points(swarmGeo, swarmMat)
  swarmPoints.frustumCulled = false
  swarmPoints.renderOrder = 14
  scene.add(swarmPoints)

  // 3) MAIN 里程碑微星晕
  const beaconGeo = new THREE.BufferGeometry()
  const beaconUniforms = {
    uPixelRatio: { value: 1 },
    uTime: { value: 0 },
    uMotion: { value: 1 },
    uOver: { value: palette.over },
  }
  const beaconMat = applyPremultBlending(
    new THREE.ShaderMaterial({
      uniforms: beaconUniforms,
      vertexShader: CHRONICLE_BEACON_VERT,
      fragmentShader: CHRONICLE_BEACON_FRAG,
      depthTest: false,
      depthWrite: false,
    }),
  )
  const beaconPoints = new THREE.Points(beaconGeo, beaconMat)
  beaconPoints.frustumCulled = false
  beaconPoints.renderOrder = 18
  scene.add(beaconPoints)

  // 内部运行状态
  let width = 1
  let height = 1
  let pixelRatio = 1
  let motionEnabled = true
  let isActive = true
  let disposed = false
  let elapsed = 0
  let lastNow = 0
  let rafId = 0
  let latestPayload: ChronicleThreeScenePayload | null = null
  let geometryDirty = true

  const resolveTonePair = (tone: AboutAccentTone): [THREE.Color, THREE.Color] => {
    switch (tone) {
      case 'teal':
        return [palette.toneTeal, palette.toneTealHot]
      case 'gold':
        return [palette.toneGold, palette.toneGoldHot]
      case 'purple':
        return [palette.tonePurple, palette.tonePurpleHot]
      default:
        return [palette.toneCyan, palette.toneCyanHot]
    }
  }

  const applyPaletteToUniforms = (): void => {
    ribbonUniforms.uOver.value = palette.over

    swarmUniforms.uColor.value.copy(palette.swarm)
    swarmUniforms.uHot.value.copy(palette.swarmHot)
    swarmUniforms.uAlpha.value = palette.swarmAlpha
    swarmUniforms.uOver.value = palette.over

    beaconUniforms.uOver.value = palette.over
  }

  const updateRendererSize = (w: number, h: number): void => {
    const nextW = Math.max(1, Math.round(w))
    const nextH = Math.max(1, Math.round(h))
    const nextDpr = Math.min(window.devicePixelRatio || 1, 2)
    if (nextW === width && nextH === height && nextDpr === pixelRatio) return
    width = nextW
    height = nextH
    pixelRatio = nextDpr

    renderer.setPixelRatio(pixelRatio)
    renderer.setSize(width, height, false)

    camera.left = 0
    camera.right = width
    camera.top = 0
    camera.bottom = height
    camera.updateProjectionMatrix()

    swarmUniforms.uPixelRatio.value = pixelRatio
    beaconUniforms.uPixelRatio.value = pixelRatio
  }

  const rebuildDynamicGeometry = (payload: ChronicleThreeScenePayload): void => {
    const specs: RibbonSpec[] = []
    const my = payload.my
    const viewMinX = -180
    const viewMaxX = payload.width + 180
    const helixRadius = Math.max(5.0, Math.min(8.2, 6.4 * Math.pow(payload.scale, 0.3)))

    // 1) MAIN 柔和背景光廊 + 轻盈 3D 双螺旋驻波副轨 + 收敛戴森主轴
    const gapCoords: Array<[number, number]> = []
    for (const seg of payload.mainSegments) {
      if (seg.kind === 'solid') {
        const clampedX1 = Math.max(seg.x1, viewMinX)
        const clampedX2 = Math.min(seg.x2, viewMaxX)
        if (clampedX2 > clampedX1 + 1) {
          specs.push({
            points: sampleLineSegment(clampedX1, my, clampedX2, my, 8, -24),
            halfWidth: 10,
            color: palette.mainCore,
            hot: palette.helixPrimary,
            alpha: palette.over > 0.5 ? 0.04 : 0.075,
            speed: 28,
            spacing: 460,
            kind: 0,
          })
          specs.push({
            points: sampleLineSegment(clampedX1, my, clampedX2, my, 12, 0),
            halfWidth: 3.6,
            color: palette.mainCore,
            hot: palette.mainHot,
            alpha: palette.over > 0.5 ? 0.82 : 0.84,
            speed: 44,
            spacing: 460,
            kind: 0,
          })
        }

        const chainsA = sample3DStandingHelix(
          seg.startWx,
          seg.endWx,
          payload.mainNodeWxs,
          payload.worldToScreenX,
          my,
          helixRadius,
          0,
          viewMinX,
          viewMaxX,
        )
        for (const chain of chainsA) {
          specs.push({
            points: chain,
            halfWidth: 2.1,
            color: palette.helixPrimary,
            hot: palette.mainHot,
            alpha: palette.over > 0.5 ? 0.36 : 0.44,
            speed: 32,
            spacing: 380,
            kind: 0,
          })
        }

        const chainsB = sample3DStandingHelix(
          seg.startWx,
          seg.endWx,
          payload.mainNodeWxs,
          payload.worldToScreenX,
          my,
          helixRadius * 0.9,
          Math.PI,
          viewMinX,
          viewMaxX,
        )
        for (const chain of chainsB) {
          specs.push({
            points: chain,
            halfWidth: 1.75,
            color: palette.helixSecondary,
            hot: palette.mainHot,
            alpha: palette.over > 0.5 ? 0.26 : 0.32,
            speed: 24,
            spacing: 320,
            kind: 0,
          })
        }
      } else if (seg.kind === 'gap') {
        gapCoords.push([seg.x1, seg.x2])
        specs.push({
          points: sampleLineSegment(seg.x1, my, seg.x2, my, 12, -2),
          halfWidth: 2.1,
          color: palette.mainCore,
          hot: palette.mainHot,
          alpha: palette.over > 0.5 ? 0.36 : 0.44,
          speed: 18,
          spacing: 160,
          kind: 1,
        })
        specs.push({
          points: sampleGapGravityWave(seg.x1, seg.x2, my, 7.2, 1, 26),
          halfWidth: 1.8,
          color: palette.helixPrimary,
          hot: palette.mainHot,
          alpha: palette.over > 0.5 ? 0.24 : 0.3,
          speed: 20,
          spacing: 180,
          kind: 1,
        })
      } else {
        specs.push({
          points: sampleLineSegment(seg.x1, my, seg.x2, my, 18, 0, 1, 0),
          halfWidth: 3.4,
          color: palette.mainCore,
          hot: palette.mainHot,
          alpha: palette.over > 0.5 ? 0.66 : 0.76,
          speed: 38,
          spacing: 280,
          kind: 0,
        })
        specs.push({
          points: sampleFutureHelixTail(seg.x1, seg.x2, my, helixRadius, 0, 24),
          halfWidth: 1.9,
          color: palette.helixPrimary,
          hot: palette.mainHot,
          alpha: palette.over > 0.5 ? 0.28 : 0.38,
          speed: 30,
          spacing: 220,
          kind: 0,
        })
      }
    }

    // 2) 开发者完整分支闭环光学丝带
    for (const branch of payload.branches) {
      const [col, hot] = resolveTonePair(branch.tone)
      const forkPts = sampleAdaptiveSCurve(branch.forkStartX, my, branch.forkEndX, branch.laneY, 22, 4)
      const mergePts = sampleAdaptiveSCurve(branch.mergeStartX, branch.laneY, branch.mergeEndX, my, 22, 4)
      const pts: RibbonSamplePoint[] = [...forkPts]
      if (branch.mergeStartX > branch.forkEndX + 1) {
        const flatSteps = Math.max(2, Math.min(24, Math.round((branch.mergeStartX - branch.forkEndX) / 80)))
        for (let s = 1; s <= flatSteps; s++) {
          const t = s / flatSteps
          pts.push({
            x: branch.forkEndX + (branch.mergeStartX - branch.forkEndX) * t,
            y: branch.laneY,
            z: 4,
            depth: 0.35,
            fade: 1,
          })
        }
      }
      for (let i = 1; i < mergePts.length; i++) {
        pts.push(mergePts[i])
      }

      const alpha = branch.dimmed
        ? 0.1
        : branch.emphasized
          ? (palette.over > 0.5 ? 0.92 : 0.98)
          : (palette.over > 0.5 ? 0.64 : 0.74)
      const halfWidth = branch.emphasized ? 4.3 : 3.4

      specs.push({
        points: pts,
        halfWidth,
        color: col,
        hot,
        alpha,
        speed: branch.emphasized ? 68 : 24,
        spacing: branch.emphasized ? 300 : 440,
        kind: 0,
      })
    }

    // 3) 悬停 / 选中活跃节点的上游脉冲光流
    if (payload.activePulse) {
      const p = payload.activePulse
      let col = palette.mainCore
      let hot = palette.mainHot
      if (p.tone === 'main-origin') {
        col = palette.toneGold
        hot = palette.toneGoldHot
      } else if (p.tone === 'main-update') {
        col = palette.toneTeal
        hot = palette.toneTealHot
      } else {
        ;[col, hot] = resolveTonePair(p.tone)
      }

      const pulsePts: RibbonSamplePoint[] = []
      if (p.isMain) {
        pulsePts.push(...sampleLineSegment(Math.min(p.startX, p.targetX), my, p.targetX, my, 18, 12))
      } else {
        const leadStart = Math.min(p.startX, p.forkStartX)
        if (p.forkStartX > leadStart + 1) {
          pulsePts.push(...sampleLineSegment(leadStart, my, p.forkStartX, my, 8, 12))
        }
        const fork = sampleAdaptiveSCurve(p.forkStartX, my, p.forkEndX, p.targetY, 22, 12)
        for (let i = pulsePts.length > 0 ? 1 : 0; i < fork.length; i++) {
          pulsePts.push(fork[i])
        }
        if (p.targetX > p.forkEndX + 1) {
          const tail = sampleLineSegment(p.forkEndX, p.targetY, p.targetX, p.targetY, 10, 12)
          for (let i = 1; i < tail.length; i++) {
            pulsePts.push(tail[i])
          }
        }
      }

      if (pulsePts.length >= 2) {
        specs.push({
          points: pulsePts,
          halfWidth: 4.5,
          color: col,
          hot,
          alpha: palette.over > 0.5 ? 0.74 : 0.88,
          speed: 108,
          spacing: 240,
          kind: 2,
        })
      }
    }

    writeRibbonBatchGeometry(ribbonGeo, specs)

    // 同步 GPU 太阳帆粒子流均匀量
    const visStart = Math.max(-40, payload.xStart)
    const visEnd = Math.min(payload.width + 40, payload.futureEnd)
    swarmUniforms.uMainY.value = my
    swarmUniforms.uPanX.value = payload.panX
    swarmUniforms.uScale.value = payload.scale
    swarmUniforms.uXStart.value = payload.xStart
    swarmUniforms.uSolidEnd.value = payload.solidEnd
    swarmUniforms.uFutureEnd.value = payload.futureEnd
    swarmUniforms.uVisStart.value = visStart
    swarmUniforms.uVisSpan.value = Math.max(240, visEnd - visStart)
    if (gapCoords[0]) {
      swarmUniforms.uGap0.value.set(gapCoords[0][0], gapCoords[0][1], 1, 0)
    } else {
      swarmUniforms.uGap0.value.set(0, 0, 0, 0)
    }
    if (gapCoords[1]) {
      swarmUniforms.uGap1.value.set(gapCoords[1][0], gapCoords[1][1], 1, 0)
    } else {
      swarmUniforms.uGap1.value.set(0, 0, 0, 0)
    }

    // 同步 MAIN 里程碑微星晕点
    const bCount = payload.beacons.length
    if (bCount > 0) {
      const bPos = new Float32Array(bCount * 3)
      const bCol = new Float32Array(bCount * 3)
      const bSize = new Float32Array(bCount)
      const bPhase = new Float32Array(bCount)
      for (let i = 0; i < bCount; i++) {
        const b = payload.beacons[i]
        bPos[i * 3] = b.x
        bPos[i * 3 + 1] = b.y
        bPos[i * 3 + 2] = 16
        const c = b.isCurrent
          ? palette.currentAccent
          : b.major
            ? palette.toneGold
            : palette.helixPrimary
        bCol[i * 3] = c.r
        bCol[i * 3 + 1] = c.g
        bCol[i * 3 + 2] = c.b
        bSize[i] = b.isCurrent ? 36 : b.major ? 30 : 22
        bPhase[i] = i * 1.15
      }
      beaconGeo.setAttribute('position', new THREE.BufferAttribute(bPos, 3))
      beaconGeo.setAttribute('aColor', new THREE.BufferAttribute(bCol, 3))
      beaconGeo.setAttribute('aSize', new THREE.BufferAttribute(bSize, 1))
      beaconGeo.setAttribute('aPhase', new THREE.BufferAttribute(bPhase, 1))
      beaconGeo.setDrawRange(0, bCount)
    } else {
      beaconGeo.setDrawRange(0, 0)
    }
  }

  const renderOnce = (): void => {
    if (disposed || width < 2 || height < 2) return
    if (geometryDirty && latestPayload) {
      rebuildDynamicGeometry(latestPayload)
      geometryDirty = false
    }

    ribbonUniforms.uTime.value = elapsed
    swarmUniforms.uTime.value = elapsed
    beaconUniforms.uTime.value = elapsed

    renderer.render(scene, camera)
  }

  const shouldAnimate = (): boolean => (
    !disposed && isActive && !document.hidden && (motionEnabled || themeT < 1)
  )

  const stopLoop = (): void => {
    if (rafId) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
  }

  const tick = (now: number): void => {
    if (!shouldAnimate()) {
      rafId = 0
      return
    }
    const dt = lastNow > 0 ? Math.min(0.05, (now - lastNow) / 1000) : 1 / 60
    lastNow = now

    if (motionEnabled) {
      elapsed += dt
    }

    if (themeT < 1 && themeFrom) {
      themeT = Math.min(1, themeT + dt / THEME_TRANSITION_SEC)
      const eased = themeT < 0.5
        ? 4 * themeT * themeT * themeT
        : 1 - Math.pow(-2 * themeT + 2, 3) / 2
      lerpChroniclePalette(palette, themeFrom, targetDark ? darkPalette : lightPalette, eased)
      applyPaletteToUniforms()
      geometryDirty = true
      if (themeT >= 1) {
        themeFrom = null
      }
    }

    renderOnce()
    rafId = requestAnimationFrame(tick)
  }

  const ensureLoop = (): void => {
    if (shouldAnimate()) {
      if (!rafId) {
        lastNow = performance.now()
        rafId = requestAnimationFrame(tick)
      }
    } else {
      stopLoop()
      renderOnce()
    }
  }

  applyPaletteToUniforms()

  return {
    supported: true,

    setTheme(isDark: boolean, instant = false): void {
      if (disposed) return
      if (isDark === targetDark && themeT >= 1) return
      targetDark = isDark
      const nextTarget = isDark ? darkPalette : lightPalette
      if (instant || !motionEnabled) {
        themeFrom = null
        themeT = 1
        lerpChroniclePalette(palette, nextTarget, nextTarget, 1)
        applyPaletteToUniforms()
        geometryDirty = true
        renderOnce()
        return
      }
      themeFrom = cloneChroniclePalette(palette)
      themeT = 0
      ensureLoop()
    },

    setMotion(enabled: boolean): void {
      motionEnabled = enabled
      ribbonUniforms.uMotion.value = enabled ? 1 : 0
      swarmUniforms.uMotion.value = enabled ? 1 : 0
      beaconUniforms.uMotion.value = enabled ? 1 : 0
      ensureLoop()
    },

    setActive(active: boolean): void {
      isActive = active
      if (!active) {
        stopLoop()
      } else {
        ensureLoop()
      }
    },

    syncScene(payload: ChronicleThreeScenePayload): void {
      if (disposed) return
      updateRendererSize(payload.width, payload.height)
      latestPayload = payload
      geometryDirty = true
      if (!rafId) {
        renderOnce()
      }
    },

    dispose(): void {
      if (disposed) return
      disposed = true
      stopLoop()
      ribbonGeo.dispose()
      ribbonMat.dispose()
      swarmGeo.dispose()
      swarmMat.dispose()
      beaconGeo.dispose()
      beaconMat.dispose()
      renderer.dispose()
    },
  }
}
