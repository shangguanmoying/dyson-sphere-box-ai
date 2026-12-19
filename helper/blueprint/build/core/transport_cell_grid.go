package build

// 文件职责：索引一次密铺直连路由的整数占位、入口预留和走廊。
// 使用：固定候选的多目标 A*；边界：仍按原格点登记动态占位，分数或表外坐标读取原映射。

const (
	routeCellBlocked byte = 1 << iota
	routeCellReserved
	routeCellCorridor
)

// transportCellGrid 职责：为有界的真实路由范围保存原映射的稠密视图；使用：减少逐格浮点哈希；边界：不包含跨格占位和端口豁免。
type transportCellGrid struct {
	frame *denseIntegerEdgeCache
	cells []byte
}

// buildTransportCellGrid 职责：在固定占位和端口预留登记后建立视图；使用：密铺直连的 A*；边界：无整数边表时沿用原坐标映射。
func (env *transportEnvironment) buildTransportCellGrid() {
	frame := env.densePorts.integerEdges
	if frame == nil {
		return
	}
	grid := &transportCellGrid{frame: frame, cells: make([]byte, len(frame.states))}
	for cell, blocked := range env.blocked {
		if blocked {
			if i := grid.slot(cell); i >= 0 {
				grid.cells[i] |= routeCellBlocked
			}
		}
	}
	for cell, owners := range env.reserved {
		if len(owners) != 0 {
			if i := grid.slot(cell); i >= 0 {
				grid.cells[i] |= routeCellReserved
			}
		}
	}
	for column, exists := range env.beltCorridors {
		if exists {
			if i := grid.column(column[0], column[1]); i >= 0 {
				grid.cells[i] |= routeCellCorridor
			}
		}
	}
	env.cellGrid = grid
}

// column 职责：定位原走廊 XY 键；使用：整数邻边计价；边界：不插值，表外列返回负值。
func (g *transportCellGrid) column(x, y int) int {
	f := g.frame
	x, y = x-f.minimum[0], y-f.minimum[1]
	if x < 0 || x >= f.size[0] || y < 0 || y >= f.size[1] {
		return -1
	}
	return y*f.size[0] + x
}

// slot 职责：在原键完全相等时定位格点；使用：登记及通用查询；边界：分数值不能覆盖相邻整点。
func (g *transportCellGrid) slot(cell vector) int {
	x, y, z := int(cell.x), int(cell.y), int(cell.z)
	if float64(x) != cell.x || float64(y) != cell.y || float64(z) != cell.z {
		return -1
	}
	col := g.column(x, y)
	z -= g.frame.minimum[2]
	if col < 0 || z < 0 || z >= g.frame.size[2] {
		return -1
	}
	return z*g.frame.plane + col
}

// transportCellFlags 职责：同时返回原格点的阻塞与预留位；使用：整数或分数搜索的已取整格点；边界：真实预留所有者仍由原映射判定。
func (env *transportEnvironment) transportCellFlags(cell vector) byte {
	if env.cellGrid != nil {
		if i := env.cellGrid.slot(cell); i >= 0 {
			return env.cellGrid.cells[i]
		}
	}
	flags := byte(0)
	if env.blocked[cell] {
		flags |= routeCellBlocked
	}
	if len(env.reserved[cell]) != 0 {
		flags |= routeCellReserved
	}
	return flags
}

// setTransportCellBlocked 职责：同步登记整点阻塞及稠密视图；使用：已提交带和临时前后缀；边界：保留原映射的存在性语义供试探恢复。
func (env *transportEnvironment) setTransportCellBlocked(cell vector, blocked bool) {
	env.blocked[cell] = blocked
	if env.cellGrid != nil {
		if i := env.cellGrid.slot(cell); i >= 0 {
			if blocked {
				env.cellGrid.cells[i] |= routeCellBlocked
			} else {
				env.cellGrid.cells[i] &^= routeCellBlocked
			}
		}
	}
}

// removeTransportCellBlock 职责：撤销试探时新增的原映射键；使用：临时占位恢复；边界：仅移除当前格点的阻塞位。
func (env *transportEnvironment) removeTransportCellBlock(cell vector) {
	env.setTransportCellBlocked(cell, false)
	delete(env.blocked, cell)
}

// addTransportBeltColumn 职责：登记真实新路段可沿用的走廊列；使用：路线提交后；边界：维持原走廊开关和取整数列定义。
func (env *transportEnvironment) addTransportBeltColumn(column [2]int) {
	env.beltCorridors[column] = true
	if env.cellGrid != nil {
		if i := env.cellGrid.column(column[0], column[1]); i >= 0 {
			env.cellGrid.cells[i] |= routeCellCorridor
		}
	}
}

// isTransportBeltColumn 职责：查询原走廊列；使用：整数邻段软代价；边界：不参与几何或预算。
func (env *transportEnvironment) isTransportBeltColumn(x, y int) bool {
	if env.cellGrid != nil {
		if i := env.cellGrid.column(x, y); i >= 0 {
			return env.cellGrid.cells[i]&routeCellCorridor != 0
		}
	}
	return env.beltCorridors[[2]int{x, y}]
}
