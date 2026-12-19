package quant

// 文件职责：实现全链路无损有理数两阶段单纯形求解器，原生支持等式与不等式约束、Bland 严格防循环规则与最优面次级目标；使用：配方级物料平衡求解；边界：零 float64 中间运算，受限于 200 行/列规模、迭代上限、上下文截止与位宽保护。

import (
	"context"
	"fmt"
	"math/big"
	"strings"
)

// lpSense 职责：标识线性规划约束行的比较方向；使用：exactLPConstraint；边界：仅支持 >=、<=、== 三种合法语义。
type lpSense int

// 约束方向常量组：消除正反双行拆等式带来的退化与基冗余问题。
const (
	// senseGE 职责：表示左端 >= 右端；使用：物料净产出覆盖需求；边界：无。
	senseGE lpSense = iota
	// senseLE 职责：表示左端 <= 右端；使用：限量配额上界；边界：无。
	senseLE
	// senseEQ 职责：表示左端 == 右端；使用：严格吃满定量供给、零剩余消化与固定守恒行；边界：无。
	senseEQ
)

// exactLPConstraint 职责：描述一条无损线性约束；使用：exactLPSpec；边界：Coeffs 长度必须等于决策变量总数。
type exactLPConstraint struct {
	// name 职责：保存可读约束标签；使用：无解或超限诊断；边界：不参与算法分支。
	name string
	// coeffs 职责：保存各决策变量的精确系数；使用：构建单纯形表与事后复核；边界：不可包含 nil，缺省由调用方补 0。
	coeffs []*big.Rat
	// sense 职责：保存约束方向；使用：标准型松弛/人工变量分配；边界：仅限 senseGE/senseLE/senseEQ。
	sense lpSense
	// rhs 职责：保存右端精确常数；使用：可行性与残差核对；边界：不可为 nil。
	rhs *big.Rat
}

// exactLPSpec 职责：描述一个完整的有理数线性规划问题；使用：solveExactLP；边界：所有决策变量均满足 x_j >= 0。
type exactLPSpec struct {
	// varCount 职责：保存自由决策变量数；使用：规模上限校验与结果提取；边界：不超过 200。
	varCount int
	// constraints 职责：保存所有线性约束；使用：标准型构造与事后全量核验；边界：不超过 200。
	constraints []exactLPConstraint
	// primaryCost 职责：保存主目标函数系数（最小化）；使用：第二阶段主优化；边界：长度等于 varCount。
	primaryCost []*big.Rat
	// secondaryCost 职责：保存可选次级目标函数系数（在主目标最优面上最小化）；使用：消除零成本空转与冗余进口；边界：nil 表示跳过次级优化。
	secondaryCost []*big.Rat
	// sizeDiag 职责：保存物品行、配额行与执行列计数诊断文本；使用：超过 200 行列时返回明确说明；边界：仅用于错误提示。
	sizeDiag string
}

// exactLPResult 职责：承载经原始可行与对偶最优双重复核的无损解；使用：material_solver 回填产线与外供；边界：仅在完全通过复核后返回。
type exactLPResult struct {
	// values 职责：保存各决策变量的精确最优值；使用：产线执行量、外供与剩余回填；边界：全部 >= 0。
	values []*big.Rat
	// primaryObj 职责：保存主目标精确最优值；使用：LPCostExact 合成；边界：未含固定代入常数项。
	primaryObj *big.Rat
}

// exactTableau 职责：维护标准型有理数单纯形表与基索引；使用：solveExactLP 内部两阶段迭代；边界：单次请求内局部存活，不跨请求共享。
type exactTableau struct {
	// rows 职责：保存活动约束矩阵与右端列（最后一列为 RHS）；使用：精确高斯枢轴；边界：每行长度 totalCols+1。
	rows [][]*big.Rat
	// basic 职责：保存各行当前基变量列号；使用：Bland 离基选择与解提取；边界：长度等于 len(rows)。
	basic []int
	// totalCols 职责：保存决策、松弛/剩余及（第一阶段）人工变量总列数；使用：列迭代边界；边界：不含 RHS 列。
	totalCols int
	// artificialStart 职责：保存人工变量起始列号；使用：识别并驱逐第一阶段人工变量；边界：无人工变量时等于 totalCols。
	artificialStart int
	// iterations 职责：累计枢轴次数；使用：防退化死循环上限保护；边界：超过 100000 报错。
	iterations int
	// ctx 职责：传递取消与 5 秒截止；使用：枢轴循环内即时中止；边界：不可为 nil。
	ctx context.Context
}

