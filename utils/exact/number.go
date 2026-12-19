package exact

// 文件职责：定义跨模块共享的金融级无损有理数契约 Rational（最简分数与规范十进制文本）及其严格词法解析、格式化与防篡改校验。
// 使用：由 helper/quant、helper/transport、helper/factory、helper/blueprint 等所有涉及物料/运力/功耗/成本计算的模块统一导入。
// 边界：仅依赖 Go 标准库，禁止导入任何业务包；强制限制外部文本长度、存储位数、指数与二进制位宽，防止畸形输入导致大数膨胀。

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// 精确数值安全与格式边界常量组：统一约束外部手输文本、内部已序列化最简分数文本及二进制位宽，确保全链路可无损往返且不会耗尽内存。
const (
	// MaxTextLength 职责：限制单次外部请求输入的精确十进制或分数文本最大字符数；使用：ParseRat 入口校验；边界：超过即拒绝请求。
	MaxTextLength = 256
	// MaxStoredDigits 职责：限制已序列化最简分数分子或分母的最大十进制位数；使用：ParseRational 回读校验；边界：对齐 8192 位二进制上限（8192*log10(2)≈2466），保障引擎自身合法输出皆可无损回读。
	MaxStoredDigits = 2600
	// MaxExponent 职责：限制科学计数法指数绝对值上限；使用：ParseRatWithMaxLen 预检；边界：避免大指数构造超大 big.Int。
	MaxExponent = 100
	// MaxBitLen 职责：限制所有输入与中间有理数分子分母的最大二进制位宽；使用：BitLenOK 与运算边界核验；边界：超过即拒绝或终止求解。
	MaxBitLen = 8192
	// DecimalDisplayScale 职责：定义无限循环小数默认展示的四舍五入十进制位数；使用：FromRat 构造 Decimal 展示字段；边界：仅用于展示与一致性核对，无损计算始终读取分子分母。
	DecimalDisplayScale = 18
	// MaxTerminatingDecimalScale 职责：定义有限十进制小数完整无损展开的最大小数位数；使用：FormatDecimal；边界：超过此位数退回高精度 Half-Up 舍入文本。
	MaxTerminatingDecimalScale = 36
)

// Rational 职责：以最简分数分子、正分母与规范十进制文本承载跨层无损精确数值；使用：JSON 序列化、Wails DTO 与跨包精确交接；边界：分母恒为正整数且已约分，精确比较必须以分子分母为准而非二进制浮点。
type Rational struct {
	// Numerator 职责：保存已约分最简分数的十进制整数分子；使用：无损分数重建与精确比对；边界：允许零与负整数，不含空白。
	Numerator string `json:"numerator"`
	// Denominator 职责：保存已约分最简分数的十进制正整数分母；使用：无损分数重建与精确比对；边界：恒为大于零的整数，零值固定为 "1"。
	Denominator string `json:"denominator"`
	// Decimal 职责：保存有限精确十进制或高精度舍入十进制文本；使用：界面展示、日志与防篡改校验；边界：无限循环小数时仅作展示，不可替代分子分母做守恒计算。
	Decimal string `json:"decimal"`
}

// BitLenOK 职责：检查有理数分子分母位宽是否均在安全上限内；使用：入参校验、单纯形枢轴与拆路份额安全检查；边界：nil 视为 0（合法）。
func BitLenOK(r *big.Rat) bool {
	if r == nil {
		return true
	}
	return r.Num().BitLen() <= MaxBitLen && r.Denom().BitLen() <= MaxBitLen
}

// CheckBitLen 职责：校验有理数位宽未越界并返回明确错误；使用：拆份或迭代后的边界防线；边界：越界不截断，直接返回错误。
func CheckBitLen(r *big.Rat) error {
	if !BitLenOK(r) {
		return fmt.Errorf("精确数值位宽超出 %d 位限制", MaxBitLen)
	}
	return nil
}

// IsFiniteFloat 职责：判定 float64 是否为有限实数；使用：DTO 兼容边界与外部浮点入参校验；边界：NaN 与 ±Inf 返回 false。
func IsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// FromFloat 职责：按最短往返十进制文本将有限 float64 转换为精确有理数；使用：兼容历史浮点请求、旧快照和未带精确文本的外部入参；边界：NaN/Inf 直接返回错误，消除二进制尾数噪声。
func FromFloat(value float64) (*big.Rat, error) {
	if !IsFiniteFloat(value) {
		return nil, fmt.Errorf("数值必须为有限数")
	}
	if value == 0 {
		return Zero(), nil
	}
	text := strconv.FormatFloat(value, 'g', -1, 64)
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, fmt.Errorf("无法解析有限数值: %s", text)
	}
	if !BitLenOK(r) {
		return nil, fmt.Errorf("解析后的精确数值位宽超出限制")
	}
	return r, nil
}

