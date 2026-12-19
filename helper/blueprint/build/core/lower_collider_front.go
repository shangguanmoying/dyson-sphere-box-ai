package build

// 文件职责：缩短错轴对撞机塔头的纯成品、供剂引线和交错炉区的外廊。

func (b *builder) connectLowerProduct(from, to *placed) {
	b.joinCompactColliderBelts(from, to,
		vector{-3, 8, 2.65}, vector{-8.25, 16, 1.3}, vector{to.a.x + 1, to.a.y, 0})
}

func (b *builder) connectLowerIron(from, to *placed) {
	b.joinCompactColliderBelts(from, to, vector{from.a.x, 10, 0}, vector{to.a.x - 1, to.a.y, 0})
}

func (b *builder) connectLowerOre(from, to *placed) {
	b.joinCompactColliderBelts(from, to, vector{from.a.x + 1.8, 19.8, 0}, vector{-4.5, 22.2, 1.5},
		vector{-4.15, 24.05, 1.3}, vector{-3.15, 25, 0}, vector{to.a.x, to.a.y - 1.1, 0})
}

func (b *builder) connectLowerDose(from, furnaceCoater *placed) {
	end := vector{furnaceCoater.a.x + 1, furnaceCoater.a.y, 1}
	last := b.make(2003, end.x, end.y, end.z)
	b.joinCompactColliderBelts(from, last, vector{from.a.x, from.a.y + 1.6, 4.5},
		vector{-6, end.y + .85, 4.5}, vector{end.x, end.y + 1, 1})
	collector := b.byPath([]vector{{1, 7, 1}, {1, 6, 1}, {1, 5, 1}, {1, 4, 1}})
	b.joinCompactColliderBelts(last, collector[0], vector{end.x, end.y - 1, 1}, vector{-2, 24, 2.25}, vector{-2, 16, 2.25},
		vector{-1.1, 11, 2}, vector{1, 8.4, 1})
}
