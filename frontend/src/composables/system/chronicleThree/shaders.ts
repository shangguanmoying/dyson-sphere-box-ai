// =============== 星纪 Three.js 透明前景光学着色器集合 ===============
// 说明：复用首页戴森球动画（packages/dyson-sphere/src/layers/orbits.ts & swarm.ts）同源光学衰减数学，
//       面向透明 WebGL 画布（alpha: true, premultipliedAlpha: true），让底层的全局 CosmicBackdrop 宇宙背景
//       完整无遮挡透出，同时确保所有 Windows GPU/WebView2 下预乘混合严格合法（rgb <= alpha），零黑边与色偏。
// 使用：由 useAboutChronicleThree.ts 构造 ShaderMaterial 时引用。
// 边界：不绘制独立背景星云或星点，完全复用主壳层全局宇宙背景；pow 底数严格 clamp >= 0。

const TRANSPARENT_PREMULT_OUTPUT = /* glsl */ `
  gl_FragColor = vec4(clamp(col, 0.0, 1.0), 1.0);
  #include <colorspace_fragment>
  float aOut = clamp(alpha, 0.0, 1.0);
  gl_FragColor = vec4(gl_FragColor.rgb * aOut, aOut);
`

// 通用物理光学丝带着色器（主干核心、3D 双螺旋副轨、开发者分支曲线、悬停活跃脉冲共用）
// aParams = vec4(side[-1..1], distPx, depth[-1..1], alphaMul)
// aStyle  = vec4(speedPx, spacingPx, fadeOut01, kindFlag: 0=实线能量带, 1=静默虚线, 2=强脉冲流)
export const CHRONICLE_RIBBON_VERT = /* glsl */ `
attribute vec4 aParams;
attribute vec4 aStyle;
attribute vec3 aColor;
attribute vec3 aHot;
varying vec4 vParams;
varying vec4 vStyle;
varying vec3 vColor;
varying vec3 vHot;
void main() {
  vParams = aParams;
  vStyle = aStyle;
  vColor = aColor;
  vHot = aHot;
  gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
}
`

export const CHRONICLE_RIBBON_FRAG = /* glsl */ `
uniform float uTime;
uniform float uOver;
uniform float uMotion;
varying vec4 vParams;
varying vec4 vStyle;
varying vec3 vColor;
varying vec3 vHot;
void main() {
  float x = abs(vParams.x);
  float dist = vParams.y;
  float depth = vParams.z;
  float alphaMul = vParams.w;

  float speed = vStyle.x;
  float spacing = max(vStyle.y, 1.0);
  float endFade = clamp(vStyle.z, 0.0, 1.0);
  float kind = vStyle.w;

  // 真实高斯芯线 + 克制指数大气散射（源自 packages/dyson-sphere/src/layers/orbits.ts）
  float coreTight = mix(24.0, 18.0, step(1.5, kind));
  float profile = exp(-x * x * coreTight);
  float glow = exp(-x * 3.2) * mix(0.24, 0.1, uOver);

  // 3D 前后景深压暗：螺旋绕到主轴背面（depth < 0）自然变柔，绕到正面（depth > 0）通透提亮
  float depthShade = mix(0.38, 1.04, smoothstep(-1.0, 1.0, depth));

  // 克制的指数拖尾能量簇
  float phaseDist = dist - uTime * speed * uMotion;
  float d = mod(phaseDist, spacing);
  float decayLen = spacing * 0.22;
  float trail = 0.42 * exp(-d / max(decayLen, 1.0)) * uMotion;
  float headDist = min(d, spacing - d);
  float head = exp(-headDist / max(spacing * 0.022, 1.0)) * uMotion;

  float shimmer = 0.88 + 0.12 * sin(dist * 0.022 - uTime * 0.7 * uMotion);

  float alpha = 0.0;
  vec3 col = vColor;

  if (kind > 0.5 && kind < 1.5) {
    // 长间隔静默虚线（柔和呼吸点阵）
    float dashPhase = fract((dist - uTime * 14.0 * uMotion) / 14.0);
    float dashMask = smoothstep(0.08, 0.22, dashPhase) * (1.0 - smoothstep(0.58, 0.72, dashPhase));
    alpha = (profile * 0.78 + glow * 0.24) * dashMask * depthShade * endFade * alphaMul;
    col = mix(vColor, vHot, 0.2 * shimmer);
  } else if (kind >= 1.5) {
    // 悬停/聚焦高亮能量脉冲流
    float pulseTrail = 0.65 * exp(-d / max(spacing * 0.28, 1.0));
    float pulseHead = exp(-headDist / max(spacing * 0.032, 1.0));
    alpha = (profile * (0.34 + pulseTrail * 0.92 + pulseHead * 0.68) + glow * (0.18 + pulseTrail * 0.48)) * endFade * alphaMul;
    col = mix(vColor, vHot, clamp(0.4 + pulseTrail * 0.38 + pulseHead * 0.45, 0.0, 1.0));
  } else {
    // 主干核心、3D 双螺旋副轨与开发者分支轨道
    float baseIntensity = 0.64 * shimmer + trail * 0.56 + head * 0.46;
    alpha = (profile * baseIntensity + glow * (0.14 + trail * 0.36 + head * 0.18)) * depthShade * endFade * alphaMul;
    float heat = clamp(trail * 0.42 + head * 0.68 + max(depth, 0.0) * 0.14, 0.0, 1.0);
    col = mix(vColor, vHot, heat);
  }

  ${TRANSPARENT_PREMULT_OUTPUT}
}
`