// FloatMatches 职责：校验兼容 float64 投影是否与权威精确有理数一致（允许最多 1 ULP 的 JSON/往返舍入）；使用：新精确快照防篡改校验；边界：拒绝非有限值与任何超过 1 ULP 的偏移，特别处理 ±MaxFloat64 有限边界。
func FloatMatches(actual float64, r *big.Rat) bool {
	if !IsFiniteFloat(actual) {
		return false
	}
	expected := Float64(r)
	if !IsFiniteFloat(expected) {
		return false
	}
	if actual == expected {
		return true
	}
	absExp := math.Abs(expected)
	if absExp == 0 {
		return false
	}
	var ulp float64
	if absExp == math.MaxFloat64 {
		// 最大有限浮点处向正无穷步进会得到 +Inf，须向零方向取有限 ULP。
		ulp = absExp - math.Nextafter(absExp, 0)
	} else {
		ulp = math.Nextafter(absExp, math.Inf(1)) - absExp
	}
	return math.Abs(actual-expected) <= ulp
}

// isASCIIDigits 职责：校验字符串为非空纯 ASCII 十进制数字；使用：严格词法解析；边界：不接受符号、空白、下划线或进制前缀。
func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseRat 职责：按严格十进制语法解析外部请求整数、小数、十进制科学计数法或十进制分数为无损有理数；使用：外部输入与配置解析；边界：限长 MaxTextLength，拒绝二进制指数（如 1p2）、前缀、下划线、超大指数与零分母。
func ParseRat(text string) (*big.Rat, error) {
	return ParseRatWithMaxLen(text, MaxTextLength)
}

// ParseRatWithMaxLen 职责：在指定最大字符数限制内按严格十进制语法解析无损有理数；使用：区分外部文本输入与已序列化规范结果回放；边界：解析结果始终受 MaxBitLen 约束。
func ParseRatWithMaxLen(text string, maxLen int) (*big.Rat, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, fmt.Errorf("精确数值文本不能为空")
	}
	if len(trimmed) > maxLen {
		return nil, fmt.Errorf("精确数值文本长度超出限制")
	}
	neg := false
	body := trimmed
	switch body[0] {
	case '+':
		body = body[1:]
	case '-':
		neg = true
		body = body[1:]
	}
	if body == "" {
		return nil, fmt.Errorf("精确数值格式无效: %s", trimmed)
	}

	var r *big.Rat
	if slash := strings.IndexByte(body, '/'); slash >= 0 {
		numStr := body[:slash]
		denStr := body[slash+1:]
		if !isASCIIDigits(numStr) || !isASCIIDigits(denStr) {
			return nil, fmt.Errorf("精确分数格式无效: %s", trimmed)
		}
		num, ok1 := new(big.Int).SetString(numStr, 10)
		den, ok2 := new(big.Int).SetString(denStr, 10)
		if !ok1 || !ok2 || den.Sign() <= 0 {
			return nil, fmt.Errorf("精确分数的分子或分母无效: %s", trimmed)
		}
		r = new(big.Rat).SetFrac(num, den)
	} else {
		// 仅接受十进制整数、小数与十进制指数 [eE]，显式禁止十六进制/二进制指数 [pP] 等非十进制语法。
		mantissa := body
		expVal := 0
		if eIdx := strings.IndexAny(body, "eE"); eIdx >= 0 {
			mantissa = body[:eIdx]
			expStr := body[eIdx+1:]
			if expStr == "" {
				return nil, fmt.Errorf("精确数值指数格式无效: %s", trimmed)
			}
			expNeg := false
			switch expStr[0] {
			case '+':
				expStr = expStr[1:]
			case '-':
				expNeg = true
				expStr = expStr[1:]
			}
			if !isASCIIDigits(expStr) {
				return nil, fmt.Errorf("精确数值指数格式无效: %s", trimmed)
			}
			parsedExp, err := strconv.Atoi(expStr)
			if err != nil || parsedExp > MaxExponent {
				return nil, fmt.Errorf("精确数值指数超出允许范围: %s", trimmed)
			}
			if expNeg {
				expVal = -parsedExp
			} else {
				expVal = parsedExp
			}
		}
		intPart, fracPart := mantissa, ""
		if dot := strings.IndexByte(mantissa, '.'); dot >= 0 {
			intPart = mantissa[:dot]
			fracPart = mantissa[dot+1:]
			if strings.IndexByte(fracPart, '.') >= 0 {
				return nil, fmt.Errorf("精确数值格式无效: %s", trimmed)
			}
		}
		if (intPart != "" && !isASCIIDigits(intPart)) || (fracPart != "" && !isASCIIDigits(fracPart)) || (intPart == "" && fracPart == "") {
			return nil, fmt.Errorf("精确数值格式无效: %s", trimmed)
		}
		digits := intPart + fracPart
		mantInt, ok := new(big.Int).SetString(digits, 10)
		if !ok {
			return nil, fmt.Errorf("精确数值格式无效: %s", trimmed)
		}
		if mantInt.Sign() == 0 {
			return Zero(), nil
		}
		totalExp := expVal - len(fracPart)
		if totalExp >= 0 {
			scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(totalExp)), nil)
			r = new(big.Rat).SetInt(new(big.Int).Mul(mantInt, scale))
		} else {
			scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-totalExp)), nil)
			r = new(big.Rat).SetFrac(mantInt, scale)
		}
	}
	if neg && r.Sign() != 0 {
		r.Neg(r)
	}
	if !BitLenOK(r) {
		return nil, fmt.Errorf("精确数值位宽超出限制")
	}
	return r, nil
}

