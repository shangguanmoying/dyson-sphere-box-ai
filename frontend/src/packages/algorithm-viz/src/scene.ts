import * as THREE from 'three';
import { DEFAULT_MAX_OBJECTS, QUALITY_PRESETS, SPEED_MAX, SPEED_MIN, type AlgoVizQualityPreset } from './defaults';
import { acquireStyles, releaseStyles } from './styles';
import { IsoCameraRig } from './internal/camera';
import { clamp01, easeInCubic, easeInOutCubic, easeOutBack, easeOutCubic, hashString, lerp, shortestAngle, smoothstep } from './internal/math';
import { castsShadow, copyPose, describeObject, dropHeight, emptyPose, worldPose, type VizObject } from './internal/objects';
import { Overlay } from './internal/overlay';
import { clonePalette, lerpPalette, resolvePalette, type Palette } from './internal/palette';
import { areaOffsets, OperationQueue, type Offset, type QueueFrame, type QueueItem } from './internal/queue';
import { FrameWorkBudget } from './internal/work-budget';
import { CandidateSnapshot } from './internal/snapshot';
import { CandidateBounds } from './internal/candidate-bounds';
import { GenerationCache } from './internal/generation-cache';
import { BeltFlow, BeltGeometry, BELT_THICKNESS, BELT_WIDTH } from './internal/belts';
import { BackdropLayer } from './render/backdrop';
import { RingLayer, ShadowLayer } from './render/effects';
import { IconLayer } from './render/icons';
import { IslandLayer } from './render/island';
import { ModelLibrary, type ModelEntry, type PartKind } from './render/models';
import { ModelDetail } from './render/model-detail';
import { InstancePool, type InstanceAttributeSpec } from './render/pool';
import { PoolWarmup } from './render/warmup';
import { BELT_FRAGMENT, BELT_VERTEX, BUILDING_FRAGMENT, BUILDING_VERTEX } from './render/shaders';
import type {
  AlgorithmVizController,
  AlgoVizBatch,
  AlgoVizBuilding,
  AlgoVizBuildingEvent,
  AlgoVizCoordinates,
  AlgoVizIconGroup,
  AlgoVizIconVisibility,
  AlgoVizOptions,
  AlgoVizProgress,
  AlgoVizScreenAnchor,
  AlgoVizTheme,
} from './types';

/** 1 倍速下每秒播放的操作数 */
const BASE_RATE = 26;
/** 积压追赶时间（秒，1 倍速）：短队列约 8 秒播完，超过 800 / 3000 项时分别缩短到约 5 / 3 秒 */
const TARGET_LAG = 8;
/** 跟随模式：画面最多落后算法的秒数 */
const FOLLOW_LAG = 1;
/** 跟随模式：最多保留多少项排队播放动画，更早的操作立即应用 */
const FOLLOW_KEEP = 160;
/** 跟随模式：最低出队速度（每秒，1 倍速），保证队尾线性收敛而不是指数拖尾 */
const FOLLOW_MIN_RATE = 160;
/** 跳过动画且仍有工作时降低中间画面的重绘频率，保留主线程处理数据；完成帧始终立即绘制。 */
const INSTANT_DRAW_INTERVAL_MS = 100;
const INSTANT_MAX_DRAW_COOLDOWN_MS = 500;
const DUR_ENTER = 0.78;
const DUR_MOVE = 0.7;
const DUR_EXIT = 0.5;
const THEME_DURATION = 0.45;
/** 打开页面即预加载的常用模型 */
const PRELOAD = ['assembler-1', 'assembler-2', 'assembler-3', 'smelter', 'inserter-1', 'inserter-2', 'inserter-3', 'tesla-coil'];
const DRAG_THRESHOLD = 4;
/** 图标基准边长（蓝图格）：传送带入口固定；建筑按占地短边的 0.7 倍取值并夹在上下限之间。屏幕边长另由图标层夹取 */
const ICON_BELT_SIZE = 1.5;
const ICON_BUILDING_MIN = 1.9;
const ICON_BUILDING_MAX = 3.4;
const CANVAS_LABEL = '平面预览（内测版）：等距视角的浮空石台上，建筑按算法步骤逐个落位、移动与撤销';
const DEFAULT_EMPTY = '产线计算完成后，算法会在这里逐步搭建蓝图';
const NO_OFFSETS: ReadonlyMap<number, Offset> = new Map();

const STATE_SPEC: InstanceAttributeSpec = { name: 'aState', itemSize: 4 };
const COLOR_SPEC: InstanceAttributeSpec = { name: 'aColor', itemSize: 1 };
const BELT_SPECS: InstanceAttributeSpec[] = [
  { name: 'aFlow', itemSize: 2 },
  { name: 'aStartSide', itemSize: 3 }, { name: 'aStartUp', itemSize: 3 },
  { name: 'aEndSide', itemSize: 3 }, { name: 'aEndUp', itemSize: 3 },
];
/** 0为无候选场景，1..9对应固定舞台槽，平台位移与失败颜色只更新uniform。 */
const STAGE_SPEC: InstanceAttributeSpec = { name: 'aStage', itemSize: 1 };

const clampSpeed = (value: number): number => (Number.isFinite(value) ? THREE.MathUtils.clamp(value, SPEED_MIN, SPEED_MAX) : 1);

interface PointerState {
  id: number;
  button: number;
  startX: number;
  startY: number;
  lastX: number;
  lastY: number;
  mode: 'pending' | 'rotate' | 'pan';
}

/** 待展示候选只保存真实最新队列，不分配平台或GPU实体。 */
interface PendingCandidate {
  readonly id: string;
  readonly ordinal: number;
  readonly queue: OperationQueue;
  snapshot?: CandidateSnapshot;
  status?: 'valid' | 'rejected' | 'pruned';
}

interface CandidateStage extends PendingCandidate {
  /** 完整快照提交后平台直接对齐实际范围，避免旧布局地块残留在最终取景外。 */
  alignIsland?: boolean;
  /** 包含尚在退场的对象；按实体身份登记，同 ID 换型不会混淆新旧对象。 */
  readonly objects: Set<VizObject>;
  readonly bounds: CandidateBounds;
  readonly island: IslandLayer;
  budget: number;
  x: number;
  z: number;
  targetX: number;
  targetZ: number;
  positioned: boolean;
  y: number;
  age: number;
  shownAt?: number;
  /** 已结束候选停止装配，保留变红和下坠过渡；原槽位在回收完成前不会复用。 */
  discarding: boolean;
  displaySlot: number;
  enterFrom: number;
  enterElapsed: number;
  exitElapsed: number;
  /** 失败标注的渐变进度（0 正常，1 全红） */
  failMix: number;
}

/**
 * 算法可视化场景实现。不对外导出，使用方通过 createAlgorithmViz 获得控制器。
 *
 * 数据流：enqueue 把操作放入队列 => 每帧按速度预算出队 => 新增/替换/撤销转为对象动画
 * => 动画对象逐帧写入实例池 => 统一提交 GPU 并渲染。WebGL 不可用时所有方法安全空转。
 */
export class AlgorithmVizScene implements AlgorithmVizController {
  readonly supported: boolean;

  private readonly container: HTMLElement;
  private readonly options: AlgoVizOptions;
  private readonly maxObjects: number;
  private themeName: AlgoVizTheme;
  private speed: number;
  private paused = false;
  private skipping = false;
  private disposed = false;
  private stylesAcquired = false;
  private fallback: HTMLDivElement | null = null;

  // --- 渲染 ---
  private renderer!: THREE.WebGLRenderer;
  private quality!: AlgoVizQualityPreset;
  private scene!: THREE.Scene;
  private world!: THREE.Group;
  private rig!: IsoCameraRig;
  private uniforms!: Record<string, THREE.IUniform>;
  private palettes!: Record<AlgoVizTheme, Palette>;
  private palette!: Palette;
  private themeFrom: Palette | null = null;
  private themeT = 1;
  private backdrop!: BackdropLayer;
  private island!: IslandLayer;
  private shadows!: ShadowLayer;
  private rings!: RingLayer;
  private icons!: IconLayer;
  /** 各分组的图标显示开关：只决定图标是否绘制，对象、动画与队列不受影响 */
  private iconVisibility: Record<AlgoVizIconGroup, boolean> = { beltInput: true, beltOutput: true, building: true };
  private overlay!: Overlay;
  private models!: ModelLibrary;
  private warmup!: PoolWarmup;
  private buildingMaterial!: THREE.ShaderMaterial;
  private beltMaterial!: THREE.ShaderMaterial;
  private unitBox!: THREE.BufferGeometry;
  private beltBox!: THREE.BufferGeometry;
  private readonly pools = new Map<string, InstancePool>();
  private readonly poolUsage = new GenerationCache<string>();
  private cachePrunePending = false;
  /** 自有材质的模型池：释放场景时一并释放其材质 */
  private readonly ownedPools = new Set<InstancePool>();
  private readonly detail = new ModelDetail();
  private readonly owners = new Map<string, (VizObject | undefined)[]>();
  /** 阴影实例压实时同步建筑的阴影槽号，避免退场留下空绘制范围。 */
  private readonly shadowOwners: (VizObject | undefined)[] = [];
  private unsubscribeModels: (() => void) | null = null;

  // --- 场景对象 ---
  private readonly objects = new Map<string, VizObject>();
  /** 视角锁定：计算期间强制复位并禁止旋转、平移、缩放 */
  private viewLocked = false;
  private readonly animating = new Set<VizObject>();
  /** 按对象实体保存尚未落定的操作，防止同 ID 换型、撤销或重置后误发完成通知。 */
  private buildingEvents = new WeakMap<VizObject, AlgoVizBuildingEvent>();
  private buildingSequence = 0;
  private generationTaskId = '';
  /** 正在衰减闪白但不在动画中的对象 */
  private readonly glowing = new Set<VizObject>();
  private readonly dirty = new Set<VizObject>();
  /** 局部构形与平台平移分开失效；平台运动不重算带段截面和邻接几何。 */
  private readonly stageTransforms = Array.from({length: 10}, () => new THREE.Vector4(0, 0, 0, 0));
  /** 下游对象 ID → 指向它的传送带 */
  private readonly beltInputs = new Map<string, Set<VizObject>>();
  private readonly beltFlow = new BeltFlow();
  private readonly beltGeometry = new BeltGeometry();
  private queue = new OperationQueue();
  private readonly candidates = new Map<string, CandidateStage>();
  /** 后台并发不受显示槽限制；等空位的在算候选仅合并最新状态，已结束的直接移除。 */
  private readonly waitingCandidates = new Map<string, PendingCandidate>();
  /** 淘汰身份在任务内保留，防止迟到批次重新创建已经退场的候选。 */
  private readonly retiredCandidates = new Set<string>();
  /** 后台共同评分确认的当前最佳；与最终winner分开，前端不推断优劣。 */
  private bestId = '';
  private readonly objectCandidates = new Map<string, string>();
  private memberships = new WeakMap<VizObject, CandidateStage>();
  /** 模型就绪时只迁移对应占位体，分帧复用同一工作预算。 */
  private readonly placeholders = new Map<string, Set<VizObject>>();
  private readonly readyModels = new Set<string>();
  /** 每帧从上次让出的候选继续，避免大队列独占操作预算。 */
  private candidateCursor = 0;
  private winnerId = '';
  /** 搜索已有结论；最终快照收敛后只保留获选方案。 */
  private settled = false;
  private winnerFocusStarted = -1;
  private winnerFocusDone = false;
  private focusWinnerNow = false;
  private candidateSpacing = 32;
  private budget = 0;
  private animScale = 1;
  private lastCoordinates: AlgoVizCoordinates = 'layout';
  private lastOffsets: ReadonlyMap<number, Offset> = NO_OFFSETS;
  private lastStage = '';
  private stage = '';
  private added = 0;
  private replaced = 0;
  private removed = 0;
  private boundsDirty = true;
  private boundsAt = -1;
  private firstFrame = true;

  // --- 交互 ---
  private pointer: PointerState | null = null;
  private hoverX = 0;
  private hoverY = 0;
  private hoverPending = false;
  private hovered: VizObject | null = null;
  private selected: VizObject | null = null;
  /** 最近一次通知使用方的选中建筑屏幕坐标 */
  private selectionScreen: AlgoVizScreenAnchor | null = null;
  private readonly raycaster = new THREE.Raycaster();
  private readonly ndc = new THREE.Vector2();
  private readonly frustum = new THREE.Frustum();
  private readonly projection = new THREE.Matrix4();

