package build

// 文件职责：检查规则的独占编码文档是否与定稿内容一致。
// 使用：签发单项规则证明前；边界：由定稿正式摘要绑定内容，逐值核对保留顺序、参数和坐标位模式。

import (
	"math"
	"reflect"
	"slices"

	"DysonSphereBox/helper/blueprint"
)

// sameRuleDocument 职责：快速比较大量编码建筑及其余文档字段；使用：规则执行后的独占文档；边界：区分空数组和缺失数组，保留建筑数组顺序。
func sameRuleDocument(left, right blueprint.Document) bool {
	leftBuildings, rightBuildings := left.Buildings, right.Buildings
	left.Buildings, right.Buildings = nil, nil
	return (leftBuildings == nil) == (rightBuildings == nil) &&
		slices.EqualFunc(leftBuildings, rightBuildings, sameRuleBuilding) &&
		reflect.DeepEqual(left, right)
}

// sameRuleBuilding 职责：核对单个编码建筑的全部已定义字段；使用：文档批量比较；边界：浮点比较保留负零，参数和未知尾部以内容比较。
func sameRuleBuilding(a, b blueprint.Building) bool {
	return a.Num == b.Num && a.RecordLayout == b.RecordLayout && a.Index == b.Index &&
		a.ItemID == b.ItemID && a.ModelIndex == b.ModelIndex && a.AreaIndex == b.AreaIndex &&
		sameRulePoint(a.LocalOffset, b.LocalOffset) && sameRulePoint(a.LocalOffset2, b.LocalOffset2) &&
		math.Float32bits(a.Yaw) == math.Float32bits(b.Yaw) && math.Float32bits(a.Yaw2) == math.Float32bits(b.Yaw2) &&
		math.Float32bits(a.Tilt) == math.Float32bits(b.Tilt) && math.Float32bits(a.Tilt2) == math.Float32bits(b.Tilt2) &&
		math.Float32bits(a.Pitch) == math.Float32bits(b.Pitch) && math.Float32bits(a.Pitch2) == math.Float32bits(b.Pitch2) &&
		a.InputObjIdx == b.InputObjIdx && a.OutputObjIdx == b.OutputObjIdx &&
		a.InputFromSlot == b.InputFromSlot && a.InputToSlot == b.InputToSlot &&
		a.OutputFromSlot == b.OutputFromSlot && a.OutputToSlot == b.OutputToSlot &&
		a.InputOffset == b.InputOffset && a.OutputOffset == b.OutputOffset &&
		a.RecipeID == b.RecipeID && a.FilterID == b.FilterID && a.Content == b.Content &&
		(a.Parameters == nil) == (b.Parameters == nil) && slices.Equal(a.Parameters, b.Parameters) &&
		slices.Equal(a.RawTail, b.RawTail)
}

// sameRulePoint 职责：比较编码首端或次端的三个分量；使用：建筑内容核对；边界：按 IEEE 754 位模式区分包括负零在内的值。
func sameRulePoint(a, b blueprint.Point) bool {
	return math.Float32bits(a.X) == math.Float32bits(b.X) &&
		math.Float32bits(a.Y) == math.Float32bits(b.Y) &&
		math.Float32bits(a.Z) == math.Float32bits(b.Z)
}
