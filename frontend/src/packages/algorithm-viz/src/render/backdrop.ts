import * as THREE from 'three';
import { NEBULA_FRAGMENT, SKY_FRAGMENT, SKY_VERTEX } from './shaders';

/**
 * 背景：全屏天空渐变、星云、恒星与行星。
 * 天空在不透明物体之后做深度测试。低频星云单独缓存，星点、日晕、行星轮廓仍逐像素绘制。
 */

export class BackdropLayer {
  readonly group = new THREE.Group();
  private readonly skyGeometry: THREE.BufferGeometry;
  private readonly skyMaterial: THREE.ShaderMaterial;
  private readonly noise = new THREE.WebGLRenderTarget(1, 1, { depthBuffer: false });
  private readonly span = { value: 0 };
  private readonly origin = { value: 0 };
  private readonly drift = { value: 0 };
  private readonly bake: THREE.Mesh<THREE.BufferGeometry, THREE.ShaderMaterial>;

  constructor(uniforms: Record<string, THREE.IUniform>) {
    // 覆盖整个裁剪空间的单个三角形
    this.skyGeometry = new THREE.BufferGeometry();
    this.skyGeometry.setAttribute('position', new THREE.Float32BufferAttribute([-1, -1, 0, 3, -1, 0, -1, 3, 0], 3));
    this.bake = new THREE.Mesh(this.skyGeometry, new THREE.ShaderMaterial({
      vertexShader: SKY_VERTEX, fragmentShader: NEBULA_FRAGMENT,
      uniforms: { uSpan: this.span, uOrigin: this.origin },
      depthTest: false, depthWrite: false,
    }));
    this.bake.frustumCulled = false;
    this.skyMaterial = new THREE.ShaderMaterial({
      vertexShader: SKY_VERTEX,
      fragmentShader: SKY_FRAGMENT,
      uniforms: {
        uSkyTop: uniforms.uSkyTop,
        uSkyBottom: uniforms.uSkyBottom,
        uNebulaA: uniforms.uNebulaA,
        uNebulaB: uniforms.uNebulaB,
        uNebula: { value: this.noise.texture },
        uSpan: this.span,
        uDrift: this.drift,
        uStar: uniforms.uStar,
        uPlanet: uniforms.uPlanet,
        uAtmosphere: uniforms.uAtmosphere,
        uAspect: uniforms.uAspect,
        uTime: uniforms.uTime,
        uParams: uniforms.uParams,
      },
      depthWrite: false,
    });
    const sky = new THREE.Mesh(this.skyGeometry, this.skyMaterial);
    sky.frustumCulled = false;
    this.group.renderOrder = 1000;
    this.group.add(sky);
  }

  /** 在画面右方预留漂移空间，仅在缓存耗尽、视口变宽或显卡上下文恢复后重新计算。 */
  prepare(renderer: THREE.WebGLRenderer, camera: THREE.Camera, aspect: number, time: number): void {
    const offset = time * 0.004 / 2.1;
    if (aspect + offset - this.origin.value > this.span.value) {
      this.origin.value = Math.floor(offset * 2) / 2;
      this.span.value = Math.ceil(aspect) + 1;
      this.noise.setSize(Math.min(2048, this.span.value * 256), 256);
      renderer.setRenderTarget(this.noise);
      renderer.render(this.bake, camera);
      renderer.setRenderTarget(null);
    }
    this.drift.value = offset - this.origin.value;
  }

  invalidate(): void { this.span.value = 0; }

  dispose(): void {
    this.noise.dispose();
    this.bake.material.dispose();
    this.skyGeometry.dispose();
    this.skyMaterial.dispose();
  }
}