// maxExactSimplexIterations 职责：限制单次有理数单纯形总枢轴步数；使用：exactTableau.pivot；边界：与旧求解器 100000 步上限对齐。
const maxExactSimplexIterations = 100000

// maxExactLPDimension 职责：限制自由 LP 行数与列数上限；使用：solveExactLP 入口预检；边界：与既有 200 行/列上限一致。
const maxExactLPDimension = 200

// solveExactLP 职责：执行全链路有理数两阶段单纯形与次级目标优化，并做独立原始可行与对偶最优复核；使用：配方级物料平衡；边界：失败不返回近似解。
// 逻辑流：1. 校验 200 行/列上限并处理零变量常量约束 => 2. 归一化非负右端并构造标准型 => 3. 第一阶段驱逐人工变量并剔除冗余零行 => 4. 第二阶段主目标最小化 => 5. 主目标零约化成本面上执行次级目标优化 => 6. 独立复核全部原约束与对偶最优性。
func solveExactLP(ctx context.Context, spec exactLPSpec) (exactLPResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return exactLPResult{}, qerror("Q_E_TIMEOUT", "量化求解超过截止时间")
	}
	n := spec.varCount
	m := len(spec.constraints)
	if n > maxExactLPDimension || m > maxExactLPDimension {
		detail := spec.sizeDiag
		if detail == "" {
			detail = fmt.Sprintf("变量 %d 个，约束 %d 条", n, m)
		}
		return exactLPResult{}, qerror("Q_E_CYCLE_TOO_LARGE", fmt.Sprintf("本次物料平衡超过 200 行列上限（%s），请拆分目标", detail))
	}
	if len(spec.primaryCost) != n {
		return exactLPResult{}, qerror("Q_E_INTERNAL", "主目标成本向量与变量数不匹配")
	}
	if spec.secondaryCost != nil && len(spec.secondaryCost) != n {
		return exactLPResult{}, qerror("Q_E_INTERNAL", "次级目标成本向量与变量数不匹配")
	}

	// 零自由变量时仍须逐条核对全部常量等式与不等式，绝不直接放行矛盾约束。
	if n == 0 {
		for _, c := range spec.constraints {
			if !checkExactConstraint([]*big.Rat{}, c) {
				return exactLPResult{}, qerror("Q_E_INFEASIBLE", fmt.Sprintf("固定约束冲突，无法满足 %s", c.name))
			}
		}
		return exactLPResult{values: []*big.Rat{}, primaryObj: ratZero()}, nil
	}

	// 归一化所有约束，使右端恒满足 rhs >= 0。
	norm := make([]exactLPConstraint, m)
	slackCount := 0
	artCount := 0
	for i, c := range spec.constraints {
		if len(c.coeffs) != n {
			return exactLPResult{}, qerror("Q_E_INTERNAL", "约束系数长度与变量数不匹配")
		}
		coeffs := make([]*big.Rat, n)
		rhs := ratClone(c.rhs)
		sense := c.sense
		negate := rhs.Sign() < 0
		if negate {
			rhs = ratNeg(rhs)
			if sense == senseGE {
				sense = senseLE
			} else if sense == senseLE {
				sense = senseGE
			}
		}
		// 对右端为 0 的 >= 约束，整体取负化为 <= 0，可直接获得值为 0 的天然松弛基变量，减少人工列。
		if sense == senseGE && rhs.Sign() == 0 {
			negate = !negate
			sense = senseLE
		}
		for j := 0; j < n; j++ {
			if negate {
				coeffs[j] = ratNeg(c.coeffs[j])
			} else {
				coeffs[j] = ratClone(c.coeffs[j])
			}
		}
		norm[i] = exactLPConstraint{name: c.name, coeffs: coeffs, sense: sense, rhs: rhs}
		switch sense {
		case senseLE:
			slackCount++
		case senseGE:
			slackCount++
			artCount++
		case senseEQ:
			artCount++
		}
	}

	totalCols := n + slackCount + artCount
	artStart := n + slackCount
	tab := &exactTableau{
		rows:            make([][]*big.Rat, m),
		basic:           make([]int, m),
		totalCols:       totalCols,
		artificialStart: artStart,
		ctx:             ctx,
	}
	nextSlack := n
	nextArt := artStart
	initBasicCol := make([]int, m)
	for i, c := range norm {
		row := make([]*big.Rat, totalCols+1)
		for j := 0; j < totalCols; j++ {
			row[j] = ratZero()
		}
		for j := 0; j < n; j++ {
			row[j] = c.coeffs[j]
		}
		row[totalCols] = c.rhs
		switch c.sense {
		case senseLE:
			row[nextSlack] = ratOne()
			tab.basic[i] = nextSlack
			initBasicCol[i] = nextSlack
			nextSlack++
		case senseGE:
			row[nextSlack] = ratInt(-1)
			nextSlack++
			row[nextArt] = ratOne()
			tab.basic[i] = nextArt
			initBasicCol[i] = nextArt
			nextArt++
		case senseEQ:
			row[nextArt] = ratOne()
			tab.basic[i] = nextArt
			initBasicCol[i] = nextArt
			nextArt++
		}
		tab.rows[i] = row
	}

	// 第一阶段：最小化全部人工变量之和，精确判定可行性；无解时由精确对偶乘子（Farkas 证书）提取真实冲突约束。
	if artCount > 0 {
		phase1Costs := make([]*big.Rat, totalCols)
		for j := 0; j < totalCols; j++ {
			if j >= artStart {
				phase1Costs[j] = ratOne()
			} else {
				phase1Costs[j] = ratZero()
			}
		}
		p1Obj, p1RC, err := tab.optimize(phase1Costs, nil)
		if err != nil {
			return exactLPResult{}, err
		}
		if p1Obj.Sign() > 0 {
			conflicts := extractInfeasibleConstraints(norm, initBasicCol, phase1Costs, p1RC)
			if len(conflicts) > 0 {
				return exactLPResult{}, qerror("Q_E_INFEASIBLE", fmt.Sprintf("选定配方、定量供给或锁定约束无法同时满足（涉及冲突约束：%s）", strings.Join(conflicts, "、")))
			}
			return exactLPResult{}, qerror("Q_E_INFEASIBLE", "选定配方、定量供给或锁定约束无法同时满足")
		}
		// 驱逐零值人工基变量；若整行非人工系数皆为 0 则该约束精确冗余，直接删除。
		if err := tab.eliminateArtificials(); err != nil {
			return exactLPResult{}, err
		}
	}

	// 裁剪人工列进入第二阶段。
	activeCols := artStart
	tab.dropTrailingCols(activeCols)

	// 第二阶段主目标：最小化 primaryCost · x。
	p2Costs := make([]*big.Rat, activeCols)
	for j := 0; j < activeCols; j++ {
		if j < n {
			p2Costs[j] = ratClone(spec.primaryCost[j])
		} else {
			p2Costs[j] = ratZero()
		}
	}
	primaryObj, primaryRC, err := tab.optimize(p2Costs, nil)
	if err != nil {
		return exactLPResult{}, err
	}

	// 第二阶段次级目标：在主目标精确零约化成本最优面上最小化总执行量与外供量，彻底消除零成本空转。
	var secondaryRC []*big.Rat
	if spec.secondaryCost != nil {
		allowed := make([]bool, activeCols)
		for j := 0; j < activeCols; j++ {
			allowed[j] = primaryRC[j].Sign() == 0
		}
		secCosts := make([]*big.Rat, activeCols)
		for j := 0; j < activeCols; j++ {
			if j < n {
				secCosts[j] = ratClone(spec.secondaryCost[j])
			} else {
				secCosts[j] = ratZero()
			}
		}
		_, secondaryRC, err = tab.optimize(secCosts, allowed)
		if err != nil {
			return exactLPResult{}, err
		}
		// 复核主目标在次级优化后保持严格不变且所有约化成本仍非负。
		checkPrimaryObj, checkPrimaryRC := tab.computeObjective(p2Costs)
		if checkPrimaryObj.Cmp(primaryObj) != 0 {
			return exactLPResult{}, qerror("Q_E_INTERNAL", "次级优化偏离了主目标最优值")
		}
		primaryRC = checkPrimaryRC
	}

	// 独立对偶最优性复核：主约化成本须全部 >= 0；最优面上次级约化成本须全部 >= 0。
	for j := 0; j < activeCols; j++ {
		if primaryRC[j].Sign() < 0 {
			return exactLPResult{}, qerror("Q_E_INTERNAL", "有理数单纯形主目标对偶最优性复核未通过")
		}
		if secondaryRC != nil && primaryRC[j].Sign() == 0 && secondaryRC[j].Sign() < 0 {
			return exactLPResult{}, qerror("Q_E_INTERNAL", "有理数单纯形次级目标对偶最优性复核未通过")
		}
	}

	// 提取决策变量精确解。
	values := make([]*big.Rat, n)
	for j := 0; j < n; j++ {
		values[j] = ratZero()
	}
	for i, col := range tab.basic {
		val := tab.rows[i][tab.totalCols]
		if val.Sign() < 0 {
			return exactLPResult{}, qerror("Q_E_INTERNAL", "有理数单纯形解出现负基变量")
		}
		if col >= 0 && col < n {
			values[col] = ratClone(val)
		}
	}

	// 独立原始可行性复核：直接回代到未变形的原始约束中逐条精确核对。
	for _, c := range spec.constraints {
		if !checkExactConstraint(values, c) {
			return exactLPResult{}, qerror("Q_E_INFEASIBLE", fmt.Sprintf("精确回代核验未满足约束: %s", c.name))
		}
	}
	// 独立主目标值核对。
	recomputedObj := ratZero()
	for j := 0; j < n; j++ {
		recomputedObj = ratAdd(recomputedObj, ratMul(spec.primaryCost[j], values[j]))
	}
	if recomputedObj.Cmp(primaryObj) != 0 {
		return exactLPResult{}, qerror("Q_E_INTERNAL", "有理数单纯形目标值回代不一致")
	}
	return exactLPResult{values: values, primaryObj: primaryObj}, nil
}

