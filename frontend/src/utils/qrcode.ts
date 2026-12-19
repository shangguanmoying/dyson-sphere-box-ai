// =============== 论坛短链二维码编码 ===============
// 说明：使用 QR Code Model 2 的字节模式和 M 级纠错，将规范 URL 编为带四模块静区的 SVG。
// 边界：按容量选择 1–40 版；不依赖远程服务，SVG 只含由矩阵推导的数字和固定颜色。

// QR Code Model 2 各版本的 M 级纠错参数，索引为版本号。
const ECC_WORDS = [
  0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26,
  26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28,
];
const ECC_BLOCKS = [
  0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18,
  20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49,
];
const QUIET_ZONE = 4;

// =============== 数据分块与纠错 ===============
// 说明：写入数据模式、长度、字节与填充，再按短块和长块交错数据及纠错码字。
function totalCodewords(version: number): number {
  const align = Math.floor(version / 7) + 2;
  const alignmentArea = version === 1 ? 0 : (25 * align - 10) * align - 55;
  const versionArea = version < 7 ? 0 : 36;
  return Math.floor(((16 * version + 128) * version + 64 - alignmentArea - versionArea) / 8);
}

function appendBits(bits: number[], value: number, count: number): void {
  for (let shift = count - 1; shift >= 0; shift--) {
    bits.push((value >>> shift) & 1);
  }
}

function dataCodewords(bytes: Uint8Array, version: number, capacity: number, utf8: boolean): Uint8Array {
  const bits: number[] = [];
  if (utf8) {
    appendBits(bits, 0b0111, 4); // ECI 模式
    appendBits(bits, 26, 8); // UTF-8
  }
  appendBits(bits, 0b0100, 4);
  appendBits(bits, bytes.length, version < 10 ? 8 : 16);
  for (const byte of bytes) {
    appendBits(bits, byte, 8);
  }
  appendBits(bits, 0, Math.min(4, capacity * 8 - bits.length));
  const result = new Uint8Array(capacity);
  bits.forEach((bit, index) => { result[index >>> 3] |= bit << (7 - (index & 7)); });
  const used = Math.ceil(bits.length / 8);
  for (let index = used; index < result.length; index++) {
    result[index] = (index - used) % 2 === 0 ? 0xec : 0x11;
  }
  return result;
}

// 在 QR 使用的 GF(256) 上相乘，0x11d 是约简多项式。
function multiply(left: number, right: number): number {
  let result = 0;
  for (let bit = 7; bit >= 0; bit--) {
    result = (result << 1) ^ ((result >>> 7) * 0x11d);
    if ((right >>> bit) & 1) {
      result ^= left;
    }
  }
  return result;
}

function errorCorrection(data: Uint8Array, degree: number): Uint8Array {
  let generator = Uint8Array.of(1);
  let root = 1;
  for (let factor = 0; factor < degree; factor++) {
    const next = new Uint8Array(generator.length + 1);
    generator.forEach((coefficient, index) => {
      next[index] ^= coefficient;
      next[index + 1] ^= multiply(coefficient, root);
    });
    generator = next;
    root = multiply(root, 2);
  }
  const remainder = new Uint8Array(degree);
  for (const word of data) {
    const factor = word ^ remainder[0];
    remainder.copyWithin(0, 1);
    remainder[degree - 1] = 0;
    for (let index = 0; index < degree; index++) {
      remainder[index] ^= multiply(generator[index + 1], factor);
    }
  }
  return remainder;
}

function interleave(data: Uint8Array, version: number): Uint8Array {
  const count = ECC_BLOCKS[version];
  const degree = ECC_WORDS[version];
  const short = Math.floor(data.length / count);
  const longStart = count - data.length % count;
  const dataBlocks: Uint8Array[] = [];
  const eccBlocks: Uint8Array[] = [];
  let offset = 0;
  for (let block = 0; block < count; block++) {
    const length = short + Number(block >= longStart);
    const words = data.subarray(offset, offset + length);
    dataBlocks.push(words);
    eccBlocks.push(errorCorrection(words, degree));
    offset += length;
  }
  const words: number[] = [];
  for (let index = 0; index <= short; index++) {
    for (const block of dataBlocks) {
      if (index < block.length) {
        words.push(block[index]);
      }
    }
  }
  for (let index = 0; index < degree; index++) {
    for (const block of eccBlocks) {
      words.push(block[index]);
    }
  }
  return Uint8Array.from(words);
}

