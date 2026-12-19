import * as THREE from 'three';
import { UploadRanges } from './upload-ranges';

/**
 * 实例池：一个几何体 + 一个材质对应一个 InstancedMesh，按槽位分配给场景对象。
 *
 * - 活动槽位连续存放，裁剪时可见实例排在前面；释放时用末端实例补位，调用方同步迁移后的对象引用
 * - 容量不足时翻倍重建 InstancedMesh，并拷贝全部实例数据
 * - 自定义的逐实例属性（状态、颜色索引、长度等）挂在池自有的几何体上，基础网格属性共享
 */

export interface InstanceAttributeSpec {
  readonly name: string;
  readonly itemSize: number;
  /** 新槽位的默认值 */
  readonly fill?: readonly number[];
}

const ZERO = new THREE.Matrix4().makeScale(0, 0, 0);

export class InstancePool {
  mesh: THREE.InstancedMesh;
  private capacity: number;
  private used = 0;
  private generationPeak = 0;
  private readonly minimumCapacity: number;
  private readonly arrays = new Map<string, Float32Array>();
  private matrixDirty = false;
  /** 矩阵按128实例分块；属性按256个标量分块，不把分散动画中间的静止实例全上传。 */
  private readonly matrixUploads = new UploadRanges(128 * 16);
  private readonly attributeUploads = new Map<string, UploadRanges>();
  private readonly dirtyAttributes = new Map<string, UploadRanges>();
  /** 局部包围球只在首次拾取或裁剪时建立，平台移动只需给球心加偏移。 */
  private bounds?: Float32Array;
  private readonly sphere = new THREE.Sphere();
  private readonly matrix = new THREE.Matrix4();
  private readonly localRay = new THREE.Ray();
  private readonly pickMesh: THREE.Mesh;

  constructor(
    readonly key: string,
    private readonly base: THREE.BufferGeometry,
    private readonly material: THREE.Material | THREE.Material[],
    private readonly specs: readonly InstanceAttributeSpec[],
    private readonly parent: THREE.Object3D,
    initialCapacity = 64,
    private readonly renderOrder = 0,
  ) {
    this.capacity = Math.max(8, initialCapacity);
    this.minimumCapacity = this.capacity;
    for (const spec of specs) {
      this.arrays.set(spec.name, new Float32Array(this.capacity * spec.itemSize));
      this.attributeUploads.set(spec.name, new UploadRanges(256));
    }
    this.mesh = this.createMesh();
    this.pickMesh = new THREE.Mesh(base, material);
    parent.add(this.mesh);
  }

  /** 活动槽位数，包含本帧位于视野外的实例。 */
  get size(): number {
    return this.used;
  }

  /** 无过渡重建时整池归零，保留 GPU 容量复用；新槽位由 alloc 重置，不逐个遍历旧建筑。 */
  clear(): void {
    this.used = 0;
    this.mesh.count = 0;
    this.matrixDirty = false;
    this.matrixUploads.clear();
    for (const range of this.dirtyAttributes.values()) range.clear();
    this.dirtyAttributes.clear();
  }

  /** 保留上次任务的容量需求；更早大蓝图留下的空闲缓冲在新任务开始时缩小。 */
  beginGeneration(): void {
    const required = Math.max(this.minimumCapacity, this.used, this.generationPeak);
    let capacity = this.minimumCapacity;
    while (capacity < required) capacity *= 2;
    if (capacity < this.capacity) this.resize(capacity);
    this.generationPeak = 0;
  }

  alloc(): number {
    const slot = this.used++;
    this.generationPeak = Math.max(this.generationPeak, this.used);
    if (slot >= this.capacity) this.resize(Math.max(this.capacity * 2, slot + 1));
    for (const spec of this.specs) {
      const array = this.arrays.get(spec.name) as Float32Array;
      for (let i = 0; i < spec.itemSize; i++) array[slot * spec.itemSize + i] = spec.fill?.[i] ?? 0;
      this.markAttribute(spec.name, slot * spec.itemSize, spec.itemSize);
    }
    this.mesh.setMatrixAt(slot, ZERO);
    this.mesh.count = this.used;
    this.markMatrix(slot);
    return slot;
  }

  /** 释放并压实实例；返回补位实例原槽号，调用方必须更新其身份映射。释放末槽或无效槽不产生迁移。 */
  release(slot: number): number | undefined {
    if (!Number.isInteger(slot) || slot < 0 || slot >= this.used) return;
    const last = --this.used;
    if (slot !== last) {
      this.mesh.instanceMatrix.array.copyWithin(slot * 16, last * 16, last * 16 + 16);
      this.markMatrix(slot);
      for (const spec of this.specs) {
        const array = this.arrays.get(spec.name) as Float32Array;
        array.copyWithin(slot * spec.itemSize, last * spec.itemSize, (last + 1) * spec.itemSize);
        this.markAttribute(spec.name, slot * spec.itemSize, spec.itemSize);
      }
    }
    this.mesh.count = this.used;
    return slot !== last ? last : undefined;
  }