// ParseOptionalText 职责：优先按严格十进制解析精确文本，空文本时回退解析有限 float64；使用：双通道请求入参解析；边界：精确文本非空且格式错误时直接报错，不静默回退。
func ParseOptionalText(exactText string, fallback float64) (*big.Rat, error) {
	if strings.TrimSpace(exactText) != "" {
		return ParseRat(exactText)
	}
	return FromFloat(fallback)
}

// ParseRational 职责：将 Rational 还原为规范 *big.Rat 并验证最简分数与十进制一致性；使用：快照回读、流图重建、蓝图与统计校验；边界：分母非正、未约分、字长或位宽越界、或 Decimal 与分子分母不一致均报错。
func ParseRational(e *Rational) (*big.Rat, error) {
	if e == nil {
		return nil, fmt.Errorf("缺少精确数值对象")
	}
	numText := strings.TrimSpace(e.Numerator)
	denText := strings.TrimSpace(e.Denominator)
	if numText == "" || denText == "" || len(numText) > MaxStoredDigits || len(denText) > MaxStoredDigits {
		return nil, fmt.Errorf("精确分数字段无效")
	}
	numBody := numText
	if numBody[0] == '-' {
		numBody = numBody[1:]
	}
	if !isASCIIDigits(numBody) || !isASCIIDigits(denText) {
		return nil, fmt.Errorf("精确分数的分子或正分母格式无效")
	}
	num, ok1 := new(big.Int).SetString(numText, 10)
	den, ok2 := new(big.Int).SetString(denText, 10)
	if !ok1 || !ok2 || den.Sign() <= 0 {
		return nil, fmt.Errorf("精确分数的分子或正分母格式无效")
	}
	r := new(big.Rat).SetFrac(num, den)
	if !BitLenOK(r) {
		return nil, fmt.Errorf("精确分数位宽超出限制")
	}
	if r.Num().String() != numText || r.Denom().String() != denText {
		return nil, fmt.Errorf("精确分数必须为规范约分形式")
	}
	if dec := strings.TrimSpace(e.Decimal); dec != "" && dec != FormatDecimal(r, DecimalDisplayScale) {
		return nil, fmt.Errorf("精确数值的十进制文本与分子分母不一致")
	}
	return r, nil
}

// ParseRationalWithFloat 职责：校验 Rational 规范性并核对其与兼容 float64 投影一致；使用：新精确快照防篡改读取边界；边界：任一项不一致立即报错。
func ParseRationalWithFloat(e *Rational, compat float64) (*big.Rat, error) {
	r, err := ParseRational(e)
	if err != nil {
		return nil, err
	}
	if !FloatMatches(compat, r) {
		return nil, fmt.Errorf("精确数值与兼容浮点字段不一致")
	}
	return r, nil
}

// ParseRationalInput 职责：优先按防篡改规则读取 Rational，缺失时回退解析有限 float64；使用：兼容新旧快照的消费端；边界：Rational 非 nil 且与浮点冲突时直接失败。
func ParseRationalInput(e *Rational, fallback float64) (*big.Rat, error) {
	if e != nil {
		return ParseRationalWithFloat(e, fallback)
	}
	return FromFloat(fallback)
}

