import { MeshoptSimplifier } from 'three/examples/jsm/libs/meshopt_simplifier.module.js';
import type { DetailRequest, DetailResult } from './model-detail';

/** 按材质单独减面，UV 参与误差计算。保留小部件，简化失败或收益过小时沿用原始索引。 */
async function simplify({id, indices, positions, uv, groups}: DetailRequest): Promise<DetailResult> {
  await MeshoptSimplifier.ready;
  const output = new (indices instanceof Uint16Array ? Uint16Array : Uint32Array)(indices.length * 2);
  output.set(indices);
  let offset = indices.length;
  const distant = groups.map(group => {
    const source = indices.subarray(group.start, group.start + group.count);
    // 限定相对误差，最多尝试将每组面数降到四分之一。小分组复用原绘制区间。
    if (source.length < 1200) return group;
    const [reduced] = MeshoptSimplifier.simplifyWithAttributes(
      source, positions, 3, uv, 2, [0.1, 0.1], null, 3 * Math.floor(source.length / 12), 0.025, ['Permissive'],
    );
    if (!reduced.length || reduced.length >= source.length) return group;
    const start = offset;
    output.set(reduced, offset);
    offset += reduced.length;
    return { ...group, start, count: reduced.length };
  });
  const count = distant.reduce((total, group) => total + group.count, 0);
  if (count >= indices.length * 0.85) return {id};
  return {id, indices: output.slice(0, offset), groups: distant};
}

self.onmessage = async ({data}: MessageEvent<DetailRequest>) => {
  try {
    self.postMessage(await simplify(data));
  } catch {
    self.postMessage({id: data.id});
  }
};
