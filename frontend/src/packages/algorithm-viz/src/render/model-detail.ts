import * as THREE from 'three';
import type { InstancePool } from './pool';

// =============== 远景模型层级 ===============
// 正交相机中同型号机身的屏幕尺寸一致。保留原顶点与材质，远近景共用一个索引缓冲，仅切换材质绘制区间。
type Groups = THREE.BufferGeometry['groups'];
type Indices = Uint16Array | Uint32Array;

// 屏幕直径以 CSS 像素计。切回原网格的阈值稍大，避免缩放在边界附近来回切换。
const DISTANT_SIZE = 24;
const FULL_SIZE = 30;
const MIN_POOL_TRIANGLES = 100_000;

export interface DetailRequest {
  id: number;
  indices: Indices;
  groups: Groups;
  positions: Float32Array;
  uv: Float32Array;
}
export interface DetailResult {
  id: number;
  indices?: Indices;
  groups?: Groups;
}

interface Detail {
  full: Groups;
  distant?: Groups;
  index?: THREE.BufferAttribute;
}

/** 大批量远景才启动工作线程。索引跟随池回收，扩容后复用结果；线程不可用时继续绘制原模型。 */
export class ModelDetail {
  private worker?: Worker;
  private idleTimer = 0;
  private unavailable = false;
  private sequence = 0;
  private readonly pending = new Map<number, Detail>();
  private readonly details = new WeakMap<InstancePool, Detail>();

  update(pool: InstancePool, worldPerPixel: number): void {
    const { geometry, count } = pool.mesh;
    if (!count) return;
    const diameter = 2 * geometry.boundingSphere!.radius / worldPerPixel;
    let detail = this.details.get(pool);
    if (!detail) {
      const index = geometry.getIndex();
      if (this.unavailable || diameter > DISTANT_SIZE || !index || index.count < 1200 || index.count * count < MIN_POOL_TRIANGLES * 3) return;
      detail = { full: geometry.groups };
      this.details.set(pool, detail);
      this.request(geometry, detail);
    }
    if (!detail.index || !detail.distant) return;
    if (geometry.index !== detail.index) {
      // 首次安装或池扩容时释放原绘制缓冲，避免切换层级反复创建 GPU 索引。拾取使用独立的原始几何体。
      geometry.dispose();
      geometry.setIndex(detail.index);
    }
    const threshold = geometry.groups === detail.distant ? FULL_SIZE : DISTANT_SIZE;
    geometry.groups = diameter <= threshold ? detail.distant : detail.full;
  }

  private request(geometry: THREE.BufferGeometry, detail: Detail): void {
    try {
      window.clearTimeout(this.idleTimer);
      if (!this.worker) {
        this.worker = new Worker(new URL('./model-detail.worker.ts', import.meta.url), {type: 'module'});
        this.worker.onerror = this.worker.onmessageerror = () => this.dispose();
        this.worker.onmessage = ({data}: MessageEvent<DetailResult>) => {
          const target = this.pending.get(data.id);
          this.pending.delete(data.id);
          // 论坛预览可长时间留在实例池中，完成同批模型后只保留索引，归还线程和 WASM 内存。
          if (!this.pending.size) this.idleTimer = window.setTimeout(() => this.releaseWorker(), 2000);
          if (!target || !data.indices || !data.groups) return;
          target.index = new THREE.BufferAttribute(data.indices, 1);
          target.distant = data.groups;
        };
      }
      const id = ++this.sequence;
      this.pending.set(id, detail);
      this.worker.postMessage({
        id, groups: detail.full, indices: geometry.index!.array as Indices,
        positions: geometry.getAttribute('position').array as Float32Array,
        uv: geometry.getAttribute('uv').array as Float32Array,
      } satisfies DetailRequest);
    } catch {
      this.dispose();
    }
  }

  dispose(): void {
    this.unavailable = true;
    window.clearTimeout(this.idleTimer);
    this.releaseWorker();
    this.pending.clear();
  }

  private releaseWorker(): void {
    this.worker?.terminate();
    this.worker = undefined;
  }
}
