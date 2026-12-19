package build

// 文件职责：表达密铺空间索引的形状类别及原有宽相位关系。
// 使用：同一空间桶内按掩码排除互略类别；边界：候选冲突仍由原窄相位决定。

// denseShapeClass 职责：为可单独过滤的形状类别分配位；使用：空间桶查询；边界：未知类别使用独立保守类别。
type denseShapeClass uint16

// 类别位用于组合宽相位掩码，各类别的真实几何规则由窄相位执行。
const (
	denseShapeStatic denseShapeClass = 1 << iota
	denseShapeSplitter
	denseShapeInserter
	denseShapeBelt
	denseShapePort
	denseShapePower
	denseShapeNode
	denseShapeMonitor
	denseShapeMonitorArm
	denseShapeRoof
	denseShapeUnknown
)

// denseShapeKind 职责：把登记时的形状标签映射为单个类别位；使用：密铺索引；边界：保持未知类别保守处理。
func denseShapeKind(kind string) denseShapeClass {
	switch kind {
	case "static":
		return denseShapeStatic
	case "splitter-selection":
		return denseShapeSplitter
	case "inserter":
		return denseShapeInserter
	case "belt":
		return denseShapeBelt
	case "port":
		return denseShapePort
	case "power":
		return denseShapePower
	case "dense-node":
		return denseShapeNode
	case "dense-monitor":
		return denseShapeMonitor
	case "dense-monitor-arm":
		return denseShapeMonitorArm
	case "storage-roof":
		return denseShapeRoof
	default:
		return denseShapeUnknown
	}
}

// denseShapeQueryMask 职责：给出原分类桶允许进入窄相位的类别；使用：每个活动形状查询前；边界：未知活动形状检查完整桶。
func denseShapeQueryMask(kind denseShapeClass) denseShapeClass {
	switch kind {
	case denseShapeMonitor:
		return denseShapeMonitorArm
	case denseShapeMonitorArm:
		return denseShapeMonitor
	case denseShapeNode:
		return denseShapeNode | denseShapeRoof
	case denseShapeRoof:
		return denseShapeNode | denseShapeBelt
	case denseShapePower:
		return denseShapePower | denseShapeUnknown
	case denseShapeStatic:
		return denseShapeStatic | denseShapeSplitter | denseShapeBelt | denseShapePort | denseShapeUnknown
	case denseShapeSplitter, denseShapePort:
		return denseShapeStatic | denseShapeSplitter | denseShapeInserter | denseShapeBelt | denseShapePort | denseShapeUnknown
	case denseShapeInserter:
		return denseShapeInserter | denseShapeSplitter | denseShapePort | denseShapeUnknown
	case denseShapeBelt:
		return denseShapeStatic | denseShapeSplitter | denseShapePort | denseShapeUnknown | denseShapeRoof
	default:
		return ^denseShapeClass(0)
	}
}