  // --- 临时变量 ---
  private readonly m = new THREE.Matrix4();
  private readonly q = new THREE.Quaternion();
  private readonly v = new THREE.Vector3();
  private readonly s = new THREE.Vector3();
  private readonly ax = new THREE.Vector3();
  private readonly ay = new THREE.Vector3();
  private readonly az = new THREE.Vector3();
  private readonly yAxis = new THREE.Vector3(0, 1, 0);

  // --- 循环 ---
  private width = 1;
  private height = 1;
  private time = 0;
  private running = false;
  private inView = true;
  private rafId = 0;
  private lastNow = 0;
  private fpsFrames = 0;
  private fpsTime = 0;
  private progressVersion = 0;
  private progressSent = -1;
  private progressAt = 0;
  private nextInstantDrawAt = 0;
  private drewLastFrame = false;
  private lastDrawDurationMs = 0;
  private reducedMotion!: MediaQueryList;
  private resizeObserver!: ResizeObserver;
  private intersectionObserver!: IntersectionObserver;

  constructor(container: HTMLElement, options: AlgoVizOptions = {}) {
    if (!container) throw new Error('[algorithm-viz] 需要传入容器元素');
    this.container = container;
    this.options = options;
    this.maxObjects = Math.max(1, options.maxObjects ?? DEFAULT_MAX_OBJECTS);
    this.themeName = options.theme === 'dark' ? 'dark' : 'light';
    this.iconVisibility = {
      beltInput: options.iconsVisible?.beltInput !== false,
      beltOutput: options.iconsVisible?.beltOutput !== false,
      building: options.iconsVisible?.building !== false,
    };
    this.speed = clampSpeed(options.speed ?? 1);
    if (options.injectStyles !== false) {
      acquireStyles();
      this.stylesAcquired = true;
    }
    container.classList.add('algoviz-root');
    container.dataset.theme = this.themeName;

    const quality = QUALITY_PRESETS[options.quality ?? 'mid'] ?? QUALITY_PRESETS.mid;
    let renderer: THREE.WebGLRenderer;
    try {
      renderer = new THREE.WebGLRenderer({ antialias: quality.antialias, powerPreference: 'high-performance' });
    } catch (err) {
      console.warn('[algorithm-viz] WebGL 不可用，显示降级提示', err);
      this.supported = false;
      this.showFallback();
      return;
    }
    this.supported = true;
    this.renderer = renderer;
    this.quality = quality;
    this.init();
  }

  // -------------------------------------------------------------------------
  // 公共接口
  // -------------------------------------------------------------------------

  enqueue(batch: AlgoVizBatch): void {
    if (this.disposed || !this.supported || !batch?.operations?.length) return;
    if (batch.candidateId && this.retiredCandidates.has(batch.candidateId)) return;
    const coordinates = batch.coordinates ?? this.lastCoordinates;
    if (batch.areas) this.lastOffsets = areaOffsets(batch.areas);
    this.lastCoordinates = coordinates;
    const stage = batch.stage ?? this.lastStage;
    this.lastStage = stage;
    const frame: QueueFrame = { taskId: batch.taskId ?? this.generationTaskId, candidateId: batch.candidateId, coordinates, offsets: coordinates === 'area' ? this.lastOffsets : NO_OFFSETS, stage, pace: batch.pace ?? 'replay' };
    const displayed = batch.candidateId ? this.candidates.get(batch.candidateId) : undefined;
    const candidate = displayed ?? (batch.candidateId ? this.waitingCandidates.get(batch.candidateId) : undefined);
    const queue = batch.candidateId ? candidate?.queue : this.queue;
    if (batch.snapshot && candidate) {
      candidate.queue.clear();
      if (displayed?.discarding) {
        displayed.discarding = false;
        displayed.enterFrom = displayed.y;
        displayed.enterElapsed = 0;
        displayed.exitElapsed = 0;
        displayed.failMix = 0;
        for (const obj of displayed.objects) if (obj.placeholder && obj.modelKey) this.readyModels.add(obj.modelKey);
      }
      candidate.snapshot = new CandidateSnapshot(batch.operations, frame);
      if (displayed) this.dirtyCandidate(displayed);
    } else queue?.push(batch.operations, frame);
    this.touch();
  }

  beginCandidate(id: string, ordinal: number): void {
    if (!this.supported || this.disposed || this.candidates.has(id) || this.waitingCandidates.has(id) || this.retiredCandidates.has(id)) return;
    this.waitingCandidates.set(id, {id, ordinal, queue: new OperationQueue()});
    this.island.group.visible = false;
    this.touch();
  }

  finishCandidate(id: string, status: 'valid' | 'rejected' | 'pruned'): void {
    const candidate = this.candidates.get(id);
    if (candidate) {
      candidate.status = status;
      if (status !== 'valid') this.retireCandidate(candidate);
      else if (id !== this.bestId) this.discardCandidate(candidate);
    }
    const waiting = this.waitingCandidates.get(id);
    if (waiting) {
      waiting.status = status;
      if (status !== 'valid' || id !== this.bestId) this.waitingCandidates.delete(id);
    }
    if (status !== 'valid') this.retiredCandidates.add(id);
    this.touch();
  }

  finalizeSearch(winnerId: string): void {
    this.winnerId = winnerId;
    this.setBestCandidate(winnerId);
    this.settled = true;
    for (const id of this.waitingCandidates.keys()) if (id !== winnerId) this.waitingCandidates.delete(id);
    for (const candidate of this.candidates.values()) if (candidate.id !== winnerId) this.retireCandidate(candidate);
    if (this.skipping) {
      const winner = this.candidates.get(winnerId);
      if (winner) {
        winner.x = winner.targetX;
        winner.z = winner.targetZ;
        winner.island.group.position.set(winner.x, winner.y, winner.z);
        this.dirtyCandidate(winner);
      }
    }
    this.touch();
  }

  failSearch(): void {
    this.waitingCandidates.clear();
    this.bestId = '';
    this.winnerId = '';
    this.settled = true;
    for (const candidate of this.candidates.values()) { candidate.status = 'rejected'; this.retireCandidate(candidate); }
    if (this.skipping) {
      for (const candidate of this.candidates.values()) { candidate.age = 100; candidate.shownAt = 0; }
    }
    this.touch();
  }

  caption(title: string, detail?: string): void {
    if (this.disposed || !this.supported || !title) return;
    this.overlay.showCaption(title, detail);
  }

  /** 当前最佳只接受后台事件；上一个最佳停止占用舞台，正式快照负责恢复新最佳的完整实体。 */
  setBestCandidate(id: string | null): void {
    const previous = this.candidates.get(this.bestId);
    if (this.bestId !== id) this.waitingCandidates.delete(this.bestId);
    this.bestId = id ?? '';
    if (previous && previous.id !== this.bestId) this.discardCandidate(previous);
    const best = this.candidates.get(this.bestId);
    if (best) {
      best.discarding = false;
      best.island.group.visible = true;
    }
    this.boundsDirty = true;
    this.touch();
  }

  /** 固定3×3槽位包含当前最佳与退场动画；旧台完全回收后，新候选才从同一槽位升起。 */
  private promoteWaitingCandidates(): void {
    if (!this.waitingCandidates.size || this.candidates.size >= 9) return;
    const occupied = new Set(Array.from(this.candidates.values()).map(candidate => candidate.displaySlot));
    const waiting = Array.from(this.waitingCandidates.values());
    const best = waiting.findIndex(candidate => candidate.id === this.bestId);
    if (best > 0) waiting.unshift(...waiting.splice(best, 1));
    for (const pending of waiting) {
      let slot = 0;
      while (occupied.has(slot) && slot < 9) slot++;
      if (slot === 9) break;
      occupied.add(slot);
      this.waitingCandidates.delete(pending.id);
      const island = new IslandLayer(this.uniforms);
      const x = (slot % 3) * this.candidateSpacing;
      const z = Math.floor(slot / 3) * this.candidateSpacing;
      const candidate: CandidateStage = {...pending, island, objects: new Set(), bounds: new CandidateBounds(), budget: 0, discarding: false, displaySlot: slot,
        x, z, targetX: x, targetZ: z, positioned: true, y: -8, age: 0, failMix: 0, enterFrom: -8, enterElapsed: 0, exitElapsed: 0};
      this.candidates.set(pending.id, candidate);
      island.group.position.set(x, candidate.y, z);
      this.scene.add(island.group);
      this.boundsDirty = true;
      this.touch();
    }
  }

  private retireCandidate(candidate: CandidateStage): void {
    this.retiredCandidates.add(candidate.id);
    if (this.bestId === candidate.id) this.bestId = '';
    this.discardCandidate(candidate);
  }

  /** 已结束候选清空待播队列并冻结建筑，随后整台变红下坠；只改变展示生命周期。 */
  private discardCandidate(candidate: CandidateStage): void {
    if (candidate.discarding) return;
    candidate.discarding = true;
    candidate.queue.clear();
    candidate.snapshot = undefined;
    candidate.exitElapsed = 0;
    for (const obj of candidate.objects) {
      this.animating.delete(obj);
      this.glowing.delete(obj);
      this.dirty.delete(obj);
      obj.anim = null;
      this.buildingEvents.delete(obj);
    }
    if (this.selected && this.memberships.get(this.selected) === candidate) this.select(null);
    if (this.hovered && this.memberships.get(this.hovered) === candidate) this.setHovered(null);
    this.boundsDirty = true;
    this.touch();
  }

  /** 优先归还旧槽位再装配新候选，防止快速完成的候选形成几万实体的释放积压。 */
  private releaseDiscardedCandidates(work: FrameWorkBudget): void {
    for (const candidate of this.candidates.values()) {
      if (!candidate.discarding || candidate.exitElapsed < 0.8) continue;
      for (const obj of candidate.objects) {
        if (!work.take()) return;
        if (obj.removing) this.destroy(obj);
        else this.startExit(obj, 0, true);
      }
      this.scene.remove(candidate.island.group);
      candidate.island.dispose();
      this.candidates.delete(candidate.id);
      this.touch();
    }
  }

  beginGeneration(taskId: string): void {
    if (this.disposed || !this.supported) return;
    this.generationTaskId = taskId;
    if (!this.poolUsage.begin(taskId)) return;
    this.models.beginGeneration(taskId);
    this.pruneGenerationCache();
    for (const pool of this.pools.values()) pool.beginGeneration();
    this.shadows.beginGeneration();
    this.icons.beginGeneration();
    this.touch();
  }

  reset(options: { animate?: boolean } = {}): void {
    if (this.disposed || !this.supported) return;
    this.buildingEvents = new WeakMap();
    const hadCandidates = this.candidates.size > 0;
    this.queue.clear();
    this.skipping = false;
    for (const candidate of this.candidates.values()) {
      this.scene.remove(candidate.island.group);
      candidate.island.dispose();
    }
    this.candidates.clear();
    this.waitingCandidates.clear();
    this.retiredCandidates.clear();
    this.bestId = '';
    for (const stage of this.stageTransforms) stage.set(0, 0, 0, 0);
    this.objectCandidates.clear();
    this.winnerId = '';
    this.settled = false;
    this.candidateSpacing = 32;
    this.winnerFocusStarted = -1;
    this.winnerFocusDone = false;
    this.focusWinnerNow = false;
    this.candidateCursor = 0;
    this.island.group.visible = true;
    this.budget = 0;
    this.select(null);
    const animate = Boolean(options.animate) && !this.reducedMotion.matches && !hadCandidates;
    if (!animate) {
      // 大厂或候选全场重建直接归还实例池；避免逐建筑撤销把下一轮生成阻塞在清场中。
      this.setHovered(null);
      for (const pool of this.pools.values()) pool.clear();
      for (const owners of this.owners.values()) owners.length = 0;
      this.shadows.clear();
      this.icons.clear();
      this.shadowOwners.length = 0;
      this.objects.clear();
      this.animating.clear();
      this.glowing.clear();
      this.dirty.clear();
      this.beltInputs.clear();
      this.beltFlow.clear();
      this.beltGeometry.beginFrame();
      this.objectCandidates.clear();
      this.memberships = new WeakMap();
      this.placeholders.clear();
      this.readyModels.clear();
      this.boundsDirty = true;
    }
    const live = Array.from(this.objects.values());
    let cx = 0;
    let cz = 0;
    for (const obj of live) {
      cx += obj.pose.x / live.length;
      cz += obj.pose.z / live.length;
    }
    let far = 1;
    for (const obj of live) far = Math.max(far, Math.hypot(obj.pose.x - cx, obj.pose.z - cz));
    // 动画撤销按离中心的距离错开，形成由内向外的退潮
    for (const obj of live) this.startExit(obj, animate ? (Math.hypot(obj.pose.x - cx, obj.pose.z - cz) / far) * 0.45 : 0, !animate);
    this.added = 0;
    this.replaced = 0;
    this.removed = 0;
    this.stage = '';
    this.lastStage = '';
    if (!animate) this.rings.clear();
    this.pruneGenerationCache();
    this.touch();
  }

