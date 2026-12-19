// =============== 蓝图预览输入适配 ===============
// 说明：当前随包预览库的控制器映射为左键旋转，这里改为左键拖动平移、右键拖动旋转，并保留滚轮缩放；同时区分拖动和建筑单击。
//       键盘补充 WASD 上下左右平移、Q/E 左右旋转：按住期间按帧连续作用，松手即停。
// 边界：仅适配已固定版本的 controls 映射，不改第三方包、相机或蓝图；实例释放前移除监听并恢复原设置。
//       向量复用预览库相机和目标点的 Three.js 实例方法，保持与预览库的版本一致。
interface PreviewVector {
  clone(): PreviewVector
  set(x: number, y: number, z: number): PreviewVector
  setFromMatrixColumn(matrix: unknown, index: number): PreviewVector
  copy(vector: PreviewVector): PreviewVector
  add(vector: PreviewVector): PreviewVector
  sub(vector: PreviewVector): PreviewVector
  multiplyScalar(scalar: number): PreviewVector
  length(): number
  x: number
  y: number
  z: number
}

interface PreviewCamera {
  /** 透视相机垂直视场角（度），平移换算需要；正交相机不存在该字段时键盘平移不生效 */
  fov: number
  matrix: unknown
  position: PreviewVector
}

interface PreviewControls {
  mouseButtons: {LEFT: number; MIDDLE: number; RIGHT: number}
  touches: {ONE: number}
  /** 被控相机与旋转目标点，键盘平移/旋转直接写这两个对象再调 update() */
  object: PreviewCamera
  target: PreviewVector
  update(): void
}

const MOUSE_BUTTON = {LEFT: 0, RIGHT: 2} as const
// 控制器沿用 Three.js 的动作编号：ROTATE = 0、DOLLY = 1、PAN = 2。
const CONTROL_ACTION = {ROTATE: 0, PAN: 2} as const

// =============== 键盘控制参数 ===============
// 说明：平移沿用 OrbitControls 的视口换算（每帧移动 PAN_PIXELS_PER_FRAME 个屏幕像素对应的世界距离），
//       距离目标越远移动越快；旋转为固定角速度，两者都按帧推进、与键盘重复事件无关。
const PAN_PIXELS_PER_FRAME = 10
const ROTATE_RADIANS_PER_FRAME = Math.PI / 180 * 1.5
const PREVIEW_KEYS = new Set(['KeyW', 'KeyA', 'KeyS', 'KeyD', 'KeyQ', 'KeyE'])

// 宿主页的弹窗可能已打开、尚未转移焦点；遮罩或模态元素可见时暂停背景相机。
const hasOpenModal = (): boolean => Array.from(document.querySelectorAll<HTMLElement>(
  ':modal, [aria-modal="true"], .n-modal-mask',
)).some(element => element.getClientRects().length > 0 && window.getComputedStyle(element).visibility === 'visible')

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null

// 使用运行时校验隔离预览库未在 README 中公开的映射字段；升级库时不把不兼容状态静默报告为可交互。
// 当前构建的公开类是包装层，controls 挂在内核实例（viewer.core）上；包装层与内核直挂两种形态都接受。
const resolveControls = (viewer: unknown): PreviewControls => {
  const host = isRecord(viewer) ? viewer : null
  const core = isRecord(host?.core) ? host.core : null
  const controls = host?.controls ?? core?.controls ?? null
  const camera = isRecord(controls) && isRecord(controls.object) ? controls.object : null
  if (!isRecord(controls) || !isRecord(controls.mouseButtons) || !isRecord(controls.touches)
    || typeof controls.mouseButtons.LEFT !== 'number' || typeof controls.mouseButtons.RIGHT !== 'number'
    || typeof controls.touches.ONE !== 'number'
    // 键盘控制额外依赖相机（position / fov / matrix）、目标点与 update；缺失时同样按不兼容处理
    || !camera || typeof camera.fov !== 'number' || !isRecord(camera.position)
    || !isRecord(controls.target) || typeof controls.update !== 'function') {
    throw new Error('当前蓝图预览库不支持自定义拖动与键盘操作，请检查预览库版本。')
  }
  return controls as unknown as PreviewControls
}

