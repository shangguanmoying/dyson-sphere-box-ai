package quant

// 文件职责：封装共享 utils/exact 金融级有理数能力供量化求解器及下游蓝图/统计消费端调用，并提供原版喷涂精确系数与台数/速率范围核验。
// 使用：helper/quant 内部运算与 helper/blueprint/build、helper/factory 跨层读取 ExactNumber/ItemRate/FlowEdge 精确值。
// 边界：核心有理数运算全部委托 utils/exact；业务错误统一包装为 Q_E_BAD_REQUEST，不在中间计算中使用 float64。

import (
	"fmt"
	"math/big"
	"strings"

	"DysonSphereBox/utils/exact"
)

// 精确数值安全边界常量组：统一对齐 utils/exact 边界并限定量化业务设备台数上限。
const (
	// maxExactTextLength 职责：限制单个外部请求精确数值文本最大字符数；使用：parseExactRat 入口校验；边界：对齐 exact.MaxTextLength。
	maxExactTextLength = exact.MaxTextLength
	// maxExactStoredDigits 职责：限制已序列化 ExactNumber 分子分母十进制最大位数；使用：ratFromExact 回读校验；边界：对齐 exact.MaxStoredDigits。
	maxExactStoredDigits = exact.MaxStoredDigits
	// maxExactExponent 职责：限制科学计数法指数绝对值上限；使用：parseExactRat 预检；边界：对齐 exact.MaxExponent。
	maxExactExponent = exact.MaxExponent
	// maxExactBitLen 职责：限制输入或中间有理数分子分母最大位宽；使用：输入校验与有理数单纯形保护；边界：对齐 exact.MaxBitLen。
	maxExactBitLen = exact.MaxBitLen
	// exactDecimalDisplayScale 职责：定义无限循环小数展示时的十进制四舍五入精度位数；使用：formatExactDecimal；边界：对齐 exact.DecimalDisplayScale。
	exactDecimalDisplayScale = exact.DecimalDisplayScale
	// maxTerminatingDecimalScale 职责：定义有限小数完整精确输出的最大小数位数；使用：formatExactDecimal；边界：对齐 exact.MaxTerminatingDecimalScale。
	maxTerminatingDecimalScale = exact.MaxTerminatingDecimalScale
	// maxAllowedMachineCount 职责：限制单条产线允许的最大整数机器数；使用：ceilMachineCount 与锁定台数校验；边界：超过 100 万台报错。
	maxAllowedMachineCount = 1000000
)

// ratZero 职责：返回新的有理数 0；使用：精确初始化；边界：委托 exact.Zero。
func ratZero() *big.Rat { return exact.Zero() }

// ratOne 职责：返回新的有理数 1；使用：单位系数初始化；边界：委托 exact.One。
func ratOne() *big.Rat { return exact.One() }

// ratInt 职责：从 int64 创建精确有理数；使用：整数常量与原型数量构造；边界：委托 exact.Int。
func ratInt(v int64) *big.Rat { return exact.Int(v) }

// ratClone 职责：深拷贝有理数；使用：防止就地修改污染其他矩阵单元；边界：委托 exact.Clone。
func ratClone(r *big.Rat) *big.Rat { return exact.Clone(r) }

// ratAdd 职责：返回 a + b 的新有理数；使用：精确累加；边界：委托 exact.Add。
func ratAdd(a, b *big.Rat) *big.Rat { return exact.Add(a, b) }

// ratSub 职责：返回 a - b 的新有理数；使用：精确差值；边界：委托 exact.Sub。
func ratSub(a, b *big.Rat) *big.Rat { return exact.Sub(a, b) }

// ratMul 职责：返回 a * b 的新有理数；使用：精确乘法；边界：委托 exact.Mul。
func ratMul(a, b *big.Rat) *big.Rat { return exact.Mul(a, b) }

// ratQuo 职责：返回 a / b 的新有理数；使用：精确除法；边界：调用方须先确保 b 非零。
func ratQuo(a, b *big.Rat) *big.Rat { return exact.MustQuo(a, b) }

// ratNeg 职责：返回 -a 的新有理数；使用：约束翻转与净耗表达；边界：委托 exact.Neg。
func ratNeg(a *big.Rat) *big.Rat { return exact.Neg(a) }