  setMatrix(slot: number, matrix: THREE.Matrix4): void {
    this.mesh.setMatrixAt(slot, matrix);
    this.markMatrix(slot);
  }

  set(name: string, slot: number, a: number, b = 0, c = 0, d = 0): void {
    const array = this.arrays.get(name);
    if (!array) return;
    const size = array.length / this.capacity;
    const offset = slot * size;
    array[offset] = a;
    if (size > 1) array[offset + 1] = b;
    if (size > 2) array[offset + 2] = c;
    if (size > 3) array[offset + 3] = d;
    this.markAttribute(name, offset, size);
  }

  /** 先在池的局部坐标系筛掉未命中的包围球，再用原始网格求交。平台偏移只写入临时矩阵。 */
  raycast(raycaster: THREE.Raycaster, stages: readonly THREE.Vector4[], hits: THREE.Intersection[]): void {
    if (!this.used || !this.mesh.visible || !this.mesh.layers.test(raycaster.layers)) return;
    const assignments = this.arrays.get('aStage');
    this.localRay.copy(raycaster.ray).applyMatrix4(this.matrix.copy(this.mesh.matrixWorld).invert());
    this.ensureBounds();
    for (let slot = 0; slot < this.used; slot++) {
      const stage = stages[assignments?.[slot] ?? 0];
      if (!this.localRay.intersectsSphere(this.slotSphere(slot, stage))) continue;
      this.mesh.getMatrixAt(slot, this.matrix);
      const m = this.matrix.elements;
      m[12] += stage.x; m[13] += stage.y; m[14] += stage.z;
      this.pickMesh.matrixWorld.multiplyMatrices(this.mesh.matrixWorld, this.matrix);
      const start = hits.length;
      this.pickMesh.raycast(raycaster, hits);
      for (let i = start; i < hits.length; i++) {
        hits[i].object = this.mesh;
        hits[i].instanceId = slot;
      }
    }
  }

  private ensureBounds(): void {
    if (this.bounds) return;
    this.bounds = new Float32Array(this.capacity * 4);
    for (let slot = 0; slot < this.used; slot++) this.updateBounds(slot);
  }

  private updateBounds(slot: number): void {
    this.mesh.getMatrixAt(slot, this.matrix);
    const sphere = this.sphere.copy(this.base.boundingSphere!).applyMatrix4(this.matrix);
    sphere.center.toArray(this.bounds!, slot * 4);
    this.bounds![slot * 4 + 3] = sphere.radius;
  }

  private slotSphere(slot: number, stage: THREE.Vector4): THREE.Sphere {
    const offset = slot * 4;
    const bounds = this.bounds!;
    this.sphere.center.set(bounds[offset] + stage.x, bounds[offset + 1] + stage.y, bounds[offset + 2] + stage.z);
    this.sphere.radius = bounds[offset + 3] + 0.001;
    return this.sphere;
  }

  /** 只裁剪真实模型。双向扫描仅交换跨越可见边界的实例，保持槽位、属性与建筑身份一致。 */
  cull(frustum: THREE.Frustum | null, stages: readonly THREE.Vector4[], owners: ({slot: number} | undefined)[]): void {
    const assignments = this.arrays.get('aStage');
    if (!frustum || !assignments || this.used < 32) {
      this.mesh.count = this.used;
      return;
    }
    this.ensureBounds();
    let end = this.used;
    for (let slot = 0; slot < end; slot++) {
      if (frustum.intersectsSphere(this.slotSphere(slot, stages[assignments[slot]]))) continue;
      do { end--; } while (end > slot && !frustum.intersectsSphere(this.slotSphere(end, stages[assignments[end]])));
      if (slot === end) break;
      const left = owners[slot]!, right = owners[end]!;
      owners[slot] = right; right.slot = slot;
      owners[end] = left; left.slot = end;
      this.mesh.getMatrixAt(slot, this.matrix);
      const matrices = this.mesh.instanceMatrix.array;
      matrices.copyWithin(slot * 16, end * 16, end * 16 + 16);
      this.mesh.setMatrixAt(end, this.matrix);
      this.markMatrix(slot);
      this.markMatrix(end);
      for (const spec of this.specs) {
        const data = this.arrays.get(spec.name)!;
        const a = slot * spec.itemSize, b = end * spec.itemSize;
        for (let i = 0; i < spec.itemSize; i++) {
          const value = data[a + i];
          data[a + i] = data[b + i];
          data[b + i] = value;
        }
        this.markAttribute(spec.name, a, spec.itemSize);
        this.markAttribute(spec.name, b, spec.itemSize);
      }
    }
    this.mesh.count = end;
  }

