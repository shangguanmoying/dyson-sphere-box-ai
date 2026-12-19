import sprites from './assets/sprites.json'

// 图集中的纹理已裁去透明边，但格坐标偏移仍以原模型的放置点为原点。
const frames: Readonly<Record<string, number[]>> = sprites
export function spriteFrame(key: string | null): readonly number[] | undefined {
  return key === null ? undefined : frames[key]
}

/** 把朝北贴图的四个角投影到地图。贴图 Y 向下，地图 Y 向上。 */
export function includeSpriteBounds(key: string | null, x: number, y: number, yaw: number, eastScale: number, include: (x: number, y: number) => void) {
  const frame = spriteFrame(key)
  if (!frame) return
  const [, , , , left, top, width, height] = frame
  const angle = yaw * Math.PI / 180, cos = Math.cos(angle), sin = Math.sin(angle)
  for (const dx of [left, left + width]) {
    for (const dy of [top, top + height]) include(x + eastScale*(dx*cos - dy*sin), y - dx*sin - dy*cos)
  }
}
