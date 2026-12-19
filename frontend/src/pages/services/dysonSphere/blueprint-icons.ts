// =============== 蓝图原生图标映射表 ===============
// 职责：将《戴森球计划》BLUEPRINT 信封中的图标 ID（信号/物品/配方/科技）解析为本地静态 PNG 资源路径与分类。
// 使用：blueprint-icon-group.vue 在资源管理蓝图卡片左上角渲染真实游戏图标组时调用。
// 边界：只映射前端 public/blueprint/img/ 中已打包的静态资源；未知或 Mod 自定义 ID 返回 null，由组件优雅回退。

export type BlueprintIconCategory = 'item' | 'signal' | 'tech'

export interface ResolvedBlueprintIcon {
  /** 蓝图原始槽位索引（0~4），保留槽位以还原游戏内多图标主副排版 */
  slotIndex: number
  /** 蓝图信封声明的原始图标 ID */
  id: number
  /** 本地静态图片 URL */
  url: string
  /** 图标类型：item 彩色原图，signal 信号图标，tech 纯白线条 */
  category: BlueprintIconCategory
  /** 是否为浅白单色图标（在日间浅色底板上需压暗保证可读性） */
  lightContrast: boolean
}

// =============== 物品与建筑图标（1000 ~ 19999） ===============
const ITEM_ICON_NAME_MAP: Readonly<Record<number, string>> = {
  1000: 'water', 1001: 'iron-ore', 1002: 'copper-ore', 1003: 'silicium-ore', 1004: 'titanium-ore',
  1005: 'stone-ore', 1006: 'coal-ore', 1007: 'oil', 1011: 'gas-hydrate', 1012: 'diamond-ore',
  1013: 'fractal-silica', 1014: 'grating-ore', 1015: 'bamboo-crystal', 1016: 'mono-mag-ore', 1030: 'wood',
  1031: 'plant-fuel', 1101: 'iron-plate', 1102: 'magnet', 1103: 'steel-plate', 1104: 'copper-plate',
  1105: 'silicium-single-crystal', 1106: 'titanium-plate', 1107: 'titanium-alloy', 1108: 'stone-brick',
  1109: 'graphite', 1110: 'glass', 1111: 'prism', 1112: 'diamond', 1113: 'silicium-high-purity',
  1114: 'refined-oil', 1115: 'plastic', 1116: 'sulphuric-acid', 1117: 'crystal-rubber',
  1118: 'titan-crystal', 1119: 'titan-glass', 1120: 'hydrogen', 1121: 'deuterium', 1122: 'anti-matter',
  1123: 'graphene', 1124: 'nanotube', 1125: 'frame-material', 1126: 'casimir-crystal',
  1127: 'strange-matter-generator', 1128: 'explosive', 1129: 'high-explosive', 1130: 'particle-explosive',
  1131: 'terrain-tool', 1141: 'accelerator-1', 1142: 'accelerator-2', 1143: 'accelerator-3',
  1201: 'gear-wheel', 1202: 'magnetism-wire', 1203: 'electric-motor', 1204: 'mag-turbine',
  1205: 'hyper-magnetism-ring', 1206: 'partical-capacitor', 1208: 'photon-capacitor-full',
  1209: 'gravity-lens', 1210: 'space-warper', 1211: 'darkfog-lens', 1301: 'circuit-board',
  1302: 'micro-component', 1303: 'processor', 1304: 'plane-filter', 1305: 'quantum-processor',
  1401: 'plasma-generator', 1402: 'particle-wide-band', 1403: 'fusion-capacitor', 1404: 'photo-shifter',
  1405: 'fuel-thruster', 1406: 'ion-thruster', 1407: 'engine', 1501: 'solar-collector',
  1502: 'dyson-sphere-component', 1503: 'rocket', 1601: 'bullet', 1602: 'bullet-titanium',
  1603: 'bullet-alloy', 1604: 'cannonball', 1605: 'cannonball-cluster', 1606: 'cannonball-alloy',
  1607: 'capsule-energy', 1608: 'capsule-antimatter', 1609: 'missile', 1610: 'missile-supersonic',
  1611: 'missile-graviton', 1612: 'em-disturb', 1613: 'em-suppress', 1801: 'hydrogen-energy-fuel',
  1802: 'deuterium-energy-fuel', 1803: 'antimatter-energy-fuel', 1804: 'virtual-energy-fuel', 2001: 'belt-1',
  2002: 'belt-2', 2003: 'belt-3', 2011: 'inserter-1', 2012: 'inserter-2', 2013: 'inserter-3',
  2014: 'inserter-4', 2020: 'splitter-4dir', 2030: 'monitor', 2040: 'piler', 2101: 'storage-1',
  2102: 'storage-2', 2103: 'logistic-station', 2104: 'interstellar-logistic-station',
  2105: 'orbital-collector', 2106: 'storage-tank', 2107: 'delivery-machine', 2201: 'tesla-coil',
  2202: 'charging-pole', 2203: 'wind-turbine', 2204: 'fuel-plant', 2205: 'solar-panel', 2206: 'accumulator',
  2207: 'accumulator-full', 2208: 'ray-receiver', 2209: 'energy-exchanger', 2210: 'fusion-reactor',
  2211: 'fusion-power-station', 2212: 'orbital-substation', 2213: 'geothermal-power-station',
  2301: 'mining-drill', 2302: 'smelter', 2303: 'assembler-1', 2304: 'assembler-2', 2305: 'assembler-3',
  2306: 'water-pump', 2307: 'oil-extractor', 2308: 'oil-refinery', 2309: 'chemical-plant',
  2310: 'hadron-collider', 2311: 'em-rail-ejector', 2312: 'vertical-launching-silo', 2313: 'spray-coater',
  2314: 'fractionator', 2315: 'smelter-2', 2316: 'mining-drill-mk2', 2317: 'chemical-plant-2',
  2318: 'assembler-4', 2319: 'smelter-3', 2401: 'lighthouse', 2901: 'lab', 2902: 'lab-2',
  3001: 'turret-gauss', 3002: 'turret-laser', 3003: 'turret-cannon', 3004: 'turret-plasma',
  3005: 'turret-missile', 3006: 'turret-disturb', 3007: 'turret-signal', 3008: 'turret-shield',
  3009: 'battle-base', 3010: 'turret-plasma-ground', 5001: 'logistic-drone', 5002: 'logistic-vessel',
  5003: 'delivery-drone', 5101: 'fighter-shield', 5102: 'fighter-plasma', 5103: 'fighter-laser',
  5111: 'warship-plasma', 5112: 'warship-laser', 5201: 'memory', 5202: 'silicon-neuron', 5203: 'reassembler',
  5204: 'negentropy', 5205: 'virtual-particle', 5206: 'energy-fragment', 6001: 't-matrix', 6002: 'e-matrix',
  6003: 'c-matrix', 6004: 'i-matrix', 6005: 'g-matrix', 6006: 'u-matrix',
}