  /** 把本帧的修改提交到 GPU，保留暂时不可见的槽位以供下次移动视角使用。 */
  commit(): void {
    if (this.matrixDirty) {
      if (this.matrixUploads.flush(this.mesh.instanceMatrix, this.used * 16)) this.mesh.instanceMatrix.needsUpdate = true;
      this.matrixDirty = false;
    }
    for (const [name, range] of this.dirtyAttributes) {
      const attribute = this.mesh.geometry.getAttribute(name) as THREE.InstancedBufferAttribute | undefined;
      if (attribute) {
        if (range.flush(attribute, this.used * attribute.itemSize)) attribute.needsUpdate = true;
      } else range.clear();
    }
    this.dirtyAttributes.clear();
  }

  /** 合并本帧改动范围；只上传变更槽位，未渲染的范围由 three.js 在真正上传后清理。 */
  private markMatrix(slot: number): void {
    if (this.bounds) this.updateBounds(slot);
    this.matrixDirty = true;
    this.matrixUploads.mark(slot * 16, 16);
  }

  private markAttribute(name: string, offset: number, size: number): void {
    const active = this.dirtyAttributes.get(name);
    if (active) { active.mark(offset, size); return; }
    const range = this.attributeUploads.get(name);
    if (!range) return;
    range.mark(offset, size);
    this.dirtyAttributes.set(name, range);
  }

  dispose(): void {
    this.parent.remove(this.mesh);
    this.mesh.geometry.dispose();
    this.mesh.dispose();
  }

  /** 释放池自有的材质（共享材质由创建方负责，不要对其调用） */
  disposeMaterials(): void {
    const materials = Array.isArray(this.material) ? this.material : [this.material];
    for (const material of materials) material.dispose();
  }

  private createMesh(): THREE.InstancedMesh {
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute('position', this.base.getAttribute('position'));
    const index = this.base.getIndex();
    if (index) geometry.setIndex(index);
    const uv = this.base.getAttribute('uv');
    if (uv) geometry.setAttribute('uv', uv);
    // 多材质模型：沿用基础几何体的材质分组
    for (const group of this.base.groups) geometry.addGroup(group.start, group.count, group.materialIndex);
    if (!this.base.boundingSphere) this.base.computeBoundingSphere();
    if (!this.base.boundingBox) this.base.computeBoundingBox();
    geometry.boundingSphere = (this.base.boundingSphere as THREE.Sphere).clone();
    geometry.boundingBox = (this.base.boundingBox as THREE.Box3).clone();
    for (const spec of this.specs) {
      const attribute = new THREE.InstancedBufferAttribute(this.arrays.get(spec.name) as Float32Array, spec.itemSize);
      attribute.setUsage(THREE.DynamicDrawUsage);
      geometry.setAttribute(spec.name, attribute);
    }
    const mesh = new THREE.InstancedMesh(geometry, this.material, this.capacity);
    mesh.instanceMatrix.setUsage(THREE.DynamicDrawUsage);
    mesh.count = this.used;
    // 池内逐实例拾取与裁剪。整池球心仅用于绘制排序，避免动画每帧触发全池包围球重算。
    mesh.frustumCulled = false;
    mesh.boundingSphere = new THREE.Sphere(new THREE.Vector3(), Infinity);
    mesh.renderOrder = this.renderOrder;
    mesh.userData.poolKey = this.key;
    return mesh;
  }

  private resize(capacity: number): void {
    const oldMesh = this.mesh;
    this.capacity = capacity;
    this.bounds = undefined;
    for (const spec of this.specs) {
      const next = new Float32Array(capacity * spec.itemSize);
      next.set((this.arrays.get(spec.name) as Float32Array).subarray(0, next.length));
      this.arrays.set(spec.name, next);
    }
    this.mesh = this.createMesh();
    this.mesh.instanceMatrix.array.set(oldMesh.instanceMatrix.array.subarray(0, this.mesh.instanceMatrix.array.length));
    this.matrixDirty = false;
    this.matrixUploads.clear();
    for (const range of this.dirtyAttributes.values()) range.clear();
    this.dirtyAttributes.clear();
    this.parent.remove(oldMesh);
    oldMesh.geometry.dispose();
    oldMesh.dispose();
    this.parent.add(this.mesh);
    // 新GPU缓冲继承了整个活动前缀，必须全量标记，不能只用首尾两个稀疏块代表中间数据。
    if (this.used) {
      this.matrixDirty = true;
      this.matrixUploads.mark(0, this.used * 16);
    }
    for (const spec of this.specs) this.markAttribute(spec.name, 0, this.used * spec.itemSize);
  }
}