// 全 GPU 太阳帆主干星尘粒子流（仿 packages/dyson-sphere/src/layers/swarm.ts）
export const CHRONICLE_SWARM_VERT = /* glsl */ `
attribute vec4 aSeed; // x: normX[0..1], y: speed, z: amp, w: seed
uniform float uTime;
uniform float uMotion;
uniform float uPanX;
uniform float uScale;
uniform float uPixelRatio;
uniform float uMainY;
uniform float uVisStart;
uniform float uVisSpan;
uniform float uSolidEnd;
uniform float uFutureEnd;
uniform float uXStart;
uniform vec4 uGap0;
uniform vec4 uGap1;
varying float vAlpha;
varying float vGlint;
varying float vDepth;
void main() {
  float span = max(uVisSpan, 240.0);
  float drift = uTime * aSeed.y * sqrt(clamp(uScale, 0.5, 2.0)) * uMotion;
  float px = uVisStart + mod(aSeed.x * span + drift + uPanX * 0.72, span);

  if (px < uXStart || px > uFutureEnd) {
    gl_Position = vec4(2.0, 2.0, 2.0, 1.0);
    gl_PointSize = 0.0;
    return;
  }

  float gapDim = 1.0;
  if (uGap0.z > 0.5 && px > uGap0.x && px < uGap0.y) gapDim = 0.26;
  if (uGap1.z > 0.5 && px > uGap1.x && px < uGap1.y) gapDim = 0.26;

  float startFade = smoothstep(uXStart, uXStart + 32.0, px);
  float futureFade = px > uSolidEnd
    ? clamp(1.0 - (px - uSolidEnd) / max(uFutureEnd - uSolidEnd, 1.0), 0.0, 1.0)
    : 1.0;

  // 3D 螺旋包络：粒子在 (y, z) 平面环绕主干道缓缓前行
  float theta = px * (0.018 + aSeed.w * 0.014) + aSeed.w * 6.2831 - uTime * 0.35 * uMotion;
  float r = aSeed.z * mix(1.0, 1.35, 1.0 - gapDim);
  float py = uMainY + sin(theta) * r;
  float pz = cos(theta) * r;

  vDepth = clamp(pz / max(r, 0.001), -1.0, 1.0);
  float sWave = max(sin(uTime * (0.45 + aSeed.w * 0.9) * uMotion + aSeed.w * 173.0), 0.0);
  vGlint = pow(sWave, 72.0) * uMotion;

  float frontBoost = mix(0.46, 1.0, smoothstep(-0.85, 0.85, vDepth));
  vAlpha = startFade * futureFade * gapDim * frontBoost;

  gl_Position = projectionMatrix * modelViewMatrix * vec4(px, py, pz, 1.0);
  float baseSize = 1.45 + 2.15 * fract(aSeed.w * 7.31) * fract(aSeed.w * 3.17);
  gl_PointSize = max(baseSize * (1.0 + vGlint * 0.95) * uPixelRatio, 1.0);
}
`

export const CHRONICLE_SWARM_FRAG = /* glsl */ `
uniform vec3 uColor;
uniform vec3 uHot;
uniform float uAlpha;
uniform float uOver;
varying float vAlpha;
varying float vGlint;
varying float vDepth;
void main() {
  float r = length(gl_PointCoord - 0.5) * 2.0;
  if (r > 1.0) discard;
  float a = exp(-r * r * 6.0);
  float heat = clamp(vGlint * 0.85 + max(vDepth, 0.0) * 0.22, 0.0, 1.0);
  vec3 col = mix(uColor, uHot, heat);
  float alpha = a * (0.58 + heat * 0.86) * vAlpha * uAlpha;
  ${TRANSPARENT_PREMULT_OUTPUT}
}
`

// MAIN 发版里程碑微星晕（收敛克制，仅作针尖级衬托）
export const CHRONICLE_BEACON_VERT = /* glsl */ `
attribute vec3 aColor;
attribute float aSize;
attribute float aPhase;
uniform float uPixelRatio;
uniform float uTime;
uniform float uMotion;
varying vec3 vColor;
varying float vPulse;
void main() {
  vColor = aColor;
  vPulse = 0.9 + 0.1 * sin(uTime * 1.1 * uMotion + aPhase);
  gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
  gl_PointSize = aSize * uPixelRatio;
}
`

export const CHRONICLE_BEACON_FRAG = /* glsl */ `
uniform float uOver;
varying vec3 vColor;
varying float vPulse;
void main() {
  vec2 uv = (gl_PointCoord - 0.5) * 2.0;
  float r = length(uv);
  if (r > 1.0) discard;
  float core = exp(-r * r * 14.0) * 0.52;
  float corona = exp(-r * 4.0) * 0.22;
  float streak = exp(-abs(uv.y) * 20.0) * exp(-abs(uv.x) * 2.8) * 0.28;
  float alpha = (core + corona + streak) * vPulse * mix(0.54, 0.18, uOver);
  vec3 col = vColor;
  ${TRANSPARENT_PREMULT_OUTPUT}
}
`