  flush(): void {
    if (this.disposed || !this.supported) return;
    this.skipping = true;
    for (const candidate of this.candidates.values()) {
      candidate.age = 100;
      candidate.shownAt = 0;
    }
    this.budget = 0;
    this.touch();
  }

  setSpeed(speed: number): void {
    this.speed = clampSpeed(speed);
    this.touch();
  }

  getSpeed(): number {
    return this.speed;
  }

  setPaused(paused: boolean): void {
    this.paused = paused;
    this.touch();
  }

  isPaused(): boolean {
    return this.paused;
  }

  setTheme(theme: AlgoVizTheme, immediate = false): void {
    if (this.disposed || (theme !== 'light' && theme !== 'dark')) return;
    this.themeName = theme;
    this.container.dataset.theme = theme;
    if (!this.supported) return;
    if (immediate) {
      lerpPalette(this.palette, this.palettes[theme], this.palettes[theme], 1);
      this.themeT = 1;
      this.themeFrom = null;
      this.nextInstantDrawAt = 0;
    } else {
      this.themeFrom = clonePalette(this.palette);
      this.themeT = 0;
    }
  }

  getTheme(): AlgoVizTheme {
    return this.themeName;
  }

  setViewLocked(locked: boolean): void {
    if (this.disposed || !this.supported || locked === this.viewLocked) return;
    this.viewLocked = locked;
    if (!locked) return;
    // 锁定即强制复位：回到默认方位并恢复自动取景；正在进行的拖动立即作废
    if (this.pointer && this.pointer.mode !== 'pending') this.pointer.mode = 'pending';
    this.rig.reset(true);
    this.boundsDirty = true;
    this.boundsAt = -1;
  }

  isViewLocked(): boolean {
    return this.viewLocked;
  }

  setIconsVisible(group: AlgoVizIconGroup, visible: boolean): void {
    if (group !== 'beltInput' && group !== 'beltOutput' && group !== 'building') return;
    const next = Boolean(visible);
    if (this.iconVisibility[group] === next) return;
    this.iconVisibility[group] = next;
    if (this.disposed || !this.supported) return;
    // 只重写该分组已有图标的对象；槽位随写入阶段按开关分配或释放，建筑实例本身不动
    for (const obj of this.objects.values()) if (obj.icon && this.iconGroup(obj) === group) this.writeIcon(obj, this.memberships.get(obj));
    this.touch();
  }

  getIconsVisible(): AlgoVizIconVisibility {
    return { ...this.iconVisibility };
  }

  /** 重新解析并重写全部对象的图标；精灵图或物品数据迟到时调用 */
  refreshIcons(): void {
    if (this.disposed || !this.supported) return;
    for (const obj of this.objects.values()) {
      const hadIcon = obj.iconSlot >= 0;
      this.resolveIcon(obj);
      if (hadIcon || obj.icon) this.writeIcon(obj, this.memberships.get(obj));
    }
    this.touch();
  }

  rotate(steps: number): void {
    if (this.disposed || !this.supported || this.viewLocked || !Number.isFinite(steps)) return;
    this.rig.rotate(Math.round(steps));
    this.boundsDirty = true;
  }

  resetView(): void {
    if (this.disposed || !this.supported) return;
    this.rig.reset(this.viewLocked);
    this.boundsDirty = true;
    this.boundsAt = -1;
  }

  select(id: string | null): void {
    if (this.disposed || !this.supported) return;
    const next = id === null ? null : this.objects.get(id) ?? null;
    if (next === this.selected) return;
    const previous = this.selected;
    this.selected = next;
    if (this.hovered && (this.hovered === next || this.hovered === previous)) this.overlay.showTooltip(this.hoverText(this.hovered), this.hoverX, this.hoverY);
    if (previous) {
      previous.highlight = previous === this.hovered ? 0.5 : 0;
      this.writeState(previous);
    }
    if (!next) {
      this.options.onSelect?.(null);
      return;
    }
    const candidate = this.candidates.get(this.objectCandidates.get(next.id) ?? '');
    const screen = this.projectSelection(next);
    this.selectionScreen = screen;
    this.options.onSelect?.({
      id: next.id,
      candidateId: candidate?.id,
      candidateOrdinal: candidate?.ordinal,
      building: next.building,
      screen,
    });
  }

  /** 投影建筑锚点与八角包围盒，计入真实缩放、动画抬升和候选平台偏移；不依赖详情面板的设计尺寸。 */
  private projectSelection(obj: VizObject): AlgoVizScreenAnchor {
    const candidate = this.candidates.get(this.objectCandidates.get(obj.id) ?? '');
    const x = obj.pose.x + (candidate?.x ?? 0);
    const y = obj.pose.y + obj.lift + (candidate?.y ?? 0);
    const z = obj.pose.z + (candidate?.z ?? 0);
    const scale = Math.max(0.001, obj.scale);
    this.v.set(x, y + obj.height * scale * 0.6, z).project(this.rig.camera);
    const centerX = ((this.v.x + 1) / 2) * this.width;
    const centerY = ((1 - this.v.y) / 2) * this.height;
    const inDepth = this.v.z >= -1 && this.v.z <= 1;
    const bounds = {left: Infinity, top: Infinity, right: -Infinity, bottom: -Infinity};
    const cos = Math.cos(obj.pose.yaw), sin = Math.sin(obj.pose.yaw);
    for (let corner = 0; corner < 8; corner++) {
      const dx = (corner & 1 ? 0.5 : -0.5) * obj.width * scale;
      const dz = (corner & 2 ? 0.5 : -0.5) * obj.depth * scale;
      const dy = (corner & 4 ? obj.height : 0) * scale;
      this.v.set(x + dx * cos + dz * sin, y + dy, z - dx * sin + dz * cos).project(this.rig.camera);
      const px = ((this.v.x + 1) / 2) * this.width, py = ((1 - this.v.y) / 2) * this.height;
      bounds.left = Math.min(bounds.left, px);
      bounds.right = Math.max(bounds.right, px);
      bounds.top = Math.min(bounds.top, py);
      bounds.bottom = Math.max(bounds.bottom, py);
    }
    return {x: centerX, y: centerY, pixelsPerUnit: scale / this.rig.worldPerPixel, bounds,
      visible: inDepth && bounds.right >= 0 && bounds.left <= this.width && bounds.bottom >= 0 && bounds.top <= this.height};
  }

  /** 绘制后同步位置、轮廓和比例；即使以建筑中心缩放导致锚点不动，也必须更新吸附卡片。 */
  private trackSelection(): void {
    if (!this.selected || !this.options.onSelectionMove) return;
    const screen = this.projectSelection(this.selected);
    const previous = this.selectionScreen;
    if (previous && screen.visible === previous.visible && Math.abs(screen.x - previous.x) < 0.5 && Math.abs(screen.y - previous.y) < 0.5
      && Math.abs(screen.pixelsPerUnit - previous.pixelsPerUnit) < 0.01
      && Math.abs(screen.bounds.left - previous.bounds.left) < 0.5 && Math.abs(screen.bounds.right - previous.bounds.right) < 0.5
      && Math.abs(screen.bounds.top - previous.bounds.top) < 0.5 && Math.abs(screen.bounds.bottom - previous.bounds.bottom) < 0.5) return;
    this.selectionScreen = screen;
    this.options.onSelectionMove(screen);
  }

  getProgress(): AlgoVizProgress {
    return {
      candidates: this.candidates.size,
      falling: Array.from(this.candidates.values()).filter(candidate => candidate.discarding).length,
      pending: this.queue.length + Array.from(this.waitingCandidates.values()).reduce((total, candidate) => total + candidate.queue.length + (candidate.snapshot?.pending ?? 0) + 1, 0) + Array.from(this.candidates.values()).reduce((total, candidate) => total + candidate.queue.length + (candidate.snapshot?.pending ?? 0) + (candidate.discarding ? candidate.objects.size : 0), 0),
      animating: this.supported ? this.animating.size : 0,
      objects: this.objects.size,
      added: this.added,
      replaced: this.replaced,
      removed: this.removed,
      stage: this.stage,
      paused: this.paused,
    };
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    this.buildingEvents = new WeakMap();
    if (this.supported) {
      this.running = false;
      cancelAnimationFrame(this.rafId);
      this.unbindEvents();
      this.unsubscribeModels?.();
      this.warmup.dispose();
      this.detail.dispose();
      for (const pool of this.pools.values()) {
        pool.dispose();
        if (this.ownedPools.has(pool)) pool.disposeMaterials();
      }
      this.pools.clear();
      this.poolUsage.clear();
      this.ownedPools.clear();
      this.models.dispose();
      this.shadows.dispose();
      this.icons.dispose();
      this.rings.dispose();
      this.island.dispose();
      for (const candidate of this.candidates.values()) {
        candidate.island.dispose();
      }
      this.candidates.clear();
      this.waitingCandidates.clear();
      this.retiredCandidates.clear();
      this.bestId = '';
      for (const stage of this.stageTransforms) stage.set(0, 0, 0, 0);
      this.backdrop.dispose();
      this.unitBox.dispose();
      this.beltBox.dispose();
      this.buildingMaterial.dispose();
      this.beltMaterial.dispose();
      this.overlay.dispose();
      this.renderer.dispose();
      this.renderer.domElement.remove();
      this.container.style.cursor = '';
    }
    this.objects.clear();
    this.animating.clear();
    this.glowing.clear();
    this.dirty.clear();
    this.owners.clear();
    this.shadowOwners.length = 0;
    this.beltInputs.clear();
    this.beltFlow.clear();
    this.beltGeometry.beginFrame();
    this.objectCandidates.clear();
    this.placeholders.clear();
    this.readyModels.clear();
    this.queue.clear();
    this.fallback?.remove();
    this.container.classList.remove('algoviz-root');
    this.container.style.removeProperty('--algoviz-pad-top');
    delete this.container.dataset.theme;
    if (this.stylesAcquired) releaseStyles();
  }

  // -------------------------------------------------------------------------
  // 初始化
  // -------------------------------------------------------------------------

  private init(): void {
    const renderer = this.renderer;
    renderer.toneMapping = THREE.NoToneMapping;
    renderer.outputColorSpace = THREE.SRGBColorSpace;
    const canvas = renderer.domElement;
    canvas.setAttribute('role', 'img');
    canvas.setAttribute('aria-label', CANVAS_LABEL);
    canvas.tabIndex = 0;
    this.container.prepend(canvas);

    this.scene = new THREE.Scene();
    this.rig = new IsoCameraRig();
    const padTop = Math.max(0, this.options.viewPaddingTop ?? 0);
    this.rig.setPadding(padTop);
    this.container.style.setProperty('--algoviz-pad-top', `${padTop}px`);
    this.palettes = { light: resolvePalette('light'), dark: resolvePalette('dark') };
    this.palette = clonePalette(this.palettes[this.themeName]);
    this.uniforms = this.createUniforms();

    this.backdrop = new BackdropLayer(this.uniforms);
    this.island = new IslandLayer(this.uniforms);
    this.world = new THREE.Group();
    this.scene.add(this.backdrop.group, this.island.group, this.world);
    this.shadows = new ShadowLayer(this.world, this.uniforms);
    this.rings = new RingLayer(this.world, this.uniforms);
    // 图标层在全部建筑之后绘制；精灵图缺失或加载失败时保持空层，不影响其余渲染
    this.icons = new IconLayer(this.world, this.uniforms, this.options.iconSheet, () => this.refreshIcons());
    // 占位体：无贴图的钢灰色机身，跟随主题插值
    this.buildingMaterial = this.createBuildingMaterial(null, null, this.palette.steel, new THREE.Color(0, 0, 0));
    this.beltMaterial = new THREE.ShaderMaterial({ vertexShader: BELT_VERTEX, fragmentShader: BELT_FRAGMENT, uniforms: this.uniforms, side: THREE.DoubleSide });
    this.unitBox = new THREE.BoxGeometry(1, 1, 1).translate(0, 0.5, 0);
    // 三段分别负责入口接头、等宽直段和出口接头，接头不会拉伸整条履带。
    this.beltBox = new THREE.BoxGeometry(1, 1, 1, 3, 1, 1).translate(0, 0.5, 0);

    this.models = new ModelLibrary(this.options.modelUrls ?? {}, renderer, this.options.transcoderUrls, this.options.maskUrls);
    this.warmup = new PoolWarmup(renderer, this.rig.camera, this.scene, pool => {
      if (this.disposed || this.pools.get(pool.key) !== pool) return;
      pool.mesh.visible = true;
      this.readyModels.add(pool.key);
      this.touch();
    });
    this.unsubscribeModels = this.models.onSettled((key) => this.onModelSettled(key));
    this.models.preload(PRELOAD.filter((key) => this.models.has(key)));

    this.overlay = new Overlay(this.container, this.options.emptyText ?? DEFAULT_EMPTY);
    this.reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
    this.bindEvents();
    this.resize();
    this.touch();
    this.updateRunning();
  }