// computeObjective 职责：按当前基精确计算目标值与全列约化成本；使用：optimize 与最优性复核；边界：不修改单纯形表。
func (t *exactTableau) computeObjective(costs []*big.Rat) (*big.Rat, []*big.Rat) {
	rc := make([]*big.Rat, t.totalCols)
	for j := 0; j < t.totalCols; j++ {
		rc[j] = ratClone(costs[j])
	}
	obj := ratZero()
	for i, bCol := range t.basic {
		cb := costs[bCol]
		if cb.Sign() == 0 {
			continue
		}
		obj = ratAdd(obj, ratMul(cb, t.rows[i][t.totalCols]))
		for j := 0; j < t.totalCols; j++ {
			if t.rows[i][j].Sign() == 0 {
				continue
			}
			rc[j] = ratSub(rc[j], ratMul(cb, t.rows[i][j]))
		}
	}
	return obj, rc
}

// optimize 职责：在给定成本向量与可选允许入基列集合下执行严格 Bland 规则有理数单纯形；使用：solveExactLP 第一、二阶段；边界：遇到无界、超步、取消或位宽超限立即返回错误。
func (t *exactTableau) optimize(costs []*big.Rat, allowed []bool) (*big.Rat, []*big.Rat, error) {
	obj, rc := t.computeObjective(costs)
	for {
		if err := t.ctx.Err(); err != nil {
			return nil, nil, qerror("Q_E_TIMEOUT", "量化求解超过截止时间")
		}
		// 严格 Bland 选列：取最小列号且约化成本严格为负的列。
		enter := -1
		for j := 0; j < t.totalCols; j++ {
			if allowed != nil && !allowed[j] {
				continue
			}
			if rc[j].Sign() < 0 {
				enter = j
				break
			}
		}
		if enter < 0 {
			return obj, rc, nil
		}
		// 严格 Bland 选行：取最小比值 rhs/a_ij，比值精确相等时取基变量索引最小的行。
		leave := -1
		var bestRatio *big.Rat
		for i := range t.rows {
			coeff := t.rows[i][enter]
			if coeff.Sign() <= 0 {
				continue
			}
			ratio := ratQuo(t.rows[i][t.totalCols], coeff)
			if leave < 0 {
				leave = i
				bestRatio = ratio
				continue
			}
			cmp := ratio.Cmp(bestRatio)
			if cmp < 0 || (cmp == 0 && t.basic[i] < t.basic[leave]) {
				leave = i
				bestRatio = ratio
			}
		}
		if leave < 0 {
			return nil, nil, qerror("Q_E_UNBOUNDED", "成本目标无界，请检查配方成本或正增益循环")
		}
		if err := t.pivot(leave, enter); err != nil {
			return nil, nil, err
		}
		// 同步精确更新约化成本与目标值，避免每步 O(mn) 从头重建。
		enterRC := ratClone(rc[enter])
		if enterRC.Sign() != 0 {
			obj = ratAdd(obj, ratMul(enterRC, t.rows[leave][t.totalCols]))
			for j := 0; j < t.totalCols; j++ {
				if t.rows[leave][j].Sign() == 0 {
					continue
				}
				rc[j] = ratSub(rc[j], ratMul(enterRC, t.rows[leave][j]))
				if !ratBitLenOk(rc[j]) {
					return nil, nil, qerror("Q_E_BAD_REQUEST", "有理数约化成本位宽超出限制")
				}
			}
		}
	}
}