// =============== 配方图标（20000 ~ 39999，偏移 20000） ===============
const RECIPE_ICON_NAME_MAP: Readonly<Record<number, string>> = {
  1: 'iron-plate', 2: 'magnet', 3: 'copper-plate', 4: 'stone-brick', 5: 'gear-wheel', 6: 'magnetism-wire',
  7: 'wind-turbine', 8: 'tesla-coil', 9: 't-matrix', 10: 'lab', 11: 'prism', 12: 'plasma-generator',
  13: 'charging-pole', 14: 'oil-extractor', 15: 'oil-refinery', 16: 'plasma-refining', 17: 'graphite',
  18: 'e-matrix', 19: 'hydrogen-energy-fuel', 20: 'fuel-thruster', 21: 'ion-thruster', 22: 'chemical-plant',
  23: 'plastic', 24: 'sulphuric-acid', 25: 'crystal-rubber', 26: 'titan-crystal', 27: 'c-matrix',
  28: 'casimir-crystal', 29: 'casimir-crystal-lv2', 30: 'titan-glass', 31: 'graphene', 32: 'graphene-lv2',
  33: 'nanotube', 34: 'silicium-ore', 35: 'nanotube-lv2', 36: 'particle-wide-band',
  37: 'silicium-high-purity', 38: 'plane-filter', 39: 'hadron-collider', 40: 'deuterium',
  41: 'deuterium-energy-fuel', 42: 'fusion-capacitor', 43: 'fusion-reactor', 44: 'antimatter-energy-fuel',
  45: 'assembler-1', 46: 'assembler-2', 47: 'assembler-3', 48: 'mining-drill', 49: 'water-pump',
  50: 'circuit-board', 51: 'processor', 52: 'quantum-processor', 53: 'micro-component',
  54: 'crystal-rubber-lv0', 55: 'i-matrix', 56: 'smelter', 57: 'glass', 58: 'X-ray',
  59: 'silicium-single-crystal', 60: 'diamond', 61: 'diamond-lv2', 62: 'silicium-high-purity-lv2',
  63: 'steel-plate', 64: 'fuel-plant', 65: 'titanium-plate', 66: 'titanium-alloy', 67: 'solar-panel',
  68: 'photo-shifter', 69: 'photo-shifter-lv2', 70: 'solar-collector', 71: 'em-rail-ejector',
  72: 'ray-receiver', 73: 'orbital-substation', 74: 'photon-formula', 75: 'u-matrix', 76: 'accumulator',
  77: 'energy-exchanger', 78: 'space-warper', 79: 'space-warper-lv2', 80: 'frame-material',
  81: 'dyson-sphere-component', 82: 'vertical-launching-silo', 83: 'rocket', 84: 'belt-1', 85: 'inserter-1',
  86: 'storage-1', 87: 'splitter-4dir', 88: 'inserter-2', 89: 'belt-2', 90: 'inserter-3', 91: 'storage-2',
  92: 'belt-3', 93: 'logistic-station', 94: 'logistic-drone', 95: 'interstellar-logistic-station',
  96: 'logistic-vessel', 97: 'electric-motor', 98: 'mag-turbine', 99: 'partical-capacitor',
  100: 'partical-capacitor-lv2', 101: 'gravity-lens', 102: 'g-matrix', 103: 'hyper-magnetism-ring',
  104: 'strange-matter-generator', 105: 'engine', 106: 'accelerator-1', 107: 'accelerator-2',
  108: 'accelerator-3', 109: 'spray-coater', 110: 'fractionator', 111: 'orbital-collector',
  112: 'terrain-tool', 113: 'fusion-power-station', 114: 'storage-tank', 115: 'deuterium-formula',
  116: 'smelter-2', 117: 'monitor', 118: 'geothermal-power-station', 119: 'mining-drill-mk2', 120: 'piler',
  121: 'reforming-refine', 122: 'delivery-machine', 123: 'delivery-drone', 124: 'chemical-plant-2',
  125: 'turret-gauss', 126: 'turret-laser', 127: 'turret-cannon', 128: 'turret-plasma',
  129: 'turret-missile', 130: 'turret-disturb', 131: 'turret-signal', 132: 'turret-shield', 133: 'explosive',
  134: 'high-explosive', 135: 'particle-explosive', 136: 'bullet', 137: 'bullet-titanium',
  138: 'bullet-alloy', 139: 'cannonball', 140: 'cannonball-cluster', 141: 'cannonball-alloy',
  142: 'capsule-energy', 143: 'capsule-antimatter', 144: 'missile', 145: 'missile-supersonic',
  146: 'missile-graviton', 147: 'fighter-shield', 148: 'fighter-plasma', 149: 'fighter-laser',
  150: 'warship-plasma', 151: 'warship-laser', 152: 'battle-base', 153: 'lab-2', 154: 'assembler-4',
  155: 'smelter-3', 156: 'virtual-energy-fuel', 157: 'turret-plasma-ground', 158: 'em-disturb',
  159: 'em-suppress', 160: 'inserter-4', 161: 'lighthouse', 162: 'darkfog-lens',
}