  /** 全部着色器共享的 uniform；颜色直接引用调色板对象，主题插值原地生效 */
  private createUniforms(): Record<string, THREE.IUniform> {
    const p = this.palette;
    return {
      uStages: { value: this.stageTransforms },
      uShadow: { value: p.shadow },
      uLight: { value: p.light },
      uHaze: { value: p.haze },
      uFlash: { value: p.flash },
      uGhost: { value: p.ghost },
      uSelect: { value: p.select },
      uSteel: { value: p.steel },
      uViewRight: { value: this.rig.viewRight },
      uViewDir: { value: this.rig.viewDir },
      uHazeTop: { value: -1.6 },
      uHazeBottom: { value: -24 },
      uTime: { value: 0 },
      uParams: { value: p.params },
      uTiers: { value: p.tiers },
      uBelt: { value: p.belt },
      uFlow: { value: 1.1 },
      uTileA: { value: p.tileA },
      uTileB: { value: p.tileB },
      uGrid: { value: p.grid },
      uRim: { value: p.rim },
      uIconInput: { value: p.iconInput },
      uIconOutput: { value: p.iconOutput },
      uCliff: { value: p.cliff },
      uSkyTop: { value: p.skyTop },
      uSkyBottom: { value: p.skyBottom },
      uNebulaA: { value: p.nebulaA },
      uNebulaB: { value: p.nebulaB },
      uStar: { value: p.star },
      uPlanet: { value: p.planet },
      uAtmosphere: { value: p.atmosphere },
      uAspect: { value: 1 },
      uPixel: { value: 1 },
    };
  }

  /**
   * 建筑材质：共享 uniform + 本材质的原生贴图。tint 直接引用颜色对象，
   * 占位体传入调色板中的钢灰色以随主题插值。
   */
  private createBuildingMaterial(map: THREE.Texture | null, emissiveMap: THREE.Texture | null, tint: THREE.Color, emissive: THREE.Color, kind: PartKind = 'solid', orm: THREE.Texture | null = null, native = false, mask: THREE.Texture | null = null, normalMap: THREE.Texture | null = null, unlit = false, originalLight: THREE.Texture | null = null, solidEffect = false, lightShape?: 'ring' | 'beam', secondaryLight: THREE.Texture | null = null, labTint?: THREE.Color): THREE.ShaderMaterial {
    const effect = kind === 'effect';
    return new THREE.ShaderMaterial({
      vertexShader: BUILDING_VERTEX,
      fragmentShader: BUILDING_FRAGMENT,
      uniforms: {
        ...this.uniforms,
        uMap: { value: map },
        uEmissiveMap: { value: emissiveMap },
        uOrm: { value: orm },
        uTint: { value: tint },
        uEmissiveTint: { value: emissive },
        uHasMap: { value: map ? 1 : 0 },
        uHasEmissive: { value: emissiveMap ? 1 : 0 },
        uHasOrm: { value: orm ? 1 : 0 },
        uNative: { value: native ? 1 : 0 },
        uUnlit: { value: unlit ? 1 : 0 },
        uOriginalLight: { value: originalLight },
        uHasOriginalLight: { value: originalLight ? 1 : 0 },
        uSolidEffect: { value: solidEffect ? 1 : 0 },
        uLightShape: { value: lightShape === 'ring' ? 1 : lightShape === 'beam' ? 2 : 0 },
        uSecondaryLight: { value: secondaryLight },
        uHasSecondaryLight: { value: secondaryLight ? 1 : 0 },
        uLabTint: { value: labTint ?? new THREE.Color() },
        uLabLight: { value: labTint ? 1 : 0 },
        uMask: { value: mask },
        uHasMask: { value: mask ? 1 : 0 },
        uNormal: { value: normalMap },
        uHasNormal: { value: normalMap ? 1 : 0 },
        uKind: { value: kind === 'glass' ? 1 : effect ? 2 : 0 },
      },
      side: THREE.DoubleSide,
      // 特效面片加法叠加，不写深度也不遮挡机身；其余类别保持不透明绘制
      transparent: effect,
      forceSinglePass: effect,
      depthWrite: !effect,
      blending: effect ? THREE.AdditiveBlending : THREE.NormalBlending,
    });
  }

  private showFallback(): void {
    const div = document.createElement('div');
    div.className = 'algoviz-fallback';
    div.textContent = '当前环境不支持 WebGL，无法显示平面预览';
    this.container.append(div);
    this.fallback = div;
  }

  // -------------------------------------------------------------------------
  // 操作应用
  // -------------------------------------------------------------------------

  private processQueue(dt: number, work: FrameWorkBudget): void {
    const pending = this.queue.length;
    if (!pending) {
      this.budget = 0;
      this.animScale = 1 / Math.sqrt(this.speed);
      return;
    }
    let processed = 0;
    if (this.skipping) {
      // 仍受全场4ms/1024项预算限制；单队列不再额外卡在128项，候选同时存在时保留轮转份额。
      const quota = this.candidates.size ? 128 : Infinity;
      while (this.queue.length && processed < quota && work.take()) {
        this.applyItem(this.queue.shift() as QueueItem, true);
        processed++;
      }
      this.budget = 0;
      if (processed) this.touch();
      return;
    }
    let rate: number;
    if (this.queue.peek()?.frame.pace === 'cinematic') {
      rate = 60 * this.speed;
      this.animScale = 1 / Math.sqrt(this.speed);
    } else if (this.queue.peek()?.frame.pace === 'follow') {
      // 跟随算法：积压超过可动画的上限时，按原顺序立即应用较早的操作（跳过过渡），只为最新的变化播放动画，
      // 使画面始终落后算法约 FOLLOW_LAG 秒以内
      while (!this.queue.peek()?.frame.candidateId && this.queue.length > FOLLOW_KEEP && this.queue.peek()?.frame.pace === 'follow' && processed < 128 && work.take()) {
        this.applyItem(this.queue.shift() as QueueItem, true);
        processed++;
      }
      rate = Math.max(FOLLOW_MIN_RATE * this.speed, this.queue.length / FOLLOW_LAG);
      this.animScale = 1 / THREE.MathUtils.clamp(Math.sqrt(rate / BASE_RATE), 1.6, this.queue.peek()?.frame.candidateId ? 2.5 : 5);
    } else {
      // 回放结果：积压越多追赶越快，长队列在数秒内播完，短队列保持逐个可辨的节奏
      const lag = (pending > 3000 ? TARGET_LAG * 0.4 : pending > 800 ? TARGET_LAG * 0.65 : TARGET_LAG) / this.speed;
      rate = Math.max(BASE_RATE * this.speed, pending / lag);
      this.animScale = 1 / THREE.MathUtils.clamp(Math.sqrt(rate / BASE_RATE), 0.5, 5);
    }
    this.budget += dt * rate;
    while (this.budget >= 1 && this.queue.length && processed < 128 && work.take()) {
      this.applyItem(this.queue.shift() as QueueItem, false);
      this.budget -= 1;
      processed++;
    }
    if (!this.queue.length) this.budget = 0;
    if (processed) this.touch();
  }

  private applyItem(item: QueueItem, instant: boolean): void {
    const { op, frame } = item;
    if (item.first && frame.stage && frame.stage !== this.stage) {
      this.stage = frame.stage;
      if (!instant) this.overlay.showCaption(frame.stage);
    }
    if (op.type === 'remove') {
      const obj = this.objects.get(op.id);
      if (obj) {
        this.removed++;
        this.startExit(obj, 0, instant);
      }
      return;
    }
    const existing = this.objects.get(op.id);
    if (!existing) {
      if (!frame.candidateId && this.objects.size >= this.maxObjects) return;
      if (frame.candidateId) this.objectCandidates.set(op.id, frame.candidateId);
      const candidate = frame.candidateId ? this.candidates.get(frame.candidateId) : undefined;
      if (candidate && candidate.shownAt === undefined) candidate.shownAt = candidate.age;
      this.added++;
      this.createObject(op.id, op.building, frame, instant);
      return;
    }
    this.replaced++;
    this.replaceObject(existing, op.building, frame, instant);
  }

  private createObject(id: string, building: AlgoVizBuilding, frame: QueueFrame, instant: boolean, operation: AlgoVizBuildingEvent['operation'] = 'add'): VizObject {
    const desc = describeObject(id, building, hashString(id));
    const ghost = building.temporary ? 1 : 0;
    const obj: VizObject = {
      ...desc,
      pool: null,
      slot: -1,
      placeholder: false,
      shadowSlot: -1,
      iconSlot: -1,
      icon: null,
      target: worldPose(emptyPose(), building, frame),
      from: emptyPose(),
      pose: emptyPose(),
      scale: 1,
      scaleFrom: 1,
      grow: 1,
      lift: 0,
      drop: dropHeight(desc.kind, desc.seed),
      arc: 0,
      alpha: 1,
      alphaFrom: 1,
      flash: 0,
      ghost,
      ghostFrom: ghost,
      ghostTo: ghost,
      highlight: 0,
      anim: null,
      t: 1,
      duration: 1,
      delay: 0,
      landed: true,
      removing: false,
    };
    this.beginBuilding(obj, building, frame, operation);
    copyPose(obj.pose, obj.target);
    copyPose(obj.from, obj.target);
    this.allocSlot(obj);
    if (castsShadow(obj.kind)) {
      obj.shadowSlot = this.shadows.alloc();
      this.shadowOwners[obj.shadowSlot] = obj;
    }
    this.objects.set(id, obj);
    const candidate = frame.candidateId ? this.candidates.get(frame.candidateId) : undefined;
    if (candidate) {
      candidate.objects.add(obj);
      candidate.bounds.update(obj);
      this.memberships.set(obj, candidate);
      this.objectCandidates.set(id, candidate.id);
    }
    this.resolveIcon(obj);
    this.linkBelt(obj);
    this.markNeighbors(obj);
    if (!instant && !this.reducedMotion.matches) this.startEnter(obj);
    this.dirty.add(obj);
    this.boundsDirty = true;
    if (instant || this.reducedMotion.matches) this.finishPose(obj);
    return obj;
  }

  private replaceObject(obj: VizObject, building: AlgoVizBuilding, frame: QueueFrame, instant: boolean): void {
    const desc = describeObject(obj.id, building, obj.seed);
    if (desc.kind !== obj.kind || desc.modelKey !== obj.modelKey) {
      // 换型：旧建筑沉入地面，新建筑在同一身份下重新落位
      const id = obj.id;
      this.startExit(obj, 0, instant);
      this.createObject(id, building, frame, instant, 'replace');
      return;
    }
    this.beginBuilding(obj, building, frame, 'replace');
    this.unlinkBelt(obj);
    obj.building = building;
    this.resolveIcon(obj);
    if (obj.colorIndex !== desc.colorIndex) {
      obj.colorIndex = desc.colorIndex;
      obj.pool?.set('aColor', obj.slot, obj.colorIndex);
    }
    // 从当前显示位置（含抬升）出发，避免打断入场动画时跳变
    copyPose(obj.from, obj.pose);
    obj.from.y += obj.lift;
    worldPose(obj.target, building, frame);
    this.memberships.get(obj)?.bounds.update(obj);
    obj.ghostFrom = obj.ghost;
    obj.ghostTo = building.temporary ? 1 : 0;
    this.linkBelt(obj);
    this.markNeighbors(obj);
    this.boundsDirty = true;
    const f = obj.from;
    const t = obj.target;
    const distance = Math.hypot(t.x - f.x, t.z - f.z, t.x2 - f.x2, t.z2 - f.z2) + Math.abs(t.y - f.y);
    const turned = Math.abs(shortestAngle(f.yaw, t.yaw)) > 0.01;
    if (instant || this.reducedMotion.matches) {
      this.finishPose(obj);
    } else if (distance > 0.01 || turned || obj.ghostFrom !== obj.ghostTo || obj.anim) {
      this.startMove(obj, distance);
    } else {
      obj.flash = Math.max(obj.flash, 0.35);
      this.startMove(obj, 0);
    }
    this.dirty.add(obj);
  }

