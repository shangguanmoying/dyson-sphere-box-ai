// Three 随包提供的简化器尚无对应声明，仅声明远景线程实际使用的接口。
declare module 'three/examples/jsm/libs/meshopt_simplifier.module.js' {
  export const MeshoptSimplifier: {
    readonly ready: Promise<void>;
    simplifyWithAttributes<T extends Uint16Array | Uint32Array>(
      indices: T, positions: Float32Array, positionStride: number,
      attributes: Float32Array, attributeStride: number, weights: number[], locked: Uint8Array | null,
      count: number, error: number, flags: 'Permissive'[],
    ): [T, number];
  };
}