// =============== 信号图标集合（1 ~ 999） ===============
const SIGNAL_ICON_IDS: ReadonlySet<number> = new Set([
  0, 401, 402, 403, 404, 405, 406, 501, 502, 503, 504, 506, 507, 508, 509, 510, 511, 512, 513, 514, 515, 516,
  517, 518, 519, 600, 601, 602, 603, 604, 605, 606, 607, 608, 609, 701, 702, 703, 704, 801, 802,
])

// 浅白无彩色信号图标集合：在浅色底板上缺乏对比度，日间主题需压暗为深石墨色。
const LIGHT_SIGNAL_ICON_IDS: ReadonlySet<number> = new Set([
  0, 401, 405, 406, 504, 509, 511, 701, 702, 703, 704, 801, 802,
])

// =============== 科技图标集合（40000 ~ 59999，偏移 40000） ===============
const TECH_ICON_IDS: ReadonlySet<number> = new Set([
  0, 1, 1001, 1002, 1101, 1102, 1103, 1104, 1105, 1111, 1112, 1113, 1114, 1120, 1121, 1122, 1123, 1124, 1125,
  1126, 1131, 1132, 1133, 1134, 1141, 1142, 1143, 1144, 1145, 1151, 1152, 1153, 1201, 1202, 1203, 1301, 1302,
  1303, 1304, 1305, 1311, 1312, 1401, 1402, 1403, 1411, 1412, 1413, 1414, 1415, 1416, 1417, 1501, 1502, 1503,
  1504, 1505, 1506, 1507, 1508, 1509, 1511, 1512, 1513, 1521, 1522, 1523, 1601, 1602, 1603, 1604, 1605, 1606,
  1607, 1608, 1701, 1702, 1703, 1704, 1705, 1711, 1712, 1801, 1802, 1803, 1804, 1805, 1806, 1807, 1808, 1809,
  1810, 1811, 1812, 1813, 1814, 1815, 1816, 1817, 1818, 1819, 1820, 1821, 1822, 1823, 1824, 1826, 1901, 1902,
  1903, 1904, 2101, 2102, 2103, 2104, 2105, 2106, 2201, 2202, 2203, 2204, 2205, 2206, 2207, 2208, 2301, 2302,
  2303, 2304, 2305, 2306, 2307, 2401, 2402, 2403, 2404, 2405, 2406, 2407, 2501, 2502, 2503, 2504, 2505, 2506,
  2601, 2602, 2603, 2604, 2605, 2606, 2701, 2702, 2703, 2704, 2705, 2706, 2801, 2802, 2803, 2804, 2805, 2806,
  2807, 2901, 2902, 2903, 2904, 2905, 2906, 2951, 2952, 2953, 2954, 2955, 2956, 2957, 3101, 3102, 3103, 3104,
  3105, 3106, 3201, 3202, 3203, 3204, 3205, 3206, 3207, 3208, 3301, 3302, 3303, 3304, 3305, 3306, 3311, 3312,
  3313, 3314, 3315, 3316, 3401, 3402, 3403, 3404, 3405, 3406, 3407, 3501, 3502, 3503, 3504, 3505, 3506, 3507,
  3508, 3509, 3510, 3601, 3602, 3603, 3604, 3605, 3606, 3701, 3702, 3703, 3704, 3705, 3706, 3801, 3802, 3803,
  3901, 3902, 3903, 3904, 4001, 4002, 4003, 4004, 4005, 4101, 4102, 4103, 4104, 4201, 4202, 4203, 4204, 4205,
  4206, 5001, 5002, 5003, 5004, 5005, 5006, 5101, 5102, 5103, 5104, 5105, 5106, 5201, 5202, 5203, 5204, 5205,
  5206, 5301, 5302, 5303, 5304, 5305, 5401, 5402, 5403, 5404, 5405, 5501, 5502, 5503, 5504, 5505, 5601, 5602,
  5603, 5604, 5605, 5701, 5702, 5703, 5704, 5705, 5801, 5802, 5803, 5804, 5805, 5806, 5807, 5901, 5902, 5903,
  5904, 5905, 5906, 5907, 6001, 6002, 6003, 6004, 6005, 6006, 6101, 6102, 6103, 6104, 6105, 6106,
])

