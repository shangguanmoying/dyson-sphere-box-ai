import type {BlueprintBuilding} from '../../dsp-blueprint-editor/dsp-blueprint-editor.esm'
import vanilla from './data/vanilla.json'

const models: Readonly<Record<number, {items: number[]; polygons: number[][]}>> = vanilla.models
const nominalGrid = 200.2 * Math.fround(2 * Math.fround(Math.PI) / 1000)

export function eastGridScale(y: number, segments: number, latitude: number | undefined) {
  if (latitude === undefined || segments <= 0) return 1
  const meters = 200.2 * Math.cos((latitude + y * .36) * Math.PI / 180) * 2 * Math.PI / (5 * segments)
  return meters > 1e-4 ? nominalGrid / meters : 1
}

/**
 * 将蓝图根局部网格坐标 (x, y) 映射到东西/南北等距的真实地表平面坐标（单位：标称格距）。
 * 说明：高纬区每根网格经向跨度随 cos(lat) 收窄，按 1 / eastGridScale(y) 收敛经向坐标后，
 *       所有建筑模型、物流塔圆环与产物图标均保持 1:1 无挤压比例，且带路与分拣器精确贴合接口。
 */
export function toPhysicalPoint(
  x: number,
  y: number,
  projection: {readonly originLatitude: number; readonly segments: number; readonly centerX: number} | undefined,
): {x: number; y: number} {
  if (!projection || projection.segments <= 0) return {x, y}
  const scale = eastGridScale(y, projection.segments, projection.originLatitude)
  return {x: projection.centerX + (x - projection.centerX) / scale, y}
}

/** 按实际位置和 yaw 投影原型建造盒；默认取建筑原点，也可取带路或分拣器的另一端。 */
export function projectFootprint(b: BlueprintBuilding, eastScale: number, point = b.localOffset[0], degrees = b.yaw[0]) {
  const model = models[b.modelIndex]
  if (!model?.items.includes(b.itemId)) return []
  const yaw = degrees * Math.PI / 180, cos = Math.cos(yaw), sin = Math.sin(yaw)
  return model.polygons.map(outline => {
    const result: number[] = []
    for (let i = 0; i < outline.length; i += 2) {
      const x = outline[i], y = outline[i+1]
      result.push(point.x + eastScale*(cos*x + sin*y)/nominalGrid, point.y + (cos*y - sin*x)/nominalGrid)
    }
    return result
  })
}

/** 取两端建造盒投影的凸包，估算直线带段或伸缩臂在地表的连续投影。 */
export function sweptPolygon(first: readonly number[], last: readonly number[]): number[] {
  type Point = {x: number; y: number}
  const points: Point[] = []
  for (const shape of [first, last]) {
    for (let i = 0; i < shape.length; i += 2) points.push({x: shape[i], y: shape[i+1]})
  }
  points.sort((a,b) => a.x-b.x || a.y-b.y)
  function half(ordered: Point[]) {
    const chain: Point[] = []
    for (const p of ordered) {
      while (chain.length >= 2) {
        const a = chain[chain.length-2], b = chain[chain.length-1]
        if ((b.x-a.x)*(p.y-a.y) - (b.y-a.y)*(p.x-a.x) > 1e-10) break
        chain.pop()
      }
      chain.push(p)
    }
    chain.pop()
    return chain
  }
  return [...half(points), ...half(points.reverse())].flatMap(p => [p.x,p.y])
}