// ratAbs 职责：返回 |a| 的新有理数；使用：残差与大小比较；边界：委托 exact.Abs。
func ratAbs(a *big.Rat) *big.Rat { return exact.Abs(a) }

// ratMin 职责：返回两者中较小的有理数副本；使用：精确流图贪心配对与自循环抵消；边界：委托 exact.Min。
func ratMin(a, b *big.Rat) *big.Rat { return exact.Min(a, b) }

// ratBitLenOk 职责：检查有理数分子分母位宽是否仍在安全阈值内；使用：单纯形枢轴与输入校验；边界：委托 exact.BitLenOK。
func ratBitLenOk(r *big.Rat) bool { return exact.BitLenOK(r) }

// ratFloat64 职责：将精确有理数投影到最近 IEEE-754 float64；使用：最终 DTO 兼容边界；边界：禁止在中间计算链路中调用。
func ratFloat64(r *big.Rat) float64 { return exact.Float64(r) }

// isFiniteFloat 职责：判定 float64 是否为有限实数；使用：DTO 投影与序列化防溢出核验；边界：委托 exact.IsFiniteFloat。
func isFiniteFloat(v float64) bool { return exact.IsFiniteFloat(v) }

// exactFloatMatches 职责：校验兼容 float64 投影是否与权威精确有理数一致（允许最多 1 ULP 舍入）；使用：新精确快照防篡改校验；边界：委托 exact.FloatMatches。
func exactFloatMatches(actual float64, r *big.Rat) bool { return exact.FloatMatches(actual, r) }

// ratFromFloat 职责：按最短往返十进制文本把有限 float64 转为精确有理数；使用：兼容旧浮点请求和 JSON 原型字段；边界：NaN/Inf 包装为 Q_E_BAD_REQUEST。
func ratFromFloat(value float64) (*big.Rat, error) {
	r, err := exact.FromFloat(value)
	if err != nil {
		return nil, qerror("Q_E_BAD_REQUEST", err.Error())
	}
	return r, nil
}

// parseExactRat 职责：按严格十进制语法解析外部请求文本为无损有理数；使用：精确请求入参解析；边界：限长 256 字符并包装 Q_E_BAD_REQUEST。
func parseExactRat(text string) (*big.Rat, error) {
	return parseExactRatWithMaxLen(text, maxExactTextLength)
}

// parseExactRatWithMaxLen 职责：在指定最大文本长度内按严格十进制语法解析无损有理数；使用：区分外部手输文本与已序列化结果回放；边界：包装 Q_E_BAD_REQUEST。
func parseExactRatWithMaxLen(text string, maxLen int) (*big.Rat, error) {
	r, err := exact.ParseRatWithMaxLen(text, maxLen)
	if err != nil {
		return nil, qerror("Q_E_BAD_REQUEST", err.Error())
	}
	return r, nil
}

// parseOptionalExactRat 职责：优先解析精确文本，空文本时回退到有限 float64；使用：双通道入参；边界：文本非空且非法时直接报错。
func parseOptionalExactRat(exactText string, fallback float64) (*big.Rat, error) {
	r, err := exact.ParseOptionalText(exactText, fallback)
	if err != nil {
		return nil, qerror("Q_E_BAD_REQUEST", err.Error())
	}
	return r, nil
}

// parseDriverExactRate 职责：统一解析并核验 Target/FixedSupply/PinnedRecipe 的双无损表示（Exact 与 RateExact）及兼容浮点投影；使用：Solve 请求入口、流图与统计校验；边界：同时携带 Exact 与 RateExact 时强制两者精确相等，strictExact 模式下禁止两者同时缺省或与 RatePerMinute 投影冲突。
func parseDriverExactRate(exactObj *ExactNumber, rateExact string, rateFloat float64, strictExact bool, label string) (*big.Rat, error) {
	rateText := strings.TrimSpace(rateExact)
	if exactObj != nil {
		var r *big.Rat
		var err error
		if strictExact || rateFloat != 0 {
			r, err = ratFromExactWithFloat(exactObj, rateFloat)
		} else {
			r, err = ratFromExact(exactObj)
		}
		if err != nil {
			return nil, err
		}
		if rateText != "" {
			rText, tErr := parseExactRatWithMaxLen(rateText, maxExactStoredDigits*2+2)
			if tErr != nil || rText.Cmp(r) != 0 {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("%s精确对象 Exact 与精确文本 RateExact 不一致", label))
			}
		}
		return r, nil
	}
	if rateText != "" {
		r, err := parseExactRat(rateText)
		if err != nil {
			return nil, err
		}
		if strictExact && !exactFloatMatches(rateFloat, r) {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("%s精确文本 RateExact 与兼容浮点字段不一致", label))
		}
		return r, nil
	}
	if strictExact {
		return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("%s缺少精确速率字段", label))
	}
	return ratFromFloat(rateFloat)
}