  private startEnter(obj: VizObject): void {
    obj.anim = 'enter';
    obj.t = 0;
    obj.delay = 0;
    obj.duration = DUR_ENTER * this.animScale * (obj.kind === 'belt' ? 0.6 : 1);
    obj.landed = false;
    obj.alpha = 0;
    obj.scale = 0.6;
    obj.lift = obj.drop;
    obj.grow = obj.kind === 'belt' ? 0 : 1;
    this.animating.add(obj);
  }

  private startMove(obj: VizObject, distance: number): void {
    obj.anim = 'move';
    obj.t = 0;
    obj.delay = 0;
    obj.duration = DUR_MOVE * this.animScale * (distance > 12 ? 1.25 : 1);
    obj.scaleFrom = obj.scale;
    obj.alphaFrom = obj.alpha;
    obj.lift = 0;
    obj.grow = 1;
    obj.landed = true;
    // 纪念碑谷式机关：先抬起，平移转向，再落下
    obj.arc = obj.kind === 'belt' ? 0 : Math.min(1.8, distance > 0.01 ? 0.35 + distance * 0.07 : 0);
    this.animating.add(obj);
  }

  /** 开始撤销：对象立即脱离身份表（同 ID 可马上重新加入），播放完动画后释放 */
  private startExit(obj: VizObject, delay: number, instant: boolean): void {
    if (obj.removing) return;
    this.buildingEvents.delete(obj);
    obj.removing = true;
    this.memberships.get(obj)?.bounds.delete(obj);
    this.untrackPlaceholder(obj);
    if (this.objects.get(obj.id) === obj) this.objects.delete(obj.id);
    this.unlinkBelt(obj);
    this.markNeighbors(obj);
    if (this.selected === obj) this.select(null);
    if (this.hovered === obj) this.setHovered(null);
    this.boundsDirty = true;
    if (instant || this.reducedMotion.matches) {
      this.destroy(obj);
      return;
    }
    copyPose(obj.from, obj.pose);
    obj.from.y += obj.lift;
    copyPose(obj.pose, obj.from);
    obj.lift = 0;
    obj.anim = 'exit';
    obj.t = 0;
    obj.delay = delay;
    obj.duration = DUR_EXIT * this.animScale;
    obj.scaleFrom = obj.scale;
    obj.alphaFrom = obj.alpha;
    this.animating.add(obj);
  }

  private destroy(obj: VizObject): void {
    this.memberships.get(obj)?.bounds.delete(obj);
    this.beltFlow.delete(obj);
    this.memberships.get(obj)?.objects.delete(obj);
    this.memberships.delete(obj);
    this.animating.delete(obj);
    this.glowing.delete(obj);
    this.dirty.delete(obj);
    this.freeSlot(obj);
    this.icons.release(obj);
    if (obj.shadowSlot >= 0) {
      const slot = obj.shadowSlot;
      this.shadowOwners[slot] = undefined;
      const from = this.shadows.release(slot);
      if (from !== undefined) {
        const moved = this.shadowOwners[from];
        if (moved) { moved.shadowSlot = slot; this.shadowOwners[slot] = moved; }
      }
      this.shadowOwners.length = this.shadows.size;
      obj.shadowSlot = -1;
    }
    if (this.objects.get(obj.id) === obj) this.objects.delete(obj.id);
    if (!this.objects.has(obj.id)) this.objectCandidates.delete(obj.id);
    this.unlinkBelt(obj);
  }

  /** 推进单个对象的动画；返回 true 表示本帧有变化 */
  private step(obj: VizObject, dt: number): boolean {
    if (obj.delay > 0) {
      obj.delay -= dt;
      return false;
    }
    obj.t = Math.min(1, obj.t + dt / Math.max(obj.duration, 1e-3));
    const t = obj.t;
    if (obj.anim === 'enter') {
      if (obj.kind === 'belt') {
        obj.grow = easeOutCubic(t);
        obj.alpha = clamp01(t * 4);
        obj.scale = 1;
        obj.lift = 0;
        obj.flash = (1 - t) * 0.5;
      } else {
        obj.alpha = clamp01(t / 0.2);
        obj.lift = obj.drop * (1 - easeOutBack(Math.min(1, t / 0.78), 1.3));
        obj.scale = 0.6 + 0.4 * easeOutBack(t, 1.7);
        if (!obj.landed && t >= 0.6) {
          obj.landed = true;
          if (obj.kind !== 'sorter' && !this.objectCandidates.has(obj.id)) this.rings.spawn(obj.pose.x, obj.pose.y, obj.pose.z, Math.max(obj.width, obj.depth), obj.kind === 'station' ? 1 : 0.75, 0.75 * Math.max(this.animScale, 0.5));
        }
        obj.flash = obj.landed ? (1 - t) * 1.5 : 0;
      }
      obj.ghost = obj.ghostTo;
    } else if (obj.anim === 'move') {
      const e = easeInOutCubic(t);
      const f = obj.from;
      const g = obj.target;
      const p = obj.pose;
      p.x = lerp(f.x, g.x, e);
      p.y = lerp(f.y, g.y, e);
      p.z = lerp(f.z, g.z, e);
      p.x2 = lerp(f.x2, g.x2, e);
      p.y2 = lerp(f.y2, g.y2, e);
      p.z2 = lerp(f.z2, g.z2, e);
      p.yaw = f.yaw + shortestAngle(f.yaw, g.yaw) * e;
      obj.lift = Math.sin(Math.PI * t) * obj.arc;
      obj.scale = lerp(obj.scaleFrom, 1, e);
      obj.alpha = lerp(obj.alphaFrom, 1, e);
      obj.ghost = lerp(obj.ghostFrom, obj.ghostTo, smoothstep(0.3, 1, t));
      // 由临时转为正式：落定时闪一下，像石块被点亮
      const solidify = obj.ghostFrom - obj.ghostTo > 0.5 ? smoothstep(0.5, 0.8, t) * (1 - smoothstep(0.8, 1, t)) : 0;
      obj.flash = Math.max(solidify * 0.9, obj.flash * (1 - Math.min(1, dt * 4)));
    } else if (obj.anim === 'exit') {
      const e = easeInCubic(t);
      if (obj.kind === 'belt') {
        obj.grow = 1 - e;
        obj.lift = 0;
      } else {
        obj.lift = Math.sin(Math.min(1, t * 2.2) * Math.PI * 0.5) * 0.6 - e * 3;
      }
      obj.scale = obj.scaleFrom * (1 - 0.4 * e);
      obj.alpha = obj.alphaFrom * (1 - smoothstep(0.25, 1, t));
      obj.flash = (1 - t) * 0.35;
    }
    if (t >= 1) this.finish(obj);
    return true;
  }

  private finish(obj: VizObject): void {
    if (obj.anim === 'exit') {
      this.destroy(obj);
      return;
    }
    this.finishPose(obj);
    this.animating.delete(obj);
    this.dirty.add(obj);
  }

  private finishPose(obj: VizObject): void {
    this.animating.delete(obj);
    copyPose(obj.pose, obj.target);
    obj.anim = null;
    obj.t = 1;
    obj.delay = 0;
    obj.lift = 0;
    obj.scale = 1;
    obj.grow = 1;
    obj.alpha = 1;
    obj.flash = 0;
    obj.ghost = obj.ghostTo;
    obj.landed = true;
    this.completeBuilding(obj);
  }

  /** 固定本次操作的建筑快照；后续替换会覆盖旧通知，旧操作不再补发 after。 */
  private beginBuilding(obj: VizObject, building: AlgoVizBuilding, frame: QueueFrame, operation: AlgoVizBuildingEvent['operation']): void {
    if (!this.options.onBuildingBefore && !this.options.onBuildingAfter) return;
    const event: AlgoVizBuildingEvent = {
      taskId: frame.taskId ?? this.generationTaskId,
      sequence: ++this.buildingSequence,
      candidateId: frame.candidateId,
      id: obj.id,
      building: {...building},
      operation,
    };
    this.buildingEvents.set(obj, event);
    this.options.onBuildingBefore?.(event);
  }

  /** 姿态已落定才消费通知；先删除再回调，重复收尾、撤销及已淘汰候选均不会误发。 */
  private completeBuilding(obj: VizObject): void {
    const event = this.buildingEvents.get(obj);
    if (!event) return;
    this.buildingEvents.delete(obj);
    if (this.disposed || obj.removing || this.objects.get(obj.id) !== obj || (event.candidateId && this.retiredCandidates.has(event.candidateId))) return;
    this.options.onBuildingAfter?.(event);
  }

  // -------------------------------------------------------------------------
  // 实例槽位与模型
  // -------------------------------------------------------------------------

  private allocSlot(obj: VizObject): void {
    let key = 'placeholder';
    let geometry = this.unitBox;
    let material: THREE.Material | THREE.Material[] = this.buildingMaterial;
    let specs: InstanceAttributeSpec[] = [STATE_SPEC, STAGE_SPEC];
    obj.placeholder = false;
    if (obj.kind === 'belt') {
      key = 'belt';
      geometry = this.beltBox;
      material = this.beltMaterial;
      specs = [STATE_SPEC, COLOR_SPEC, STAGE_SPEC, ...BELT_SPECS];
    } else if (obj.modelKey) {
      const entry = this.models.get(obj.modelKey);
      if (entry.status === 'ready' && entry.geometry && this.warmup.isReady(this.ensureModelPool(entry))) {
        key = obj.modelKey;
        geometry = entry.geometry;
        if (obj.kind !== 'sorter') {
          obj.width = entry.size.x;
          obj.depth = entry.size.z;
          obj.height = Math.max(0.5, entry.size.y);
        } else {
          obj.depth = Math.max(0.2, entry.size.z);
        }
      } else {
        obj.placeholder = true;
      }
    } else {
      obj.placeholder = true;
    }
    let pool = this.pools.get(key);
    if (!pool) {
      pool = new InstancePool(key, geometry, material, specs, this.world, key === 'belt' ? 256 : 32);
      this.pools.set(key, pool);
      this.owners.set(key, []);
    }
    this.poolUsage.touch(key);
    obj.pool = pool;
    obj.slot = pool.alloc();
    (this.owners.get(key) as (VizObject | undefined)[])[obj.slot] = obj;
    pool.set('aColor', obj.slot, obj.colorIndex);
    if (obj.placeholder && obj.modelKey) {
      let placeholders = this.placeholders.get(obj.modelKey);
      if (!placeholders) this.placeholders.set(obj.modelKey, (placeholders = new Set()));
      placeholders.add(obj);
    }
  }

  /** 共享模型池先完成异步编译，避免第一次模型切换把着色器等待塞进动画绘制帧。 */
  private ensureModelPool(entry: ModelEntry): InstancePool {
    let pool = this.pools.get(entry.key);
    if (!pool) {
      const materials = entry.parts.map(part => this.createBuildingMaterial(part.map, part.emissiveMap, part.color, part.emissive, part.kind, part.orm, part.native, part.mask, part.normalMap, part.unlit, part.light, part.kind === 'effect' && !part.map && !part.lightId, part.lightShape, part.secondaryLight, part.labTint));
      pool = new InstancePool(entry.key, entry.geometry!, materials, [STATE_SPEC, STAGE_SPEC], this.world, 32);
      this.pools.set(entry.key, pool);
      this.owners.set(entry.key, []);
      this.ownedPools.add(pool);
      this.poolUsage.touch(entry.key);
      this.warmup.prepare(pool);
    }
    return pool;
  }

  private freeSlot(obj: VizObject): void {
    this.untrackPlaceholder(obj);
    if (!obj.pool || obj.slot < 0) return;
    const pool = obj.pool;
    const owners = this.owners.get(pool.key);
    if (owners && owners[obj.slot] === obj) owners[obj.slot] = undefined;
    const from = obj.pool.release(obj.slot);
    if (owners) {
      const moved = from === undefined ? undefined : owners[from];
      if (moved) { moved.slot = obj.slot; owners[obj.slot] = moved; }
      owners.length = obj.pool.size;
    }
    obj.pool = null;
    obj.slot = -1;
    if (!pool.size) this.cachePrunePending = true;
  }

  /** 动画退场的旧对象仍占用资源；等最后一个槽位归还后再释放，避免过渡时缺失模型。 */
  private pruneGenerationCache(): void {
    this.cachePrunePending = false;
    for (const key of this.poolUsage.stale()) {
      const pool = this.pools.get(key);
      if (pool?.size) continue;
      if (pool) {
        pool.dispose();
        if (this.ownedPools.delete(pool)) pool.disposeMaterials();
        this.pools.delete(key);
        this.owners.delete(key);
      }
      this.poolUsage.forget(key);
    }
    const protectedKeys = new Set(this.pools.keys());
    for (const key of this.placeholders.keys()) protectedKeys.add(key);
    this.models.prune(protectedKeys);
    for (const key of this.readyModels) if (!this.models.peek(key)) this.readyModels.delete(key);
  }