// =============== 功能图形与格式区 ===============
// 说明：定位、校正、时序、格式和版本模块作为保留区，数据和掩码不得覆盖。
type Matrix = number[][];
type SetModule = (x: number, y: number, dark: boolean) => void;

function bch(value: number, bits: number, polynomial: number): number {
  let remainder = value;
  for (let index = 0; index < bits; index++) {
    remainder = (remainder << 1) ^ ((remainder >>> (bits - 1)) * polynomial);
  }
  return (value << bits) | remainder;
}

function writeFormat(size: number, mask: number, set: SetModule): void {
  // M 级纠错标识为 00，格式的高两位不需要额外置位。
  const format = bch(mask, 10, 0x537) ^ 0x5412;
  const bit = (index: number) => Boolean((format >>> index) & 1);
  for (let index = 0; index < 6; index++) {
    set(8, index, bit(index));
  }
  set(8, 7, bit(6));
  set(8, 8, bit(7));
  set(7, 8, bit(8));
  for (let index = 9; index < 15; index++) {
    set(14 - index, 8, bit(index));
  }
  for (let index = 0; index < 8; index++) {
    set(size - 1 - index, 8, bit(index));
  }
  for (let index = 8; index < 15; index++) {
    set(8, size - 15 + index, bit(index));
  }
  set(8, size - 8, true);
}

function functionModules(version: number): Matrix {
  const size = 17 + 4 * version;
  const grid = Array.from({length: size}, () => Array<number>(size).fill(-1));
  const set: SetModule = (x, y, dark) => { grid[y][x] = Number(dark); };
  for (let index = 0; index < size; index++) {
    set(6, index, index % 2 === 0);
    set(index, 6, index % 2 === 0);
  }
  for (const [centerX, centerY] of [[3, 3], [size - 4, 3], [3, size - 4]]) {
    for (let y = -4; y <= 4; y++) {
      for (let x = -4; x <= 4; x++) {
        const distance = Math.max(Math.abs(x), Math.abs(y));
        const column = centerX + x;
        const row = centerY + y;
        if (column >= 0 && column < size && row >= 0 && row < size) {
          set(column, row, distance !== 2 && distance !== 4);
        }
      }
    }
  }
  if (version >= 2) {
    const count = Math.floor(version / 7) + 2;
    const step = Math.floor((version * 8 + count * 3 + 5) / (count * 4 - 4)) * 2;
    const centers = [6, ...Array.from({length: count - 1}, (_, index) => size - 7 - index * step).reverse()];
    for (const row of centers) {
      for (const column of centers) {
        if ((row === 6 && (column === 6 || column === size - 7)) || (row === size - 7 && column === 6)) {
          continue;
        }
        for (let y = -2; y <= 2; y++) {
          for (let x = -2; x <= 2; x++) {
            set(column + x, row + y, Math.max(Math.abs(x), Math.abs(y)) !== 1);
          }
        }
      }
    }
  }
  writeFormat(size, 0, set);
  if (version >= 7) {
    const bits = bch(version, 12, 0x1f25);
    for (let index = 0; index < 18; index++) {
      const x = size - 11 + index % 3;
      const y = Math.floor(index / 3);
      const dark = Boolean((bits >>> index) & 1);
      set(x, y, dark);
      set(y, x, dark);
    }
  }
  return grid;
}

// =============== 数据模块与掩码选择 ===============
// 说明：从右下角折返填充，评估八种标准掩码的长线、色块、类定位图形及深浅比例。
const MASKS = [
  (x: number, y: number) => (x + y) % 2 === 0,
  (_x: number, y: number) => y % 2 === 0,
  (x: number) => x % 3 === 0,
  (x: number, y: number) => (x + y) % 3 === 0,
  (x: number, y: number) => (Math.floor(y / 2) + Math.floor(x / 3)) % 2 === 0,
  (x: number, y: number) => (x * y) % 2 + (x * y) % 3 === 0,
  (x: number, y: number) => ((x * y) % 2 + (x * y) % 3) % 2 === 0,
  (x: number, y: number) => ((x + y) % 2 + (x * y) % 3) % 2 === 0,
];

