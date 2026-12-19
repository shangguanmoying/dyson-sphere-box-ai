package build

import (
	"context"
	"math"
)

// packStripGroups 把已经闭合并真正连到两座物流塔的工艺组按实际轮廓交错排列。
// 每组单件塔口收发独立。刚体复制保留相同的生产比例、真实端点、带向和喷涂宿主。
func (b *builder) packStripGroups(ctx context.Context, template *builder, count int) error {
	lo, hi := bounds(template.all)
	horizontal := hi.x-lo.x >= hi.y-lo.y
	shift(template.all, -lo.x, -lo.y, 0)
	shape, err := b.connectedBlockShape(ctx, &transportRow{}, template.all)
	if err != nil {
		return err
	}
	var localTowers []vector
	for _, q := range template.all {
		if surfaceIsStation(q.record.ItemID) {
			localTowers = append(localTowers, q.a)
		}
	}
	occupied := &packingIndex{dense: b.policy.density == densityDense}
	var towers []vector
	width, height := hi.x-lo.x, hi.y-lo.y
	cross, axis := width, height
	if !horizontal {
		cross, axis = height, width
	}
	var prev, prevCross, axHi, crLo, crHi float64
	for group := 0; group < count; group++ {
		var dx, dy float64
		if group > 0 {
			best := math.Inf(1)
			limit := min(18, int(math.Ceil(cross*.25)))
			for along := int(math.Floor(prev + axis*.45)); along <= int(math.Ceil(prev+axis))+14; along++ {
				for side := -limit; side <= limit; side++ {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					a, c := float64(along), float64(side)
					score := (max(axHi, a+axis)+1)*(max(crHi, c+cross)-min(crLo, c)+1) + .01*math.Abs(c-prevCross)
					if score >= best {
						continue
					}
					x, y := c, a
					if !horizontal {
						x, y = a, c
					}
					valid := true
					for _, s := range localTowers {
						for _, old := range towers {
							if math.Hypot(s.x+x-old.x, s.y+y-old.y) < 25.2 {
								valid = false
								break
							}
						}
						if !valid {
							break
						}
					}
					if valid && occupied.fits(ctx, shape, x, y) {
						best, dx, dy = score, x, y
					}
				}
			}
			if math.IsInf(best, 1) {
				return stripFactoryError("第%d组没有符合实带和星际塔距的交错位置", group+1)
			}
		}
		prev, prevCross = dy, dx
		if !horizontal {
			prev, prevCross = dx, dy
		}
		axHi = max(axHi, prev+axis)
		crLo = min(crLo, prevCross)
		crHi = max(crHi, prevCross+cross)
		c := newFinalizationCloner()
		body := clonePlacedSlice(c, template.all)
		shift(body, dx, dy, 0)
		b.all = append(b.all, body...)
		for _, l := range template.machineLines {
			b.machineLines = append(b.machineLines, copyFinalizationPointer(c, l, c.buildLine))
		}
		for _, l := range template.stationLinks {
			b.stationLinks = append(b.stationLinks, c.buildStationTransportLink(l))
		}
		for _, q := range localTowers {
			q.x += dx
			q.y += dy
			towers = append(towers, q)
		}
		occupied.register(shape, dx, dy)
	}
	return nil
}