  private untrackPlaceholder(obj: VizObject): void {
    if (!obj.modelKey) return;
    const placeholders = this.placeholders.get(obj.modelKey);
    placeholders?.delete(obj);
    if (!placeholders?.size) this.placeholders.delete(obj.modelKey);
  }

  /** 模型加载回调仅登记待迁移类型，避免冷加载时同步重建整场对象。 */
  private onModelSettled(key: string): void {
    if (this.disposed) return;
    const entry = this.models.peek(key);
    if (entry?.status === 'ready' && entry.geometry) this.ensureModelPool(entry);
    this.touch();
  }

  /** 每帧迁移有限占位体；退出和重置同步撤销索引，失败模型保留原占位体。 */
  private updateModelObjects(work: FrameWorkBudget): void {
    let processed = 0;
    for (const key of this.readyModels) {
      const pool = this.pools.get(key);
      if (!pool || !this.warmup.isReady(pool)) { this.readyModels.delete(key); continue; }
      const placeholders = this.placeholders.get(key);
      if (placeholders) for (const obj of placeholders) {
        if (this.memberships.get(obj)?.discarding) continue;
        if (processed >= 128 || !work.take()) return;
        processed++;
        this.freeSlot(obj);
        this.allocSlot(obj);
        this.memberships.get(obj)?.bounds.update(obj);
        if (obj.placeholder) break;
        obj.flash = Math.max(obj.flash, 0.5);
        this.glowing.add(obj);
        this.dirty.add(obj);
        this.boundsDirty = true;
      }
      this.readyModels.delete(key);
    }
  }

  // -------------------------------------------------------------------------
  // 传送带连接
  // -------------------------------------------------------------------------

  private linkBelt(obj: VizObject): void {
    this.beltFlow.invalidate(obj);
    for (const input of this.beltInputs.get(obj.id) ?? []) this.beltFlow.invalidate(input);
    const out = obj.kind === 'belt' ? obj.building.outputId : undefined;
    if (!out) return;
    let set = this.beltInputs.get(out);
    if (!set) this.beltInputs.set(out, (set = new Set()));
    set.add(obj);
  }

  private unlinkBelt(obj: VizObject): void {
    for (const input of this.beltInputs.get(obj.id) ?? []) this.beltFlow.invalidate(input);
    const out = obj.kind === 'belt' ? obj.building.outputId : undefined;
    if (!out) return;
    const set = this.beltInputs.get(out);
    if (!set) return;
    set.delete(obj);
    if (!set.size) this.beltInputs.delete(out);
    const target = this.objects.get(out);
    if (target) {
      this.dirty.add(target);
      this.markNeighbors(target);
    }
  }

  /** 对象位置或存在性变化后，重绘与它相连的传送带 */
  private markNeighbors(obj: VizObject): void {
    this.beltGeometry.markVerticalRun(obj, this.objects, this.beltInputs, this.dirty);
    const inputs = this.beltInputs.get(obj.id);
    if (inputs) for (const belt of inputs) {
      this.dirty.add(belt);
      // 输入段的端点截面也依赖本节点的下一段朝向。
      for (const previous of this.beltInputs.get(belt.id) ?? []) this.dirty.add(previous);
    }
    if (obj.kind === 'belt' && obj.building.outputId) {
      const out = this.objects.get(obj.building.outputId);
      if (out && out.kind === 'belt') {
        this.dirty.add(out);
        for (const input of this.beltInputs.get(out.id) ?? []) this.dirty.add(input);
        const next = out.building.outputId ? this.objects.get(out.building.outputId) : undefined;
        if (next?.kind === 'belt') this.dirty.add(next);
      }
    }
  }

  // -------------------------------------------------------------------------
  // 世界图标
  // -------------------------------------------------------------------------

  /** 图标所属分组：仅具明确入口/出口角色的传送带分别归入 beltInput / beltOutput，其余带不绘制图标，非带建筑归入 building */
  private iconGroup(obj: VizObject): AlgoVizIconGroup | null {
    if (obj.kind === 'belt') {
      if (obj.building.iconRole === 'input') return 'beltInput';
      if (obj.building.iconRole === 'output') return 'beltOutput';
      return null;
    }
    return 'building';
  }

  /** 解析对象的图标并交给写入阶段；数据由外部 icon 回调提供，槽位随开关与精灵图状态在写入时分配或释放 */
  private resolveIcon(obj: VizObject): void {
    obj.icon = this.iconGroup(obj) ? this.options.icon?.(obj.building) ?? null : null;
  }

  /**
   * 写入对象上方的图标；分配与释放都由同一个判定驱动，开关切换、精灵图迟到、退场对象都会自行归位。
   * 锚点：建筑为模型顶面上方，传送带为带面上方；跟随入场下落、平移抬升与候选平台偏移。
   */
  private writeIcon(obj: VizObject, candidate: CandidateStage | undefined): void {
    const icon = obj.icon;
    const group = this.iconGroup(obj);
    if (!icon || !group || !this.icons.ready || !this.iconVisibility[group]) {
      if (obj.iconSlot >= 0) this.icons.release(obj);
      return;
    }
    this.icons.alloc(obj);
    const p = obj.pose;
    let top: number;
    let size: number;
    if (obj.kind === 'belt') {
      top = BELT_THICKNESS + 0.1;
      size = ICON_BELT_SIZE;
    } else {
      const entry = obj.modelKey && !obj.placeholder ? this.models.get(obj.modelKey) : null;
      top = (entry?.geometry ? entry.center.y + entry.size.y / 2 : obj.height) * obj.scale + 0.25;
      size = THREE.MathUtils.clamp(Math.min(obj.width, obj.depth) * 0.7, ICON_BUILDING_MIN, ICON_BUILDING_MAX);
    }
    const style = group === 'beltInput' ? 1 : group === 'beltOutput' ? 2 : 0;
    this.icons.set(obj.iconSlot, icon, p.x, p.y + obj.lift + top, p.z, size, obj.alpha * (1 - obj.ghost * 0.4), 0, candidate ? candidate.displaySlot + 1 : 0, style);
  }

  // -------------------------------------------------------------------------
  // 写入实例
  // -------------------------------------------------------------------------

  private writeObject(obj: VizObject): void {
    const pool = obj.pool;
    if (!pool || obj.slot < 0 || this.memberships.get(obj)?.discarding) return;
    if (obj.kind === 'belt') this.composeBelt(obj, pool);
    else if (obj.kind === 'sorter') this.composeSorter(obj);
    else this.composeBuilding(obj);
    this.writeObjectPlacement(obj);
  }

  /** 选中脉冲、悬停及模型闪白只影响机身状态，无需重算带段、图标和阴影。 */
  private writeState(obj: VizObject): void {
    if (obj.pool && obj.slot >= 0) obj.pool.set('aState', obj.slot, obj.alpha, obj.flash, obj.ghost, obj.highlight);
  }

  /** 将已计算的局部矩阵放到候选平台；局部姿态仅在建筑变化时更新，平台位移和失败色由共享uniform提供。 */
  private writeObjectPlacement(obj: VizObject): void {
    const pool = obj.pool;
    if (!pool || obj.slot < 0) return;
    const candidate = this.memberships.get(obj);

    pool.setMatrix(obj.slot, this.m);
    this.writeState(obj);
    pool.set('aStage', obj.slot, candidate ? candidate.displaySlot + 1 : 0);
    if (obj.shadowSlot >= 0) {
      const lift = Math.max(0, obj.lift);
      const size = 1.12 * obj.scale;
      const strength = obj.alpha * clamp01(1 - lift / 9) * (1 - obj.ghost * 0.55);
      this.shadows.set(obj.shadowSlot, obj.pose.x, obj.pose.z, obj.pose.yaw, obj.width * size, obj.depth * size, strength, candidate ? candidate.displaySlot + 1 : 0);
    }
    this.writeIcon(obj, candidate);
  }

  private composeBuilding(obj: VizObject): void {
    const p = obj.pose;
    const k = obj.scale;
    this.v.set(p.x, p.y + obj.lift, p.z);
    this.q.setFromAxisAngle(this.yAxis, p.yaw);
    if (obj.placeholder) this.s.set(obj.width * 0.9 * k, obj.height * k, obj.depth * 0.9 * k);
    else this.s.set(k, k, k);
    this.m.compose(this.v, this.q, this.s);
  }

  /** 分拣器：模型沿 +Z 拉伸到首尾两端之间 */
  private composeSorter(obj: VizObject): void {
    const p = obj.pose;
    const dx = p.x2 - p.x;
    const dz = p.z2 - p.z;
    const length = Math.hypot(dx, dz);
    const yaw = length > 1e-3 ? Math.atan2(dx, dz) : p.yaw;
    const span = Math.max(length, 0.6);
    const k = obj.scale;
    this.v.set((p.x + p.x2) / 2, Math.max(p.y, p.y2) + obj.lift, (p.z + p.z2) / 2);
    this.q.setFromAxisAngle(this.yAxis, yaw);
    if (obj.placeholder) this.s.set(0.4 * k, 0.5 * k, span * k);
    else this.s.set(k, k, (span / obj.depth) * k);
    this.m.compose(this.v, this.q, this.s);
  }

  /**
   * 传送带共享节点截面，升降与转角使用同一斜接边界；箭头沿连接累计相位。
   * 生长只裁短当前带段，不改变下游的动画原点；链首向后补半格。
   */
  private composeBelt(obj: VizObject, pool: InstancePool): void {
    const shape = this.beltGeometry.shape(obj, this.objects, this.beltInputs);
    this.ax.subVectors(shape.end, shape.start);
    this.ay.copy(shape.up).multiplyScalar(BELT_THICKNESS);
    this.az.copy(shape.side).multiplyScalar(BELT_WIDTH * obj.scale);
    this.m.makeBasis(this.ax, this.ay, this.az);
    this.v.addVectors(shape.start, shape.end).multiplyScalar(0.5);
    this.m.setPosition(this.v);
    const flow = this.beltFlow.get(obj);
    pool.set('aFlow', obj.slot, flow.phase - shape.head * flow.frequency,
      (this.beltGeometry.span(obj, this.objects) + shape.head) * flow.frequency * Math.max(obj.grow, 1e-3));
    pool.set('aStartSide', obj.slot, shape.startSide.x, shape.startSide.y, shape.startSide.z);
    pool.set('aStartUp', obj.slot, shape.startUp.x, shape.startUp.y, shape.startUp.z);
    pool.set('aEndSide', obj.slot, shape.endSide.x, shape.endSide.y, shape.endSide.z);
    pool.set('aEndUp', obj.slot, shape.endUp.x, shape.endUp.y, shape.endUp.z);
  }

  // -------------------------------------------------------------------------
  // 取景与状态
  // -------------------------------------------------------------------------

  private recomputeBounds(): void {
    this.boundsDirty = false;
    this.boundsAt = this.time;
    if (this.candidates.size) {
      this.recomputeCandidateBounds();
      return;
    }
    let minX = Infinity;
    let minZ = Infinity;
    let maxX = -Infinity;
    let maxZ = -Infinity;
    // 等距相机的右轴水平，上轴指向上方；投影半径直接取各轴半宽之和，免去每栋建筑十个顶点及临时数组。
    this.rig.screenAxes(this.ax, this.ay);
    const right = this.ax, up = this.ay;
    let minR = Infinity, maxR = -Infinity, minU = Infinity, maxU = -Infinity;
    for (const obj of this.objects.values()) {
      const t = obj.target;
      const hw = obj.kind === 'belt' ? 0.5 : obj.width / 2;
      const hd = obj.kind === 'belt' ? 0.5 : obj.depth / 2;
      minX = Math.min(minX, t.x - hw, t.x2 - hw);
      maxX = Math.max(maxX, t.x + hw, t.x2 + hw);
      minZ = Math.min(minZ, t.z - hd, t.z2 - hd);
      maxZ = Math.max(maxZ, t.z + hd, t.z2 + hd);
      if (!this.rig.autoFrame) continue;
      const r = t.x * right.x + t.z * right.z;
      const u = t.x * up.x + t.z * up.z;
      const dr = hw * Math.abs(right.x) + hd * Math.abs(right.z);
      const du = hw * Math.abs(up.x) + hd * Math.abs(up.z);
      const endR = t.x2 * right.x + t.z2 * right.z;
      const endU = t.x2 * up.x + t.z2 * up.z;
      minR = Math.min(minR, r - dr, endR);
      maxR = Math.max(maxR, r + dr, endR);
      minU = Math.min(minU, Math.min(u - du, endU) + t.y * up.y);
      maxU = Math.max(maxU, Math.max(u + du, endU) + (t.y + (obj.kind === 'belt' ? 0.3 : obj.height)) * up.y);
    }
    const empty = !Number.isFinite(minX);
    this.island.setTarget(empty ? null : { minX, minZ, maxX, maxZ });
    if (this.firstFrame) {
      this.island.snap();
      this.firstFrame = false;
    }
    if (!this.rig.autoFrame) return;
    // 平台外沿与檐层一并计入，使平台完整可见。
    const visit = (x: number, y: number, z: number): void => {
      const r = x * right.x + y * right.y + z * right.z;
      const u = x * up.x + y * up.y + z * up.z;
      if (r < minR) minR = r;
      if (r > maxR) maxR = r;
      if (u < minU) minU = u;
      if (u > maxU) maxU = u;
    };
    const b = this.island.getBounds();
    const goal = empty ? null : { minX: minX - 3.5, minZ: minZ - 3.5, maxX: maxX + 3.5, maxZ: maxZ + 3.5 };
    const ix0 = goal ? goal.minX : b.x;
    const iz0 = goal ? goal.minZ : b.y;
    const ix1 = goal ? goal.maxX : b.z;
    const iz1 = goal ? goal.maxZ : b.w;
    for (const [px, pz] of [[ix0, iz0], [ix1, iz0], [ix0, iz1], [ix1, iz1]]) {
      visit(px, 0.2, pz);
      visit(px, -1.7, pz);
    }
    this.rig.frameProjected(minR, maxR, minU, maxU, this.time < 0.05);
  }

