import * as THREE from 'three';
import { PREMULT_OUTPUT } from '../internal/shaders';
import { hemiMaterials, hemiPair, RENDER_ORDER } from '../internal/utils';

export const MAX_ORBIT_LAYERS = 12;
export const CLUMPS = 9;
const SEGMENTS = 320;
const TAU = Math.PI * 2;

// 半球各提交一次。实例只存轨道常量，CPU 每帧只传两种时钟。
const ORBIT_VERT = /* glsl */ `
attribute vec4 aOrbit;
attribute float aSide;
uniform mat3 uPlanes[${MAX_ORBIT_LAYERS}];
uniform float uOrbitTime;
uniform float uPixel;
varying float vAngle;
varying float vDistance;
varying float vSide;
varying vec3 vWorld;
void main() {
  mat3 plane = mat3(modelMatrix) * uPlanes[int(aOrbit.w)];
  vec3 radial = vec3(position.x, 0.0, position.y);
  vec3 wp = plane * radial * aOrbit.x + modelMatrix[3].xyz;
  vec3 tangent = plane * vec3(-position.y, 0.0, position.x);
  vec3 view = cameraPosition - wp;
  wp += normalize(cross(tangent, view)) * aSide * 2.2 * uPixel * length(view);
  vWorld = wp;
  vAngle = position.z;
  vDistance = aOrbit.y + uOrbitTime * aOrbit.z - vAngle;
  vSide = aSide;
  gl_Position = projectionMatrix * viewMatrix * vec4(wp, 1.0);
}`;

const ORBIT_FRAG = /* glsl */ `
uniform vec3 uColor;
uniform vec3 uHot;
uniform float uAlpha;
uniform float uOver;
uniform float uTime;
uniform float uHemi;
varying float vAngle;
varying float vDistance;
varying float vSide;
varying vec3 vWorld;
void main() {
  if (dot(vWorld, cameraPosition) * uHemi < 0.0) discard;
  const float spacing = 6.2831853 / ${CLUMPS.toFixed(1)};
  // 簇头等距，最近前方簇头提供最强拖尾，最近的任一簇头提供最亮核心。
  float d = mod(vDistance, spacing);
  float trail = 0.55 * exp(-d / 0.45);
  float head = exp(-min(d, spacing - d) * 60.0);
  float x = abs(vSide);
  float profile = exp(-x * x * 22.0);
  float glow = exp(-x * 2.6) * 0.3;
  float shimmer = 0.75 + 0.25 * sin(vAngle * 3.0 - uTime * 0.35);
  float back = uHemi > 0.0 ? 1.0 : 0.5;
  float alpha = (profile * (0.1 * shimmer + trail * 1.1 + head * 0.8) + glow * (trail * 0.7 + 0.03)) * back * uAlpha;
  vec3 col = mix(uColor, uHot, clamp(trail * 0.6 + head, 0.0, 1.0));
  ${PREMULT_OUTPUT}
}`;

/** 共享圆周网格与材质，轨道层数变化时仅更新实例缓冲。 */
export class OrbitRibbons {
  private readonly geometry = new THREE.InstancedBufferGeometry();
  private readonly orbits = new THREE.InstancedBufferAttribute(new Float32Array(MAX_ORBIT_LAYERS * 4), 4);
  private readonly uniforms;
  private readonly materials;
  readonly meshes;

  constructor(planes: THREE.Matrix3[]) {
    const points = [], sides = [], indices = [];
    for (let i = 0; i <= SEGMENTS; i++) {
      const a = i * TAU / SEGMENTS;
      const x = Math.cos(a), z = Math.sin(a);
      points.push(x, z, a, x, z, a);
      sides.push(-1, 1);
      const k = i * 2;
      if (i < SEGMENTS) indices.push(k, k + 1, k + 2, k + 1, k + 3, k + 2);
    }
    this.geometry.setAttribute('position', new THREE.Float32BufferAttribute(points, 3));
    this.geometry.setAttribute('aSide', new THREE.Float32BufferAttribute(sides, 1));
    this.geometry.setAttribute('aOrbit', this.orbits);
    this.geometry.setIndex(indices);
    this.geometry.instanceCount = 0;
    this.uniforms = {
      uPlanes: { value: planes }, uOrbitTime: { value: 0 }, uTime: { value: 0 }, uPixel: { value: 0.002 },
      uColor: { value: new THREE.Color() }, uHot: { value: new THREE.Color() }, uAlpha: { value: 1 }, uOver: { value: 0 },
    };
    this.materials = hemiMaterials(this.uniforms, ORBIT_VERT, ORBIT_FRAG, { side: THREE.DoubleSide, forceSinglePass: true });
    this.meshes = hemiPair(m => new THREE.Mesh(this.geometry, m), this.materials, RENDER_ORDER.swarmOrbitNear, RENDER_ORDER.swarmOrbitFar);
  }

  configure(layers: number, radii: readonly number[], phases: readonly number[]): void {
    for (let i = 0; i < layers; i++) {
      this.orbits.setXYZW(i, radii[i], phases[i], 0.55 * Math.pow(radii[i] / 2.6, -1.5), i);
    }
    this.orbits.needsUpdate = true;
    this.geometry.instanceCount = layers;
  }

  setStyle(color: THREE.Color, hot: THREE.Color, alpha: number, over: number): void {
    this.uniforms.uColor.value.copy(color);
    this.uniforms.uHot.value.copy(hot);
    this.uniforms.uAlpha.value = alpha;
    this.uniforms.uOver.value = over;
  }

  setPixel(pixel: number): void { this.uniforms.uPixel.value = pixel; }

  update(time: number, orbitTime: number): void {
    this.uniforms.uTime.value = time;
    this.uniforms.uOrbitTime.value = orbitTime;
  }

  dispose(): void {
    this.geometry.dispose();
    this.materials.forEach(m => m.dispose());
  }
}
