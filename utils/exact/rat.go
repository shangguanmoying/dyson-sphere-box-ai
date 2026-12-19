package exact

// 文件职责：提供无副作用的 *big.Rat 精确四则运算、比较、无损向上/向下/四舍五入取整、有界整数转换与无上界最小值工具。
// 使用：全链路量化求解、运力核验、蓝图拆行/拆路、统计汇总共用；所有函数均返回新对象，绝不就地修改入参。
// 边界：仅依赖标准库 math 与 math/big；除数校验、整数范围校验均显式返回错误而非静默截断或使用 float64 哨兵。

import (
	"fmt"
	"math"
	"math/big"
)

// Zero 职责：分配值为 0 的新有理数；使用：累加器与净流初始化；边界：每次返回独立对象，禁止共享可变状态。
func Zero() *big.Rat { return new(big.Rat) }

// One 职责：分配值为 1 的新有理数；使用：单位倍率初始化；边界：每次返回独立对象。
func One() *big.Rat { return big.NewRat(1, 1) }

// Int 职责：从 int64 精确构造有理数；使用：整数设备台数、带速、tick 常量；边界：不经由浮点转换。
func Int(v int64) *big.Rat { return big.NewRat(v, 1) }

// Frac 职责：从分子与正/非零分母精确构造有理数；使用：原版有理数比例（如 3/50000、3/14、9/8）；边界：分母为 0 时由 big.NewRat panic，调用方须确保分母非零。
func Frac(num, den int64) *big.Rat { return big.NewRat(num, den) }

// Clone 职责：深拷贝有理数；使用：避免跨结构共享可变指针；边界：nil 视为 0。
func Clone(r *big.Rat) *big.Rat {
	if r == nil {
		return Zero()
	}
	return new(big.Rat).Set(r)
}

// Add 职责：返回 a + b 的新有理数；使用：精确求和；边界：不修改入参，nil 视为 0。
func Add(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Add(Clone(a), Clone(b))
}

// Sub 职责：返回 a - b 的新有理数；使用：精确差值与余量计算；边界：不修改入参，nil 视为 0。
func Sub(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Sub(Clone(a), Clone(b))
}

// Mul 职责：返回 a * b 的新有理数；使用：精确缩放与利用率折算；边界：不修改入参，nil 视为 0。
func Mul(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Mul(Clone(a), Clone(b))
}

// Quo 职责：安全返回 a / b 的新有理数；使用：需要防除零检查的除法；边界：b 为 nil 或 0 时返回错误而非 panic。
func Quo(a, b *big.Rat) (*big.Rat, error) {
	if b == nil || b.Sign() == 0 {
		return nil, fmt.Errorf("精确除法除数不能为零")
	}
	return new(big.Rat).Quo(Clone(a), Clone(b)), nil
}

// MustQuo 职责：在已确保除数非零时返回 a / b 的新有理数；使用：常数分母或已验正分母除法；边界：b 为零时 panic。
func MustQuo(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Quo(Clone(a), Clone(b))
}

// Neg 职责：返回 -a 的新有理数；使用：净耗翻转；边界：不修改入参，nil 视为 0。
func Neg(a *big.Rat) *big.Rat {
	return new(big.Rat).Neg(Clone(a))
}

// Abs 职责：返回 |a| 的新有理数；使用：差额与残差比较；边界：不修改入参，nil 视为 0。
func Abs(a *big.Rat) *big.Rat {
	return new(big.Rat).Abs(Clone(a))
}

// Cmp 职责：安全比较两个有理数大小（返回 -1/0/+1）；使用：所有零容差顺序与上限判定；边界：nil 视为 0。
func Cmp(a, b *big.Rat) int {
	return Clone(a).Cmp(Clone(b))
}

// Equal 职责：精确判定两个有理数是否相等；使用：零容差守恒与身份校验；边界：nil 视为 0。
func Equal(a, b *big.Rat) bool {
	return Cmp(a, b) == 0
}

// Sign 职责：安全返回有理数符号（-1/0/+1）；使用：分配队列耗尽与正流判断；边界：nil 返回 0。
func Sign(a *big.Rat) int {
	if a == nil {
		return 0
	}
	return a.Sign()
}

// IsPositive 职责：判定有理数是否严格大于 0；使用：正流与正能力检查；边界：nil 返回 false。
func IsPositive(a *big.Rat) bool {
	return Sign(a) > 0
}

// IsNonNegative 职责：判定有理数是否大于等于 0；使用：余额与非负速率检查；边界：nil 返回 true。
func IsNonNegative(a *big.Rat) bool {
	return Sign(a) >= 0
}

// Min 职责：返回两者中较小的新有理数；使用：贪心配对与自循环抵消；边界：nil 视为 0，不修改入参。
func Min(a, b *big.Rat) *big.Rat {
	left, right := Clone(a), Clone(b)
	if left.Cmp(right) <= 0 {
		return left
	}
	return right
}

// Max 职责：返回两者中较大的新有理数；使用：峰值带宽与单机最大需求；边界：nil 视为 0，不修改入参。
func Max(a, b *big.Rat) *big.Rat {
	left, right := Clone(a), Clone(b)
	if left.Cmp(right) >= 0 {
		return left
	}
	return right
}

// MinCap 职责：在可选上界语义下取较小值（nil 表示尚未施加任何上界，替代 math.Inf(1) 哨兵）；使用：逐段路线瓶颈与臂运力汇总；边界：两者均为 nil 返回 nil，仅一方非 nil 返回该方副本。
func MinCap(limit, candidate *big.Rat) *big.Rat {
	if candidate == nil {
		if limit == nil {
			return nil
		}
		return Clone(limit)
	}
	if limit == nil {
		return Clone(candidate)
	}
	return Min(limit, candidate)
}