  private recomputeCandidateBounds(): void {
    let span = 32;
    for (const candidate of this.candidates.values()) {
      const range = candidate.discarding ? undefined : candidate.bounds.get();
      if (range) span = Math.max(span, range.maxX - range.minX + 24, range.maxZ - range.minZ + 24);
    }
    this.candidateSpacing = Math.max(this.candidateSpacing, span);
    span = this.candidateSpacing;
    this.rig.screenAxes(this.ax, this.ay);
    let minR = Infinity, maxR = -Infinity, minU = Infinity, maxU = -Infinity;
    // 显示槽随在算候选复用；后台ordinal仅标识顺序，不让历史序号撑大平台间距。
    const orderedCandidates = Array.from(this.candidates.values()).sort((left, right) => left.displaySlot - right.displaySlot);
    if (!orderedCandidates.length) return;
    const columns = 3;
    for (const candidate of orderedCandidates) {
      const index = candidate.displaySlot;
      const range = candidate.discarding ? undefined : candidate.bounds.get();
      // 平台留白采用接近方形的包络；建筑坐标与比例保持真实，不能拉伸模型来凑方形。
      if (range) {
        const cx = (range.minX + range.maxX) / 2, cz = (range.minZ + range.maxZ) / 2;
        const width = range.maxX - range.minX, depth = range.maxZ - range.minZ;
        const minimum = Math.max(width, depth) / 1.35;
        const halfX = Math.max(width, minimum) / 2, halfZ = Math.max(depth, minimum) / 2;
        candidate.island.setTarget({minX: cx - halfX, maxX: cx + halfX, minZ: cz - halfZ, maxZ: cz + halfZ});
      } else if (!candidate.discarding) candidate.island.setTarget(null);
      if (candidate.alignIsland) { candidate.island.snap(); candidate.alignIsland = false; }
      const bounds = candidate.island.getBounds();
      const centered = orderedCandidates.length === 1 && candidate.id === this.winnerId;
      const targetX = centered ? 0 : (index % columns) * span;
      const targetZ = centered ? 0 : Math.floor(index / columns) * span;
      candidate.targetX = targetX - (bounds.x + bounds.z) / 2;
      candidate.targetZ = targetZ - (bounds.y + bounds.w) / 2;
      if (!candidate.positioned) {
        candidate.x = candidate.targetX;
        candidate.z = candidate.targetZ;
        candidate.positioned = true;
        this.dirtyCandidate(candidate);
      }
      for (const [px, pz] of [[bounds.x, bounds.y], [bounds.z, bounds.y], [bounds.x, bounds.w], [bounds.z, bounds.w]]) {
        for (const height of [-2, 12]) {
          const position = new THREE.Vector3(px + candidate.targetX, height, pz + candidate.targetZ);
          const right = position.dot(this.ax), up = position.dot(this.ay);
          minR = Math.min(minR, right); maxR = Math.max(maxR, right);
          minU = Math.min(minU, up); maxU = Math.max(maxU, up);
        }
      }
    }
    this.rig.frameProjected(minR, maxR, minU, maxU, false);
  }

  /** 只扫描本候选实体，包含同 ID 换型后尚在退场的旧对象。 */
  private candidateAnimating(candidate: CandidateStage): boolean {
    if (!this.animating.size) return false;
    if (this.animating.size < candidate.objects.size) {
      for (const obj of this.animating) if (this.memberships.get(obj) === candidate) return true;
    } else for (const obj of candidate.objects) if (this.animating.has(obj)) return true;
    return false;
  }

  private dirtyCandidate(candidate: CandidateStage): void {
    this.stageTransforms[candidate.displaySlot + 1].set(candidate.x, candidate.y, candidate.z, candidate.failMix);
  }

  /** 九槽位独立推进升起、建筑动画和红色退场；其他平台不因槽位复用重新排序。 */
  private updateCandidates(dt: number, work = new FrameWorkBudget(), playing = true): void {
    if (!this.candidates.size) return;
    const originalQueue = this.queue;
    const originalBudget = this.budget;
    const stages = Array.from(this.candidates.values());
    const first = this.candidateCursor % Math.max(1, stages.length);
    try {
      for (let offset = 0; offset < stages.length; offset++) {
        const candidate = stages[(first + offset) % stages.length];
        const moving = Math.abs(candidate.x - candidate.targetX) + Math.abs(candidate.z - candidate.targetZ) > 0.001;
        const blend = this.reducedMotion.matches || this.skipping ? 1 : 1 - Math.exp(-dt * 7);
        candidate.x = lerp(candidate.x, candidate.targetX, blend);
        candidate.z = lerp(candidate.z, candidate.targetZ, blend);
        if (moving) this.dirtyCandidate(candidate);
        candidate.age += dt * this.speed;
        if (candidate.discarding) {
          candidate.exitElapsed = this.skipping || this.reducedMotion.matches ? 0.8 : Math.min(0.8, candidate.exitElapsed + dt * this.speed);
          candidate.failMix = Math.min(1, candidate.exitElapsed / 0.18);
          const fall = Math.max(0, (candidate.exitElapsed - 0.18) / 0.62);
          candidate.y = -120 * fall * fall;
          candidate.island.setFail(candidate.failMix);
          this.dirtyCandidate(candidate);
        } else if (playing) {
          candidate.enterElapsed = this.skipping || this.reducedMotion.matches ? 0.5 : Math.min(0.5, candidate.enterElapsed + dt * this.speed);
          const y = candidate.enterFrom * (1 - easeOutCubic(candidate.enterElapsed / 0.5));
          if (y !== candidate.y) { candidate.y = y; this.dirtyCandidate(candidate); }
          candidate.island.setFail(0);
        }
        if (playing && !candidate.discarding) {
          this.queue = candidate.queue;
          this.budget = candidate.budget;
          this.processQueue(dt, work);
          candidate.budget = this.budget;
          if (!candidate.queue.length && candidate.snapshot) this.applyCandidateSnapshot(candidate, this.skipping || this.reducedMotion.matches, work);
        }
        if (this.settled && stages.length === 1 && candidate.id === this.winnerId && !candidate.queue.length && !candidate.snapshot && !this.candidateAnimating(candidate)) {
          if (this.winnerFocusStarted < 0) this.winnerFocusStarted = this.time;
          if (!this.winnerFocusDone && this.time - this.winnerFocusStarted >= 0.5 && !this.pointer) {
            candidate.x = candidate.targetX;
            candidate.z = candidate.targetZ;
            this.dirtyCandidate(candidate);
            this.boundsDirty = true;
            this.winnerFocusDone = this.focusWinnerNow = true;
          }
        }
        candidate.island.group.position.set(candidate.x, candidate.y, candidate.z);
        candidate.island.update(dt, this.time, this.reducedMotion.matches);
      }
    } finally {
      this.queue = originalQueue;
      this.budget = originalBudget;
      this.candidateCursor = (first + 1) % Math.max(1, stages.length);
    }
  }

  /** 快照的索引、撤销与应用分帧执行；尚未完成时保留游标，不能提前宣布候选已播完。 */
  private applyCandidateSnapshot(candidate: CandidateStage, instant: boolean, work: FrameWorkBudget): void {
    const snapshot = candidate.snapshot;
    if (!snapshot) return;
    snapshot.process(candidate.objects, item => this.applyItem(item, instant), work);
    if (snapshot.done) { candidate.snapshot = undefined; candidate.alignIsland = true; this.boundsDirty = true; }
    this.touch();
  }

  private setHovered(obj: VizObject | null): void {
    if (obj === this.hovered) return;
    const previous = this.hovered;
    this.hovered = obj;
    if (previous && previous !== this.selected) {
      previous.highlight = 0;
      this.writeState(previous);
    }
    if (obj && obj !== this.selected) {
      obj.highlight = 0.5;
      this.writeState(obj);
    }
    const text = this.hoverText(obj);
    this.overlay.showTooltip(text, this.hoverX, this.hoverY);
    this.container.style.cursor = obj ? 'pointer' : '';
  }

  /** 悬停提示文案：选中的建筑由使用方的详情面板展示，不再叠加悬停提示 */
  private hoverText(obj: VizObject | null): string | null {
    return obj && obj !== this.selected && this.options.describe ? this.options.describe(obj.building) : null;
  }

  private pick(x: number, y: number): VizObject | null {
    this.ndc.set((x / this.width) * 2 - 1, -(y / this.height) * 2 + 1);
    this.raycaster.setFromCamera(this.ndc, this.rig.camera);
    const hits: THREE.Intersection[] = [];
    for (const pool of this.pools.values()) pool.raycast(this.raycaster, this.stageTransforms, hits);
    hits.sort((a, b) => a.distance - b.distance);
    for (const hit of hits) {
      const key = hit.object.userData.poolKey as string | undefined;
      const owner = key !== undefined && hit.instanceId !== undefined ? this.owners.get(key)?.[hit.instanceId] : undefined;
      if (owner && !owner.removing) return owner;
    }
    return null;
  }

  /** 标记状态变化：刷新空场景提示并请求发送进度 */
  private touch(): void {
    this.progressVersion++;
    if (this.supported && !this.disposed) {
      this.overlay.setEmpty(this.candidates.size === 0 && this.objects.size === 0 && this.queue.length === 0 && this.animating.size === 0);
    }
  }

  private emitProgress(): void {
    if (!this.options.onProgress || this.progressSent === this.progressVersion) return;
    const now = performance.now();
    if (now - this.progressAt < 100) return;
    this.progressAt = now;
    this.progressSent = this.progressVersion;
    this.options.onProgress(this.getProgress());
  }

  // -------------------------------------------------------------------------
  // 事件
  // -------------------------------------------------------------------------

  private localPoint(e: { clientX: number; clientY: number }): { x: number; y: number } {
    const rect = this.container.getBoundingClientRect();
    return { x: e.clientX - rect.left, y: e.clientY - rect.top };
  }

  private readonly onPointerDown = (e: PointerEvent): void => {
    if (e.target !== this.renderer.domElement || this.pointer) return;
    const { x, y } = this.localPoint(e);
    this.renderer.domElement.setPointerCapture(e.pointerId);
    const panButton = e.button === 1 || e.button === 2 || (e.button === 0 && e.shiftKey);
    this.pointer = { id: e.pointerId, button: e.button, startX: x, startY: y, lastX: x, lastY: y, mode: panButton ? 'pan' : 'pending' };
    if (e.button === 1) e.preventDefault();
  };

  private readonly onPointerMove = (e: PointerEvent): void => {
    const { x, y } = this.localPoint(e);
    const drag = this.pointer;
    if (drag && drag.id === e.pointerId) {
      const dx = x - drag.lastX;
      const dy = y - drag.lastY;
      if (this.viewLocked && drag.mode !== 'pending') drag.mode = 'pending';
      if (!this.viewLocked && drag.mode === 'pending' && Math.hypot(x - drag.startX, y - drag.startY) > DRAG_THRESHOLD) {
        drag.mode = 'rotate';
        this.rig.beginRotate();
        this.setHovered(null);
      }
      if (drag.mode === 'rotate') this.rig.dragRotate(dx);
      else if (drag.mode === 'pan') this.rig.pan(dx, dy);
      drag.lastX = x;
      drag.lastY = y;
      this.container.style.cursor = drag.mode === 'pending' ? '' : 'grabbing';
      return;
    }
    if (e.target !== this.renderer.domElement) return;
    this.hoverX = x;
    this.hoverY = y;
    this.hoverPending = true;
  };