// parseTargetExactRate 职责：统一解析并核验 Target 的双无损表示（Exact 与 RateExact）及兼容浮点投影；使用：Solve 请求入口、流图与统计校验；边界：委托 parseDriverExactRate。
func parseTargetExactRate(t Target, strictExact bool) (*big.Rat, error) {
	return parseDriverExactRate(t.Exact, t.RateExact, t.RatePerMinute, strictExact, "目标")
}

// parseExactNumberInput 职责：优先使用已提供的 ExactNumber 并核对浮点投影，否则回退解析有限 float64；使用：流图重建与能力复核读取已序列化结果；边界：ExactNumber 非法或与浮点投影冲突时直接报错。
func parseExactNumberInput(e *ExactNumber, fallback float64) (*big.Rat, error) {
	if e != nil {
		return ratFromExactWithFloat(e, fallback)
	}
	return ratFromFloat(fallback)
}

// ratFromExactWithFloat 职责：校验 ExactNumber 规范性并核对其与兼容 float64 投影一致；使用：新精确快照反序列化与防篡改边界；边界：任一项不一致立即报错。
func ratFromExactWithFloat(e *ExactNumber, compat float64) (*big.Rat, error) {
	r, err := exact.ParseRationalWithFloat((*exact.Rational)(e), compat)
	if err != nil {
		return nil, qerror("Q_E_BAD_REQUEST", err.Error())
	}
	return r, nil
}

// ratFromExact 职责：将 ExactNumber 还原为规范 *big.Rat 并验证最简分数与十进制一致性；使用：流图、统计与快照核验；边界：分母非正、未约分、格式非法或 Decimal 不一致均报错。
func ratFromExact(e *ExactNumber) (*big.Rat, error) {
	r, err := exact.ParseRational((*exact.Rational)(e))
	if err != nil {
		return nil, qerror("Q_E_BAD_REQUEST", err.Error())
	}
	return r, nil
}

// exactFromRat 职责：将 *big.Rat 封装为规范约分的 ExactNumber；使用：所有求解输出字段构造；边界：nil 视为 0/1。
func exactFromRat(r *big.Rat) *ExactNumber {
	raw := exact.FromRat(r)
	out := ExactNumber(*raw)
	return &out
}

// formatExactDecimal 职责：把有理数格式化为无损有限十进制或半进高精度十进制文本；使用：ExactNumber.Decimal 及诊断消息；边界：委托 exact.FormatDecimal。
func formatExactDecimal(r *big.Rat, maxScale int) string {
	return exact.FormatDecimal(r, maxScale)
}

// =============== 跨包导出精确桥接工具 ===============
// 职责：供 helper/blueprint/build、helper/factory 等下游包统一读写 ExactNumber、ItemRate 与 FlowEdge，避免各包重复解析或误用指针相等比较。
// 边界：所有导出函数均为纯无副作用值转换或校验，不修改入参。

// ToExactNumber 职责：将 *big.Rat 封装为规范约分的 *ExactNumber；使用：蓝图诊断 DTO 与反算输出构造；边界：nil 视为 0/1。
func ToExactNumber(r *big.Rat) *ExactNumber { return exactFromRat(r) }

// ToExactNumberChecked 职责：校验有理数位宽与有限浮点投影后返回 *ExactNumber 与兼容 float64；使用：蓝图所有报告统一投影出口；边界：溢出或位宽超限返回错误。
func ToExactNumberChecked(r *big.Rat) (*ExactNumber, float64, error) {
	raw, f, err := exact.FromRatChecked(r)
	if err != nil {
		return nil, 0, qerror("Q_E_BAD_REQUEST", err.Error())
	}
	out := ExactNumber(*raw)
	return &out, f, nil
}