// pivot 职责：在指定枢轴位置执行精确有理数高斯消元；使用：optimize 与 eliminateArtificials；边界：步数超限、上下文取消或位宽膨胀即失败。
func (t *exactTableau) pivot(row, col int) error {
	if err := t.ctx.Err(); err != nil {
		return qerror("Q_E_TIMEOUT", "量化求解超过截止时间")
	}
	t.iterations++
	if t.iterations > maxExactSimplexIterations {
		return qerror("Q_E_TIMEOUT", "LP 迭代超过上限")
	}
	piv := ratClone(t.rows[row][col])
	if piv.Sign() == 0 {
		return qerror("Q_E_INTERNAL", "单纯形枢轴为零")
	}
	rhsCol := t.totalCols
	for j := 0; j <= rhsCol; j++ {
		if t.rows[row][j].Sign() != 0 {
			t.rows[row][j].Quo(t.rows[row][j], piv)
			if !ratBitLenOk(t.rows[row][j]) {
				return qerror("Q_E_BAD_REQUEST", "有理数求解位宽超出限制")
			}
		}
	}
	for i := range t.rows {
		if i == row {
			continue
		}
		factor := t.rows[i][col]
		if factor.Sign() == 0 {
			continue
		}
		f := ratClone(factor)
		for j := 0; j <= rhsCol; j++ {
			if t.rows[row][j].Sign() == 0 {
				continue
			}
			prod := new(big.Rat).Mul(f, t.rows[row][j])
			t.rows[i][j].Sub(t.rows[i][j], prod)
			if !ratBitLenOk(t.rows[i][j]) {
				return qerror("Q_E_BAD_REQUEST", "有理数求解位宽超出限制")
			}
		}
		t.rows[i][col] = ratZero()
	}
	t.basic[row] = col
	return nil
}