function writeData(grid: Matrix, words: Uint8Array, mask: number): void {
  const size = grid.length;
  let bit = 0;
  let upwards = true;
  for (let right = size - 1; right > 0; right -= 2) {
    if (right === 6) {
      right--;
    }
    for (let row = 0; row < size; row++) {
      const y = upwards ? size - 1 - row : row;
      for (let x = right; x >= right - 1; x--) {
        if (grid[y][x] === -1) {
          const dark = bit < words.length * 8 ? (words[bit >>> 3] >>> (7 - (bit & 7))) & 1 : 0;
          grid[y][x] = dark ^ Number(MASKS[mask](x, y));
          bit++;
        }
      }
    }
    upwards = !upwards;
  }
}

function linePenalty(line: number[]): number {
  let score = 0;
  let run = 0;
  let signature = 0;
  for (let index = 0; index < line.length; index++) {
    run = line[index] === line[index - 1] ? run + 1 : 1;
    score += run === 5 ? 3 : Number(run > 5);
    signature = ((signature << 1) | line[index]) & 0x7ff;
    if (index >= 10 && (signature === 0b10111010000 || signature === 0b00001011101)) {
      score += 40;
    }
  }
  return score;
}

function maskPenalty(grid: Matrix): number {
  let score = 0;
  let darkCount = 0;
  for (let y = 0; y < grid.length; y++) {
    score += linePenalty(grid[y]) + linePenalty(grid.map((line) => line[y]));
    for (let x = 0; x < grid.length; x++) {
      const dark = grid[y][x];
      darkCount += dark;
      if (x > 0 && y > 0 && dark === grid[y][x - 1] && dark === grid[y - 1][x]
        && dark === grid[y - 1][x - 1]) {
        score += 3;
      }
    }
  }
  return score + 10 * Math.max(0, Math.ceil(Math.abs(20 * darkCount / (grid.length ** 2) - 10)) - 1);
}

/** 将文本编码为 QR Code Model 2（M 级纠错）二值矩阵（1 为深模块，0 为浅模块）。超出容量时抛出 RangeError。 */
export function createQrCodeMatrix(text: string): number[][] {
  const bytes = new TextEncoder().encode(text);
  const utf8 = bytes.some((byte) => byte > 127);
  let version = 1;
  let capacity = 0;
  for (; version <= 40; version++) {
    capacity = totalCodewords(version) - ECC_WORDS[version] * ECC_BLOCKS[version];
    const headerBits = (version < 10 ? 12 : 20) + (utf8 ? 12 : 0);
    if (8 * bytes.length + headerBits <= capacity * 8) {
      break;
    }
  }
  if (version > 40) {
    throw new RangeError('分享链接过长，无法生成二维码');
  }
  const words = interleave(dataCodewords(bytes, version, capacity, utf8), version);
  const base = functionModules(version);
  let best = base;
  let lowestPenalty = Infinity;
  MASKS.forEach((_, mask) => {
    const grid = base.map((line) => line.slice());
    writeData(grid, words, mask);
    writeFormat(grid.length, mask, (x, y, dark) => { grid[y][x] = Number(dark); });
    const penalty = maskPenalty(grid);
    if (penalty < lowestPenalty) {
      best = grid;
      lowestPenalty = penalty;
    }
  });
  return best;
}

/** 将文本编码为白底深码的 SVG。超出 QR Model 2 的 M 级容量时抛出 RangeError。 */
export function createQrCodeSvg(text: string): string {
  const best = createQrCodeMatrix(text);
  const size = best.length + QUIET_ZONE * 2;
  const path = best.flatMap((line, y) => line.flatMap((dark, x) =>
    dark ? [`M${x + QUIET_ZONE} ${y + QUIET_ZONE}h1v1h-1z`] : [])).join('');
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${size} ${size}" shape-rendering="crispEdges"><path fill="#fff" d="M0 0h${size}v${size}H0z"/><path fill="#000" d="${path}"/></svg>`;
}
