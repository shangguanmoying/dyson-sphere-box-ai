import * as THREE from 'three';
import { UnrealBloomPass } from 'three/examples/jsm/postprocessing/UnrealBloomPass.js';
import { OutputPass } from 'three/examples/jsm/postprocessing/OutputPass.js';
import type { Palette } from '../internal/palette';

/**
 * 场景、原位泛光和屏幕输出只需要一个 HDR 场景目标。模板与深度供场景内遮挡使用，
 * 后续 pass 只采样颜色；在 D3D 上逐帧解析多采样模板会阻塞整条渲染管线。
 */
export class PostProcess {
  private readonly target = new THREE.WebGLRenderTarget(1, 1, {
    type: THREE.HalfFloatType, stencilBuffer: true, resolveDepthBuffer: false, resolveStencilBuffer: false,
  });
  private readonly bloomPass: UnrealBloomPass;
  private readonly outputPass: OutputPass;

  private userStrength = 1;
  private userThreshold = 0.1;
  private paletteScale = 1;
  private paletteThreshold = 0.1;
  private over = 0;
  private viewScale = 1;
  private blueprintMode = false;

  constructor(private readonly renderer: THREE.WebGLRenderer, private readonly scene: THREE.Scene, private readonly camera: THREE.Camera) {
    this.bloomPass = new UnrealBloomPass(new THREE.Vector2(256, 256), 0.7, 0.45, 0.6);
    this.outputPass = new OutputPass();
    this.outputPass.renderToScreen = true;
  }

  setSize(width: number, height: number, pixelRatio: number): void {
    const w = Math.max(1, Math.floor(width * pixelRatio)), h = Math.max(1, Math.floor(height * pixelRatio));
    if (w === this.target.width && h === this.target.height) return;
    this.target.setSize(w, h);
    this.bloomPass.setSize(w, h);
  }

  setEnabled(enabled: boolean): void {
    this.bloomPass.enabled = enabled;
  }

  /** 彩色壳面大面积参与泛光时保留局部明暗；普通场景继续使用原始画质参数。 */
  setBlueprintMode(active: boolean): void {
    this.blueprintMode = active;
    this.refresh();
  }

  /** MSAA 采样数；后处理管线不走画布自带抗锯齿，细梁需要这里的多重采样 */
  setSamples(samples: number): void {
    if (this.target.samples !== samples) {
      this.target.samples = samples;
      this.target.dispose();
    }
  }

  /** 用户设置的泛光强度 / 阈值 */
  setBloom(strength: number, threshold: number): void {
    this.userStrength = strength;
    this.userThreshold = threshold;
    this.refresh();
  }

  /**
   * 相机拉近时戴森壳占满画面，大量发光层叠加后 Bloom 会整片过曝，
   * 按相机距离比例（近 < 1）减弱泛光强度。
   */
  setViewScale(k: number): void {
    if (Math.abs(k - this.viewScale) < 1e-3) return;
    this.viewScale = k;
    this.refresh();
  }

  applyPalette(p: Palette): void {
    this.paletteScale = p.bloomScale;
    this.paletteThreshold = p.bloomThreshold;
    this.over = p.over;
    this.refresh();
  }

  private refresh(): void {
    this.bloomPass.strength = this.userStrength * this.paletteScale * this.viewScale * (this.blueprintMode ? 0.28 : 1);
    // 夜间使用用户阈值；日间向调色板阈值过渡，避免浅色背景整体发白
    this.bloomPass.threshold = THREE.MathUtils.lerp(
      this.blueprintMode ? Math.max(this.userThreshold, 0.86) : this.userThreshold,
      Math.max(this.userThreshold, this.paletteThreshold),
      this.over,
    );
  }

  render(): void {
    const { renderer, target } = this;
    renderer.setRenderTarget(target);
    renderer.render(this.scene, this.camera);
    // UnrealBloomPass 在自己的临时纹理中模糊，最后加回 readBuffer；OutputPass 直接输出到屏幕。
    if (this.bloomPass.enabled && this.bloomPass.strength > 0) this.bloomPass.render(renderer, target, target, 0, false);
    this.outputPass.render(renderer, target, target, 0, false);
  }

  dispose(): void {
    this.bloomPass.dispose();
    this.outputPass.dispose();
    this.target.dispose();
  }
}