// ParseExactNumber 职责：将 *ExactNumber 严格校验并还原为 *big.Rat；使用：蓝图与测试读取无损字段；边界：非法或未约分返回错误。
func ParseExactNumber(e *ExactNumber) (*big.Rat, error) { return ratFromExact(e) }

// ParseExactNumberWithFloat 职责：校验 *ExactNumber 并核对其与兼容 float64 投影一致；使用：精确快照防篡改读取；边界：不一致返回错误。
func ParseExactNumberWithFloat(e *ExactNumber, compat float64) (*big.Rat, error) {
	return ratFromExactWithFloat(e, compat)
}

// ParseExactNumberInput 职责：优先校验读取 *ExactNumber，缺失时回退有限 float64；使用：兼容纯旧快照的消费端；边界：ExactNumber 非法或与浮点冲突时报错。
func ParseExactNumberInput(e *ExactNumber, fallback float64) (*big.Rat, error) {
	return parseExactNumberInput(e, fallback)
}

// CloneExactNumber 职责：深拷贝 *ExactNumber 指针；使用：蓝图终检冻结克隆器与不可变副本复制；边界：nil 返回 nil。
func CloneExactNumber(e *ExactNumber) *ExactNumber {
	if e == nil {
		return nil
	}
	cp := *e
	return &cp
}

// EqualExactNumber 职责：按值比较两个 *ExactNumber（不比较指针地址）；使用：跨克隆/序列化结构体比对；边界：同为 nil 返回 true。
func EqualExactNumber(a, b *ExactNumber) bool {
	return exact.EqualRational((*exact.Rational)(a), (*exact.Rational)(b))
}

// ItemRateExact 职责：读取 ItemRate 的精确每分钟速率（有 Exact 时防篡改核验，否则从有限浮点恢复）；使用：蓝图消费端读取物料列表；边界：非法或负值时由调用方决定是否拒绝。
func ItemRateExact(r ItemRate) (*big.Rat, error) {
	return parseExactNumberInput(r.Exact, r.RatePerMinute)
}

// NewItemRate 职责：由物品编号、名称与精确速率构造 ItemRate；使用：反算、测试及规范化结果组装；边界：withExact 为 false 时剥离 Exact 字段以保持旧快照身份。
func NewItemRate(itemID int, name string, rate *big.Rat, withExact bool) ItemRate {
	v := exact.Clone(rate)
	out := ItemRate{
		ItemID:        itemID,
		Name:          name,
		RatePerMinute: exact.Float64(v),
	}
	if withExact {
		out.Exact = exactFromRat(v)
	}
	return out
}

// FlowEdgeExactRate 职责：读取规范流边的精确每分钟流量（优先校验 Exact 与 RatePerMinute 一致）；使用：蓝图所有行/塔/总线/超密度分配器与证明器；边界：非正或不一致返回错误。
func FlowEdgeExactRate(edge FlowEdge) (*big.Rat, error) {
	r, err := parseExactNumberInput(edge.Exact, edge.RatePerMinute)
	if err != nil {
		return nil, err
	}
	if !exact.IsPositive(r) {
		return nil, qerror("Q_E_FLOW", fmt.Sprintf("规范边 %s 流量必须为正数", edge.ID))
	}
	return r, nil
}

// EqualFlowEdge 职责：比较规范物料边的语义和精确流量；使用：蓝图终检在快照往返后核对份额；边界：同物品、同端点的边仍须匹配消费等级及顺位。
func EqualFlowEdge(a, b FlowEdge) bool {
	if a.ID != b.ID || a.ItemID != b.ItemID || a.SourceNodeID != b.SourceNodeID || a.TargetNodeID != b.TargetNodeID ||
		a.FlowKind != b.FlowKind || a.ConsumptionTier != b.ConsumptionTier || a.ConsumptionOrder != b.ConsumptionOrder {
		return false
	}
	ra, errA := parseExactNumberInput(a.Exact, a.RatePerMinute)
	rb, errB := parseExactNumberInput(b.Exact, b.RatePerMinute)
	if errA != nil || errB != nil {
		return false
	}
	return exact.Equal(ra, rb)
}