export const enableBlueprintPreviewInteraction = (viewer: unknown, canvas: HTMLCanvasElement): (() => void) => {
  const controls = resolveControls(viewer)
  const previousLeft = controls.mouseButtons.LEFT
  const previousRight = controls.mouseButtons.RIGHT
  const previousTouch = controls.touches.ONE
  const previousTouchAction = canvas.style.touchAction
  const previousTabIndex = canvas.getAttribute('tabindex')
  // 左键拖动平移、右键拖动旋转；单指拖动与左键保持一致，双指缩放旋转沿用控制器默认值。
  controls.mouseButtons.LEFT = CONTROL_ACTION.PAN
  controls.mouseButtons.RIGHT = CONTROL_ACTION.ROTATE
  controls.touches.ONE = CONTROL_ACTION.PAN
  canvas.style.touchAction = 'none'
  canvas.tabIndex = 0

  // =============== 键盘平移 / 旋转 ===============
  // 说明：W/S 沿镜头上/下、A/D 沿镜头左/右平移，Q/E 绕目标点左/右旋转；按住期间由 rAF 逐帧推进，松手即停。
  // 边界：仅可见画布接收无修饰键的操作，输入控件保留原有按键行为；窗口失焦时清空按键。
  const pressedKeys = new Set<string>()
  let keyboardFrame = 0
  const ownsKeyboard = (): boolean => document.activeElement === canvas && canvas.clientHeight > 0
    && window.getComputedStyle(canvas).visibility === 'visible' && !hasOpenModal()

  // 平移：取相机矩阵第 0/1 列作为镜头右/上方向，相机与目标点同步位移，保持轨道距离与朝向不变
  const panCamera = (horizontal: number, vertical: number): void => {
    const camera = controls.object
    const target = controls.target
    if (canvas.clientHeight <= 0) return
    const targetDistance = camera.position.clone().sub(target).length()
    if (targetDistance === 0) return
    const unit = 2 * targetDistance * Math.tan((camera.fov / 2) * Math.PI / 180) / canvas.clientHeight * PAN_PIXELS_PER_FRAME
    const right = camera.position.clone().setFromMatrixColumn(camera.matrix, 0)
    const up = camera.position.clone().setFromMatrixColumn(camera.matrix, 1)
    const delta = right.multiplyScalar(horizontal * unit).add(up.multiplyScalar(vertical * unit))
    camera.position.add(delta)
    target.add(delta)
  }

  // 旋转：绕目标点竖直轴改方位角，半径与俯仰角不变；方向与 OrbitControls rotateLeft 一致（Q 左转 = 方位角减小）
  const rotateCamera = (direction: number): void => {
    const camera = controls.object
    const target = controls.target
    const offset = camera.position.clone().sub(target)
    const radius = offset.length()
    if (radius === 0) return
    const phi = Math.acos(Math.min(1, Math.max(-1, offset.y / radius)))
    const theta = Math.atan2(offset.x, offset.z) + direction * ROTATE_RADIANS_PER_FRAME
    offset.set(
      radius * Math.sin(phi) * Math.sin(theta),
      radius * Math.cos(phi),
      radius * Math.sin(phi) * Math.cos(theta),
    )
    camera.position.copy(target).add(offset)
  }

  const tickKeyboard = (): void => {
    keyboardFrame = 0
    if (!ownsKeyboard()) pressedKeys.clear()
    if (pressedKeys.size === 0) return
    const horizontal = (pressedKeys.has('KeyD') ? 1 : 0) - (pressedKeys.has('KeyA') ? 1 : 0)
    const vertical = (pressedKeys.has('KeyW') ? 1 : 0) - (pressedKeys.has('KeyS') ? 1 : 0)
    const rotation = (pressedKeys.has('KeyE') ? 1 : 0) - (pressedKeys.has('KeyQ') ? 1 : 0)
    if (horizontal !== 0 || vertical !== 0) panCamera(horizontal, vertical)
    if (rotation !== 0) rotateCamera(rotation)
    if (horizontal !== 0 || vertical !== 0 || rotation !== 0) controls.update()
    keyboardFrame = requestAnimationFrame(tickKeyboard)
  }

  const onKeyDown = (event: KeyboardEvent): void => {
    if (event.defaultPrevented || event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) {
      clearKeyboard()
      return
    }
    if (event.target !== canvas || !PREVIEW_KEYS.has(event.code) || !ownsKeyboard()) return
    event.preventDefault()
    pressedKeys.add(event.code)
    if (!keyboardFrame) keyboardFrame = requestAnimationFrame(tickKeyboard)
  }
  const onKeyUp = (event: KeyboardEvent): void => {
    pressedKeys.delete(event.code)
  }
  const clearKeyboard = (): void => {
    pressedKeys.clear()
    if (keyboardFrame) cancelAnimationFrame(keyboardFrame)
    keyboardFrame = 0
  }
  canvas.addEventListener('keydown', onKeyDown)
  canvas.addEventListener('keyup', onKeyUp)
  canvas.addEventListener('blur', clearKeyboard)
  window.addEventListener('blur', clearKeyboard)

  let pointer: {id: number; x: number; y: number; moved: boolean} | null = null
  let suppressClick = false
  const onPointerDown = (event: PointerEvent): void => {
    suppressClick = false
    if (event.button === MOUSE_BUTTON.LEFT || event.button === MOUSE_BUTTON.RIGHT) canvas.focus({preventScroll: true})
    if (event.button !== MOUSE_BUTTON.LEFT) return
    pointer = {id: event.pointerId, x: event.clientX, y: event.clientY, moved: false}
  }
  const onPointerMove = (event: PointerEvent): void => {
    if (pointer?.id !== event.pointerId) return
    if (Math.hypot(event.clientX - pointer.x, event.clientY - pointer.y) > 5) pointer.moved = true
  }
  const onPointerUp = (event: PointerEvent): void => {
    if (pointer?.id !== event.pointerId) return
    onPointerMove(event)
    suppressClick = pointer.moved
    pointer = null
  }
  const onPointerCancel = (): void => { pointer = null; suppressClick = false }
  const onClick = (event: MouseEvent): void => {
    if (!suppressClick) return
    suppressClick = false
    event.preventDefault()
    event.stopImmediatePropagation()
  }
  canvas.addEventListener('pointerdown', onPointerDown, true)
  canvas.addEventListener('pointermove', onPointerMove, true)
  canvas.addEventListener('pointerup', onPointerUp, true)
  canvas.addEventListener('pointercancel', onPointerCancel, true)
  canvas.addEventListener('click', onClick, true)

  return () => {
    canvas.removeEventListener('pointerdown', onPointerDown, true)
    canvas.removeEventListener('pointermove', onPointerMove, true)
    canvas.removeEventListener('pointerup', onPointerUp, true)
    canvas.removeEventListener('pointercancel', onPointerCancel, true)
    canvas.removeEventListener('click', onClick, true)
    canvas.removeEventListener('keydown', onKeyDown)
    canvas.removeEventListener('keyup', onKeyUp)
    canvas.removeEventListener('blur', clearKeyboard)
    window.removeEventListener('blur', clearKeyboard)
    clearKeyboard()
    controls.mouseButtons.LEFT = previousLeft
    controls.mouseButtons.RIGHT = previousRight
    controls.touches.ONE = previousTouch
    canvas.style.touchAction = previousTouchAction
    if (previousTabIndex === null) canvas.removeAttribute('tabindex')
    else canvas.setAttribute('tabindex', previousTabIndex)
  }
}