// Sum 职责：精确累加一组有理数；使用：多份额汇总与端口合并；边界：空切片返回 0，不修改任何入参。
func Sum(values ...*big.Rat) *big.Rat {
	total := Zero()
	for _, v := range values {
		if v != nil && v.Sign() != 0 {
			total.Add(total, v)
		}
	}
	return total
}

// Float64 职责：将精确有理数投影到最近 IEEE-754 float64；使用：仅限最终 DTO 兼容边界或几何评分输出；边界：禁止用于业务守恒、拆路或容量比较。
func Float64(r *big.Rat) float64 {
	if r == nil || r.Sign() == 0 {
		return 0
	}
	v, _ := r.Float64()
	return v
}

// Float64Checked 职责：将有理数投影到 float64 并校验结果为有限数；使用：DTO 输出防溢出保护；边界：溢出为 ±Inf 或 NaN 时返回错误。
func Float64Checked(r *big.Rat) (float64, error) {
	v := Float64(r)
	if !IsFiniteFloat(v) {
		return 0, fmt.Errorf("精确数值超出有限 float64 表示范围")
	}
	return v, nil
}

// CeilInt 职责：对任意有理数执行无损数学向上取整（⌈r⌉）；使用：台数、并行臂数、拆带数、带图标整数标记；边界：纯 big.Int 整除，不经过 float64。
func CeilInt(r *big.Rat) *big.Int {
	if r == nil || r.Sign() == 0 {
		return big.NewInt(0)
	}
	q, rem := new(big.Int).QuoRem(new(big.Int).Set(r.Num()), new(big.Int).Set(r.Denom()), new(big.Int))
	// Go QuoRem 向零截断：正数有正余数时 +1，负数截断本身即向上取整。
	if r.Sign() > 0 && rem.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

// FloorInt 职责：对任意有理数执行无损数学向下取整（⌊r⌋）；使用：单行最大机器数上限、整数容量分组；边界：纯 big.Int 整除，不经过 float64。
func FloorInt(r *big.Rat) *big.Int {
	if r == nil || r.Sign() == 0 {
		return big.NewInt(0)
	}
	q, rem := new(big.Int).QuoRem(new(big.Int).Set(r.Num()), new(big.Int).Set(r.Denom()), new(big.Int))
	// Go QuoRem 向零截断：负数有负余数时 -1，正数截断本身即向下取整。
	if r.Sign() < 0 && rem.Sign() != 0 {
		q.Sub(q, big.NewInt(1))
	}
	return q
}

// RoundHalfAwayFromZeroInt 职责：对任意有理数执行远离零的四舍五入取整（与 Go math.Round 语义精确等价）；使用：流速监测器参数等协议整数编码；边界：纯 big.Int 判定 2*|rem| >= den，无浮点误差。
func RoundHalfAwayFromZeroInt(r *big.Rat) *big.Int {
	if r == nil || r.Sign() == 0 {
		return big.NewInt(0)
	}
	neg := r.Sign() < 0
	abs := Abs(r)
	q, rem := new(big.Int).QuoRem(new(big.Int).Set(abs.Num()), new(big.Int).Set(abs.Denom()), new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(abs.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg && q.Sign() != 0 {
		q.Neg(q)
	}
	return q
}

// CeilIntBounded 职责：对非负有理数向上取整并校验不超过上限 maxVal；使用：台数、lane 数与并行臂数有界转换；边界：负值或超限均报错。
func CeilIntBounded(r *big.Rat, maxVal int64) (int, error) {
	if r == nil || r.Sign() < 0 {
		return 0, fmt.Errorf("向上取整数值不能为负")
	}
	q := CeilInt(r)
	if !q.IsInt64() || q.Int64() > maxVal {
		return 0, fmt.Errorf("向上取整结果超过上限 %d", maxVal)
	}
	return int(q.Int64()), nil
}

// FloorIntBounded 职责：对非负有理数向下取整并在超过 maxVal 时安全截顶为 maxVal；使用：单行机器数上限计算；边界：负值报错，极大合法值安全钳位到 maxVal。
func FloorIntBounded(r *big.Rat, maxVal int64) (int, error) {
	if r == nil || r.Sign() < 0 {
		return 0, fmt.Errorf("向下取整数值不能为负")
	}
	q := FloorInt(r)
	if !q.IsInt64() || q.Int64() > maxVal {
		return int(maxVal), nil
	}
	return int(q.Int64()), nil
}

// CeilInt32 职责：对非负有理数向上取整并校验落在 int32 合法范围内；使用：蓝图传送带图标整数速率编码；边界：负值或超过 math.MaxInt32 报错。
func CeilInt32(r *big.Rat) (int32, error) {
	if r == nil || r.Sign() < 0 {
		return 0, fmt.Errorf("协议整数标记不能为负")
	}
	q := CeilInt(r)
	if !q.IsInt64() || q.Int64() > math.MaxInt32 {
		return 0, fmt.Errorf("协议整数标记超出 int32 上限")
	}
	return int32(q.Int64()), nil
}

// RoundHalfAwayFromZeroInt32 职责：对非负有理数四舍五入取整并校验落在 int32 合法范围内；使用：交付流速监测器 [2] 参数编码；边界：负值或超过 math.MaxInt32 报错。
func RoundHalfAwayFromZeroInt32(r *big.Rat) (int32, error) {
	if r == nil || r.Sign() < 0 {
		return 0, fmt.Errorf("协议监测整数不能为负")
	}
	q := RoundHalfAwayFromZeroInt(r)
	if !q.IsInt64() || q.Int64() > math.MaxInt32 {
		return 0, fmt.Errorf("协议监测整数超出 int32 上限")
	}
	return int32(q.Int64()), nil
}