// ResultHasAnyExact 职责：判定整份量化快照是否属于携带精确字段的新快照；使用：蓝图消费端区分精确快照与纯旧快照（不得仅凭单条 FlowEdge.Exact 判定）；边界：纯只读检查。
func ResultHasAnyExact(plan Result) bool { return resultHasAnyExact(plan) }

// ProductionHasAnyExact 职责：判定单条产线快照是否包含任意精确字段；使用：产线级别精度身份识别；边界：纯只读检查。
func ProductionHasAnyExact(p Production) bool { return productionHasAnyExact(p) }

// ceilMachineCount 职责：对正有理数精确台数执行无损整数向上取整；使用：Solve 机器数计算；边界：不经过 float64，超过 100 万台或非正值报错。
func ceilMachineCount(val *big.Rat) (int, error) {
	if val == nil || val.Sign() <= 0 {
		return 0, qerror("Q_E_BAD_REQUEST", "设备精确台数必须为正数")
	}
	n, err := exact.CeilIntBounded(val, maxAllowedMachineCount)
	if err != nil {
		return 0, qerror("Q_E_BAD_REQUEST", "单条产线机器数超过 100 万，请拆分目标")
	}
	if n <= 0 {
		return 1, nil
	}
	return n, nil
}

// exactEffects 职责：按精确分数返回原版增产点数的额外产出、加速与功耗倍率；使用：配方事实、成本及功率计算；边界：0 点全为 1，1/2/4 点采用原版精确分母。
func exactEffects(points int) (increase, speed, power *big.Rat) {
	if points == 0 {
		return ratOne(), ratOne(), ratOne()
	}
	if points == 1 {
		return big.NewRat(9, 8), big.NewRat(5, 4), big.NewRat(13, 10)
	}
	return big.NewRat(int64(46+points), 40), big.NewRat(int64(4+points), 4), big.NewRat(int64(9+4*points), 10)
}

// exactSprayCost 职责：返回未自喷原版增产剂的物品编号、名称与每件原料消耗的精确分数；使用：配方事实构建；边界：仅支持 1、2、4 点档位，缺失原型立即报错。
func exactSprayCost(d *Dataset, points int) (int, string, *big.Rat, error) {
	var id int
	var times int64
	switch points {
	case 1:
		id, times = 1141, 12
	case 2:
		id, times = 1142, 24
	case 4:
		id, times = 1143, 60
	default:
		return 0, "", nil, qerror("Q_E_BAD_REQUEST", "当前数据集没有对应点数的增产剂，支持 1、2、4 点")
	}
	item, ok := d.ByID[id]
	if !ok {
		return 0, "", nil, qerror("Q_E_BAD_REQUEST", "数据集缺少增产剂")
	}
	return item.ID, item.Name, big.NewRat(1, times), nil
}

// exactRateLimitCheck 职责：校验用户输入的正速率或零速率是否在允许有界范围内；使用：目标、定量供给与锁定校验；边界：上限为 10 亿每分钟，不放行负值。
func exactRateLimitCheck(rate *big.Rat, allowZero bool, label string) error {
	if rate == nil {
		return qerror("Q_E_BAD_REQUEST", fmt.Sprintf("%s 不能为空", label))
	}
	if allowZero {
		if rate.Sign() < 0 {
			return qerror("Q_E_BAD_REQUEST", fmt.Sprintf("%s 不能为负数", label))
		}
	} else if rate.Sign() <= 0 {
		return qerror("Q_E_BAD_REQUEST", fmt.Sprintf("%s 必须为正数", label))
	}
	if rate.Cmp(ratInt(1000000000)) > 0 {
		return qerror("Q_E_BAD_REQUEST", fmt.Sprintf("%s 不能超过 10 亿", label))
	}
	return nil
}

// itemRateFromRat 职责：由物品编号、名称与精确速率构造兼容与无损并存的 ItemRate；使用：产线流、外供与剩余输出；边界：仅在最终 DTO 组装时调用 ratFloat64。
func itemRateFromRat(d *Dataset, itemID int, rate *big.Rat) ItemRate {
	return NewItemRate(itemID, d.ByID[itemID].Name, rate, true)
}