// =============== 图标解析入口 ===============
// 职责：按游戏 IconSet 分段规则将单个图标 ID 映射为静态资源路径。
// 边界：<= 0 或不存在对应静态资源时返回 null，不抛异常、不发起网络请求。
export function resolveBlueprintIcon(iconId: number, slotIndex = 0): ResolvedBlueprintIcon | null {
  if (!Number.isInteger(iconId) || iconId <= 0) {
    return null
  }
  if (iconId < 1000) {
    if (!SIGNAL_ICON_IDS.has(iconId)) {
      return null
    }
    return {
      slotIndex,
      id: iconId,
      url: `/blueprint/img/signal/signal-${iconId}.png`,
      category: 'signal',
      lightContrast: LIGHT_SIGNAL_ICON_IDS.has(iconId),
    }
  }
  if (iconId < 20000) {
    const name = ITEM_ICON_NAME_MAP[iconId]
    if (!name) {
      return null
    }
    return {
      slotIndex,
      id: iconId,
      url: `/blueprint/img/item_recipe/${name}.png`,
      category: 'item',
      lightContrast: false,
    }
  }
  if (iconId < 40000) {
    const name = RECIPE_ICON_NAME_MAP[iconId - 20000]
    if (!name) {
      return null
    }
    return {
      slotIndex,
      id: iconId,
      url: `/blueprint/img/item_recipe/${name}.png`,
      category: 'item',
      lightContrast: false,
    }
  }
  if (iconId < 60000) {
    const techId = iconId - 40000
    if (!TECH_ICON_IDS.has(techId)) {
      return null
    }
    return {
      slotIndex,
      id: iconId,
      url: `/blueprint/img/tech/${techId}.png`,
      category: 'tech',
      lightContrast: true,
    }
  }
  return null
}

// 职责：批量解析蓝图信封最多 5 个槽位的有效图标，保留原始槽位编号。
export function resolveBlueprintIconSlots(icons?: readonly number[] | null): ResolvedBlueprintIcon[] {
  if (!Array.isArray(icons) || icons.length === 0) {
    return []
  }
  const result: ResolvedBlueprintIcon[] = []
  const limit = Math.min(icons.length, 5)
  for (let slotIndex = 0; slotIndex < limit; slotIndex++) {
    const resolved = resolveBlueprintIcon(icons[slotIndex], slotIndex)
    if (resolved) {
      result.push(resolved)
    }
  }
  return result
}
