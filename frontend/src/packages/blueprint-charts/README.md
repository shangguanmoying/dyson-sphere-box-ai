# @dyson/blueprint-charts

在浏览器或 Wails WebView2 中将戴森球计划的工厂蓝图编码绘成俯视图。包内提供原版建筑俯视图集、建造盒轮廓和基础配方数据。运行时解码、分析和绘图都在本机完成。

## 从蓝图编码出图

以下导入路径相对于 `frontend/src`。渲染入口接受从游戏复制的整段 `BLUEPRINT:…` 文本。

```ts
import {renderBlueprintFloorplan, renderBlueprintPng} from './packages/blueprint-charts'

const canvas = await renderBlueprintFloorplan(code, {
  width: 1600,
  buildingList: true,
  layers: {directions: true},
})
container.replaceChildren(canvas)

// 直接导出文件时使用 PNG 入口。
const png = await renderBlueprintPng(code, {width: 2400, buildingList: true})
```

| 入口 | 返回值 | 用途 |
| --- | --- | --- |
| `analyzeBlueprint(code, options?)` | `Promise<FloorplanScene>` | 在独立 Worker 中校验并解码，生成可复用的几何和统计数据 |
| `analyzeFloorplanDocument(document, options?)` | `FloorplanScene` | 直接分析同仓 `dsp-blueprint-editor.parseBlueprint` 返回的文档 |
| `renderFloorplan(scene, options?)` | `Promise<HTMLCanvasElement>` | 按新的图层组合、分区或分辨率重绘，复用上次分析 |
| `renderBlueprintFloorplan(code, options?)` | `Promise<HTMLCanvasElement>` | 从编码直接得到画布 |
| `renderBlueprintPng(code, options?)` | `Promise<Blob>` | 从编码直接得到 `image/png` |
| `summarizeBuildingInventory(areas)` | `BuildingInventory` | 汇总选中区域的逐类型建筑清单，适合提取数据或绘制自己的表格 |

解析失败会拒绝 Promise。向分析或编码出图入口传入 `signal` 可取消解码，结束后会释放该次使用的 Worker。包以 TypeScript 源码交付，沿用项目的 Vite 模块 Worker 与静态资源构建方式。

## 右侧建筑清单

通过 `buildingList: true` 开启建筑清单。切换此绘制选项时可以复用同一份分析结果。所填宽高对应包含清单的整张图。自动高度会为表格预留空间，指定高度时表格等比缩放。选取单个 Area 时，建筑清单只汇总该区域。

- 数量按蓝图实体计。每类占地按当前 Area 格线统计地表投影，同类叠层和相交部分只计一次。传送带与分拣器按建造盒在同区两个端点间的扫掠投影估算。合计再次去除不同类型之间的重叠，再累加不同 Area。清单始终统计全部建筑，左侧「空白区域统计」单独控制地图空框。
- 功率单位在数据中为瓦，图中自动换用 kW、MW 或 GW。额定发电、基础满载耗电来自项目同版本的游戏电力原型，运输站有充能配置时使用蓝图上限。储能设施显示充放上限，轨道采集器显示自供耗电，三者与电网发用电合计分开。实际负载、环境系数和增产剂倍率需结合游戏运行情况。
- 每类数据保留 `missingFootprints` 和 `missingPower`，未知原型仍计入数量。缺少整个类别的数据标为「未知」，部分覆盖用「≥」标出已知值。

## 建筑、朝向与面积

- 原版目录对应游戏 **0.10.35.29151** 的 **62 种可建造物品**。全套固定建筑使用 56 种俯视模型图，涵盖三种四向分流器形态。空、满蓄电器共用模型，场景中保留各自物品 ID。三档传送带与四档分拣器按各自的连接及档位绘制。
- 地图北向上。固定建筑绕蓝图记录的**建筑原点**旋转，保留负角度和非直角。打开 `layers.directions` 可看建筑朝向、传送带下游方向和分拣器的取放方向。堆叠按高度绘制，统计按实际台数计，地面足迹取并集。
- 多 Area 蓝图默认分区出图。跨区传送带在两个端点标出相连的 Area。传入 `areaIndex` 可单独导出该区；`scene.stats` 始终统计全图。
- `occupancy: 'production'` 按生产设备及行星内、星际物流塔的建造盒投影计算空框，与布局方案图口径一致。用 `'facilities'` 可计入仓储、供电、分流、战斗等全部有已知建造盒的固定建筑。传送带和分拣器都可以穿过这些空框。
- `area.emptyRects[0]` 为区内最大轴对齐空矩形，其余为互不重叠的次级空框。默认一格采样；超大区域按最长边 1024 个采样格限制计算量，实际步长见 `occupancyCellSize`。盒子生成的单区蓝图可从描述中的建议纬度换算投影；一般蓝图使用标称格距，或由调用方通过 `areaLatitudes` 指定各区局部 Y=0 的纬度。
- 未收录的静态模型保留坐标、物品编号及 yaw，可通过 `unknownModels` 检查。只有目录中匹配的建造盒参与占地分析。

## 扩展图表

```ts
import {analyzeBlueprint, renderFloorplan} from './packages/blueprint-charts'

const scene = await analyzeBlueprint(code, {itemId: 6006, occupancy: 'facilities'})
const canvas = await renderFloorplan(scene, {
  areaIndex: scene.primaryAreaIndex,
  layers: {footprints: true, emptyRects: false},
  overlays: [{
    draw(ctx, area, _scene, project) {
      ctx.fillStyle = '#743e83'
      for (const building of area.buildings) {
        if (building.kind !== 'storage') continue
        const p = project(building.position.x, building.position.y)
        ctx.fillText('仓储', p.x, p.y)
      }
    },
  }],
})
```

`scene.stats.itemCounts`、`recipeCounts` 与每个 Area 的设备、带路、占地和空框都可用于其他图表。`drawBuilding(ctx, building, pixelsPerGrid)` 可按物品或模型替换单个图标，回调获得的画布已平移到建筑原点并按 yaw 旋转，返回 `true` 表示已绘制。自定义图层和图标的绘图状态各自隔离。

`itemId` 指定出料高亮。省略时优先匹配蓝图图标中确有生产配方的物品；传 `null` 关闭。高亮沿已识别的出料臂、物料标记和有向带链追踪，遇到异料标记或非带设施停止。标题下的速率是已配置设备在**无增产剂、基础速度满载**时的名义毛产出；分馏等依赖实际来料的产出不显示数值。

## 维护

在本目录运行 `npm run catalog`，可从项目的原版量化数据和建造盒目录更新绘图用的数值表。俯视图集由 `frontend/src/data/models` 中的 GLB 正交投影而来，`src/assets/sprites.json` 保存图集像素矩形和相对于建筑原点的格坐标偏移。