// FromRat 职责：将 *big.Rat 封装为规范约分的 Rational；使用：各层 DTO 输出构造；边界：nil 视为 0/1，不修改入参。
func FromRat(r *big.Rat) *Rational {
	v := Clone(r)
	return &Rational{
		Numerator:   v.Num().String(),
		Denominator: v.Denom().String(),
		Decimal:     FormatDecimal(v, DecimalDisplayScale),
	}
}

// FromRatChecked 职责：校验有理数位宽与有限浮点投影后再封装为 Rational 与兼容 float64；使用：对外 DTO 统一投影入口；边界：位宽越界或投影溢出为 Inf/NaN 时返回错误。
func FromRatChecked(r *big.Rat) (*Rational, float64, error) {
	v := Clone(r)
	if err := CheckBitLen(v); err != nil {
		return nil, 0, err
	}
	f, err := Float64Checked(v)
	if err != nil {
		return nil, 0, err
	}
	return FromRat(v), f, nil
}

// CloneRational 职责：深拷贝 Rational 指针，切断快照与候选间的共享引用；使用：终检冻结克隆器与不可变 DTO 复制；边界：nil 返回 nil。
func CloneRational(e *Rational) *Rational {
	if e == nil {
		return nil
	}
	cp := *e
	return &cp
}

// EqualRational 职责：按值比较两个 Rational 是否完全相等（避免直接比较指针地址）；使用：结构体相等核对与缓存比较；边界：均 nil 返回 true，仅一侧 nil 返回 false。
func EqualRational(a, b *Rational) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Numerator == b.Numerator && a.Denominator == b.Denominator && a.Decimal == b.Decimal
}

// CanonicalKey 职责：生成不依赖浮点位模式的规范最简分数键（形如 "num/den"）；使用：缓存键、哈希摘要与整行匹配 map 键；边界：nil 与 0 均返回 "0/1"。
func CanonicalKey(r *big.Rat) string {
	if r == nil || r.Sign() == 0 {
		return "0/1"
	}
	return r.Num().String() + "/" + r.Denom().String()
}

// FormatDecimal 职责：把有理数格式化为无损有限十进制或 Half-Up 高精度十进制文本；使用：Rational.Decimal 与精确诊断消息；边界：分母仅含因子 2 和 5 且小数位不超过 MaxTerminatingDecimalScale 时无损展开，其余四舍五入至 maxScale 位并去尾零。
func FormatDecimal(r *big.Rat, maxScale int) string {
	if r == nil || r.Sign() == 0 {
		return "0"
	}
	neg := r.Sign() < 0
	abs := Abs(r)
	num := new(big.Int).Set(abs.Num())
	den := new(big.Int).Set(abs.Denom())
	if den.Cmp(big.NewInt(1)) == 0 {
		if neg {
			return "-" + num.String()
		}
		return num.String()
	}
	// 判断是否为有限十进制小数：分母约去全部因子 2 和 5 后若为 1，则可有限展开。
	rem := new(big.Int).Set(den)
	two, five, zero, mod := big.NewInt(2), big.NewInt(5), big.NewInt(0), new(big.Int)
	twos, fives := 0, 0
	for {
		q, m := new(big.Int).QuoRem(rem, two, mod)
		if m.Cmp(zero) != 0 {
			break
		}
		rem = q
		twos++
	}
	for {
		q, m := new(big.Int).QuoRem(rem, five, mod)
		if m.Cmp(zero) != 0 {
			break
		}
		rem = q
		fives++
	}
	scale := maxScale
	if rem.Cmp(big.NewInt(1)) == 0 {
		exactScale := twos
		if fives > exactScale {
			exactScale = fives
		}
		if exactScale <= MaxTerminatingDecimalScale {
			scale = exactScale
		}
	}
	if scale < 0 {
		scale = 0
	}
	pow10 := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	scaled := new(big.Int).Mul(num, pow10)
	q, rRem := new(big.Int).QuoRem(scaled, den, new(big.Int))
	// 金融常用四舍五入（Half Up）：2 * rem >= den 时进一。
	if new(big.Int).Lsh(rRem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	digits := q.String()
	var out string
	if scale == 0 {
		out = digits
	} else {
		if len(digits) <= scale {
			digits = strings.Repeat("0", scale-len(digits)+1) + digits
		}
		intPart := digits[:len(digits)-scale]
		fracPart := strings.TrimRight(digits[len(digits)-scale:], "0")
		if fracPart == "" {
			out = intPart
		} else {
			out = intPart + "." + fracPart
		}
	}
	if neg && out != "0" {
		return "-" + out
	}
	return out
}