// eliminateArtificials 职责：在第一阶段目标精确为 0 后换出残留人工基变量，并精确剔除全零冗余行；使用：solveExactLP；边界：若出现非零人工变量则报错。
func (t *exactTableau) eliminateArtificials() error {
	dropped := make([]bool, len(t.rows))
	for i := 0; i < len(t.rows); i++ {
		if t.basic[i] < t.artificialStart {
			continue
		}
		if t.rows[i][t.totalCols].Sign() != 0 {
			return qerror("Q_E_INFEASIBLE", "第一阶段结束仍存在非零人工变量")
		}
		// 寻找同行的任意非零非人工列换入基。
		pivotCol := -1
		for j := 0; j < t.artificialStart; j++ {
			if t.rows[i][j].Sign() != 0 {
				pivotCol = j
				break
			}
		}
		if pivotCol >= 0 {
			if err := t.pivot(i, pivotCol); err != nil {
				return err
			}
		} else {
			// 整行非人工系数与 RHS 皆为 0，数学上精确冗余，标记移除。
			dropped[i] = true
		}
	}
	keepRows := make([][]*big.Rat, 0, len(t.rows))
	keepBasic := make([]int, 0, len(t.basic))
	for i := range t.rows {
		if dropped[i] {
			continue
		}
		keepRows = append(keepRows, t.rows[i])
		keepBasic = append(keepBasic, t.basic[i])
	}
	t.rows = keepRows
	t.basic = keepBasic
	return nil
}