  private readonly onPointerUp = (e: PointerEvent): void => {
    const drag = this.pointer;
    if (!drag || drag.id !== e.pointerId) return;
    this.pointer = null;
    if (this.renderer.domElement.hasPointerCapture(e.pointerId)) this.renderer.domElement.releasePointerCapture(e.pointerId);
    this.container.style.cursor = '';
    if (drag.mode === 'rotate') {
      this.rig.endRotate();
      this.boundsDirty = true;
      return;
    }
    const moved = Math.hypot(drag.lastX - drag.startX, drag.lastY - drag.startY) > DRAG_THRESHOLD;
    if (drag.mode === 'pending' && !moved && drag.button === 0 && e.type === 'pointerup') {
      const hit = this.pick(drag.startX, drag.startY);
      this.select(hit ? hit.id : null);
    }
  };

  private readonly onPointerLeave = (): void => {
    if (!this.pointer) this.setHovered(null);
    this.hoverPending = false;
  };

  private readonly onWheel = (e: WheelEvent): void => {
    if (e.target !== this.renderer.domElement) return;
    e.preventDefault();
    if (this.viewLocked) return;
    const dy = e.deltaY * (e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? 400 : 1);
    const { x, y } = this.localPoint(e);
    this.rig.zoomAt(Math.exp(-dy * 0.0015), x, y);
  };

  private readonly onContextMenu = (e: MouseEvent): void => {
    if (e.target === this.renderer.domElement) e.preventDefault();
  };

  private readonly onDoubleClick = (e: MouseEvent): void => {
    if (e.target === this.renderer.domElement && !this.pick(this.localPoint(e).x, this.localPoint(e).y)) this.resetView();
  };

  private readonly onKeyDown = (e: KeyboardEvent): void => {
    if (e.key === 'Escape') this.select(null);
    else if (e.key === 'ArrowLeft') this.rotate(-1);
    else if (e.key === 'ArrowRight') this.rotate(1);
    else return;
    e.preventDefault();
  };

  private readonly onVisibility = (): void => this.updateRunning();
  private readonly onContextRestored = (): void => this.backdrop.invalidate();

  private bindEvents(): void {
    const canvas = this.renderer.domElement;
    canvas.addEventListener('pointerdown', this.onPointerDown);
    canvas.addEventListener('pointermove', this.onPointerMove);
    canvas.addEventListener('pointerup', this.onPointerUp);
    canvas.addEventListener('pointercancel', this.onPointerUp);
    canvas.addEventListener('pointerleave', this.onPointerLeave);
    canvas.addEventListener('wheel', this.onWheel, { passive: false });
    canvas.addEventListener('contextmenu', this.onContextMenu);
    canvas.addEventListener('dblclick', this.onDoubleClick);
    canvas.addEventListener('keydown', this.onKeyDown);
    canvas.addEventListener('webglcontextrestored', this.onContextRestored);
    document.addEventListener('visibilitychange', this.onVisibility);
    this.resizeObserver = new ResizeObserver(() => this.onContainerResize());
    this.resizeObserver.observe(this.container);
    this.intersectionObserver = new IntersectionObserver((entries) => {
      this.inView = entries[entries.length - 1].isIntersecting;
      this.updateRunning();
    });
    this.intersectionObserver.observe(this.container);
  }

  private unbindEvents(): void {
    const canvas = this.renderer.domElement;
    canvas.removeEventListener('pointerdown', this.onPointerDown);
    canvas.removeEventListener('pointermove', this.onPointerMove);
    canvas.removeEventListener('pointerup', this.onPointerUp);
    canvas.removeEventListener('pointercancel', this.onPointerUp);
    canvas.removeEventListener('pointerleave', this.onPointerLeave);
    canvas.removeEventListener('wheel', this.onWheel);
    canvas.removeEventListener('contextmenu', this.onContextMenu);
    canvas.removeEventListener('dblclick', this.onDoubleClick);
    canvas.removeEventListener('keydown', this.onKeyDown);
    canvas.removeEventListener('webglcontextrestored', this.onContextRestored);
    document.removeEventListener('visibilitychange', this.onVisibility);
    this.resizeObserver.disconnect();
    this.intersectionObserver.disconnect();
  }

  // -------------------------------------------------------------------------
  // 尺寸与循环：容器不可见或页面隐藏时暂停
  // -------------------------------------------------------------------------

  /** 调整画布会清空绘图缓冲，尺寸变化后立即重绘一帧，避免闪烁；容器隐藏或离树（0×0）时保留原缓冲与包围盒。 */
  private onContainerResize(): void {
    if (this.disposed) return;
    const w = this.container.clientWidth;
    const h = this.container.clientHeight;
    if (w <= 0 || h <= 0) return;
    if (w === this.width && h === this.height) return;
    this.resize();
    this.boundsDirty = true;
    this.boundsAt = -1;
    if (this.running) this.frame(0);
  }

  private resize(): void {
    const w = Math.max(this.container.clientWidth, 1);
    const h = Math.max(this.container.clientHeight, 1);
    const dpr = Math.min(window.devicePixelRatio || 1, this.quality.maxDpr);
    this.width = w;
    this.height = h;
    this.renderer.setDrawingBufferSize(w, h, dpr);
    this.rig.setViewport(w, h);
    this.uniforms.uAspect.value = w / h;
    this.uniforms.uPixel.value = dpr;
    this.nextInstantDrawAt = 0;
  }

  private updateRunning(): void {
    const shouldRun = this.inView && !document.hidden && !this.disposed;
    if (shouldRun === this.running) return;
    this.running = shouldRun;
    if (shouldRun) {
      this.lastNow = performance.now();
      this.rafId = requestAnimationFrame(this.tick);
    } else {
      cancelAnimationFrame(this.rafId);
    }
  }

  private readonly tick = (now: number): void => {
    if (!this.running) return;
    this.rafId = requestAnimationFrame(this.tick);
    // 动画步长封顶 0.1 秒保持平滑；队列按真实耗时出队，帧率低时也能跟上算法
    const elapsed = Math.min((now - this.lastNow) / 1000, 1);
    const dt = Math.min(elapsed, 0.1);
    this.lastNow = now;
    if (this.frame(dt, elapsed)) this.fpsFrames++;
    this.fpsTime += elapsed;
    if (this.fpsTime >= 0.5) {
      const info = this.renderer.info.render;
      this.options.onStats?.({ fps: this.fpsFrames / this.fpsTime, drawCalls: info.calls, triangles: info.triangles });
      this.fpsFrames = 0;
      this.fpsTime = 0;
    }
  };

  private frame(dt: number, elapsed = dt): boolean {
    const reduced = this.reducedMotion.matches;
    this.focusWinnerNow = false;
    // 候选实时演算使用真实可见时长，低帧率不能把退场、落位和取景动画拉长数倍；隐藏时updateRunning已停止并重置时钟。
    const sceneDt = this.candidates.size ? elapsed : dt;
    this.time += sceneDt;
    this.uniforms.uTime.value = this.time;
    this.uniforms.uFlow.value = reduced ? 0 : 1.1;

    if (this.themeT < 1 && this.themeFrom) {
      this.themeT = Math.min(this.themeT + dt / THEME_DURATION, 1);
      lerpPalette(this.palette, this.themeFrom, this.palettes[this.themeName], easeInOutCubic(this.themeT));
      if (this.themeT >= 1) this.themeFrom = null;
    }

    const work = new FrameWorkBudget();
    this.releaseDiscardedCandidates(work);
    this.promoteWaitingCandidates();
    this.updateModelObjects(work);
    const animDt = this.paused && !this.skipping ? 0 : sceneDt;
    if (!this.paused || this.skipping) {
      this.processQueue(elapsed, work);
      this.updateCandidates(sceneDt, work);
    } else this.updateCandidates(sceneDt, work, false);
    if (this.animating.size && (animDt > 0 || this.skipping)) {
      for (const obj of this.animating) {
        if (this.skipping) {
          if (!work.take()) break;
          this.finish(obj);
          continue;
        }
        // 带段入场只改变自身生长比例。邻接截面仅在移动、首帧恢复带宽或连接关系变化时失效。
        const changesJoint = obj.kind === 'belt' && (obj.anim === 'move' || obj.scale !== 1);
        if (this.step(obj, animDt)) {
          this.dirty.add(obj);
          if (changesJoint && !obj.removing) this.markNeighbors(obj);
        }
      }
      if (!this.animating.size) this.touch();
    }
    // 模型到达后的闪白：对象已不在动画中时由这里衰减，否则闪白会一直残留成一层白光
    if (this.glowing.size && animDt > 0) {
      const keep = 1 - Math.min(1, animDt * 4);
      for (const obj of this.glowing) {
        if (obj.anim) {
          this.glowing.delete(obj);
          continue;
        }
        obj.flash *= keep;
        if (obj.flash < 0.01) {
          obj.flash = 0;
          this.glowing.delete(obj);
        }
        this.writeState(obj);
      }
    }
    if (this.selected) {
      this.selected.highlight = 0.55 + Math.sin(this.time * 5) * 0.25;
      this.writeState(this.selected);
    }
    this.beltFlow.update(this.objects, this.beltInputs, this.dirty);
    this.beltGeometry.beginFrame();
    for (const obj of this.dirty) if (obj.pool) this.writeObject(obj);
    for (const candidate of this.candidates.values()) this.dirtyCandidate(candidate);
    this.dirty.clear();
    if (this.cachePrunePending) this.pruneGenerationCache();
    this.rings.update(animDt);

    const instantPending = this.skipping && (this.queue.length > 0 || this.animating.size > 0 || this.readyModels.size > 0
      || Array.from(this.candidates.values()).some(candidate => candidate.queue.length > 0 || candidate.snapshot || candidate.discarding));
    // 慢设备的 GPU/驱动阻塞会落在下一次 RAF 间隔里；跳过期间给队列留出计算窗口，避免每次慢绘制后只处理一小批。
    // 下一帧没有绘制便不再推迟，窗口最长半秒；完成帧始终立即绘制，resize/主题强制刷新仍可把截止清零。
    if (instantPending && this.drewLastFrame && this.nextInstantDrawAt > 0) {
      const cooldown = Math.min(INSTANT_MAX_DRAW_COOLDOWN_MS, Math.max(this.lastDrawDurationMs, elapsed * 1000) * 2);
      this.nextInstantDrawAt = Math.max(this.nextInstantDrawAt, performance.now() + cooldown);
    }
    const draw = !instantPending || performance.now() >= this.nextInstantDrawAt;
    if (draw && this.boundsDirty && (this.boundsAt < 0 || this.time - this.boundsAt > 0.12)) this.recomputeBounds();
    this.island.update(dt, this.time, reduced);
    this.rig.update(sceneDt, this.focusWinnerNow);

    if (draw && this.hoverPending && !this.pointer) {
      this.hoverPending = false;
      this.setHovered(this.pick(this.hoverX, this.hoverY));
      if (this.hovered) this.overlay.showTooltip(this.hoverText(this.hovered), this.hoverX, this.hoverY);
    }

    if (draw) {
      const drawStart = performance.now();
      const camera = this.rig.camera;
      // 自动取景通常包含整个平台。手动放大或平移后才为真实模型维护可见前缀，程序化带段始终保留完整接头。
      const frustum = this.rig.autoFrame ? null
        : this.frustum.setFromProjectionMatrix(this.projection.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse));
      for (const pool of this.ownedPools) {
        pool.cull(frustum, this.stageTransforms, this.owners.get(pool.key)!);
        if (this.quality.simplifyDistant) this.detail.update(pool, this.rig.worldPerPixel);
      }
      for (const pool of this.pools.values()) pool.commit();
      this.shadows.commit();
      this.icons.setView(this.rig.worldPerPixel);
      this.icons.commit();
      this.backdrop.prepare(this.renderer, camera, this.width / this.height, this.time);
      this.renderer.render(this.scene, camera);
      this.lastDrawDurationMs = performance.now() - drawStart;
      this.nextInstantDrawAt = performance.now() + INSTANT_DRAW_INTERVAL_MS;
      this.trackSelection();
    }
    this.drewLastFrame = draw;
    this.emitProgress();
    return draw;
  }
}