// dropTrailingCols 职责：裁掉第一阶段尾部人工列并保持 RHS 位于最后一列；使用：solveExactLP 阶段切换；边界：仅在全部人工基变量移除后调用。
func (t *exactTableau) dropTrailingCols(newTotalCols int) {
	oldRHS := t.totalCols
	for i := range t.rows {
		next := make([]*big.Rat, newTotalCols+1)
		copy(next[:newTotalCols], t.rows[i][:newTotalCols])
		next[newTotalCols] = t.rows[i][oldRHS]
		t.rows[i] = next
	}
	t.totalCols = newTotalCols
	t.artificialStart = newTotalCols
}

// extractInfeasibleConstraints 职责：利用第一阶段最优表的初始基列约化成本还原精确对偶乘子（Farkas 不可行证书），优先输出非恒等冲突约束名；使用：solveExactLP 无解诊断；边界：最多返回 6 条不重复约束名，零乘子约束绝不误报，恒等零行不会挤占真实矛盾界。
func extractInfeasibleConstraints(norm []exactLPConstraint, initBasicCol []int, phase1Costs []*big.Rat, p1RC []*big.Rat) []string {
	isVacuous := func(c exactLPConstraint) bool {
		if c.rhs != nil && c.rhs.Sign() != 0 {
			return false
		}
		for _, coeff := range c.coeffs {
			if coeff != nil && coeff.Sign() != 0 {
				return false
			}
		}
		return true
	}
	seen := map[string]bool{}
	substantive := []string{}
	vacuous := []string{}
	for i, c := range norm {
		col := initBasicCol[i]
		if col < 0 || col >= len(p1RC) || col >= len(phase1Costs) {
			continue
		}
		// 对偶乘子 pi_i = c_{initBasicCol[i]} - rc_{initBasicCol[i]}；非零代表该行在 Farkas 不可行组合中携带非零权重。
		pi := ratSub(phase1Costs[col], p1RC[col])
		if pi.Sign() == 0 {
			continue
		}
		name := strings.TrimSpace(c.name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if isVacuous(c) {
			vacuous = append(vacuous, name)
		} else {
			substantive = append(substantive, name)
		}
	}
	out := append(substantive, vacuous...)
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// checkExactConstraint 职责：按精确有理数独立核对单条原始约束是否成立；使用：零变量校验与解后复核；边界：不允许任何容差放行。
func checkExactConstraint(values []*big.Rat, c exactLPConstraint) bool {
	lhs := ratZero()
	for j, v := range values {
		if v == nil || v.Sign() == 0 || c.coeffs[j] == nil || c.coeffs[j].Sign() == 0 {
			continue
		}
		lhs = ratAdd(lhs, ratMul(c.coeffs[j], v))
	}
	cmp := lhs.Cmp(c.rhs)
	switch c.sense {
	case senseGE:
		return cmp >= 0
	case senseLE:
		return cmp <= 0
	case senseEQ:
		return cmp == 0
	default:
		return false
	}
}
