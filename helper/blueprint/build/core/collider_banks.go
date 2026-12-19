package build

import (
	"context"

	"DysonSphereBox/helper/blueprint"
)

const colliderBanksKind = "production-stations-collider-banks"

type colliderBanksRouteKey struct{}

func colliderRouteStyle(ctx context.Context) int {
	v, _ := ctx.Value(colliderBanksRouteKey{}).(int)
	return v
}

func colliderBankSide(ctx context.Context) bool {
	return colliderRouteStyle(ctx)%2 == 1
}

func colliderBankReassign(ctx context.Context) bool {
	return colliderRouteStyle(ctx) >= 2
}

func colliderBankRotate(ctx context.Context) bool {
	return colliderRouteStyle(ctx) == 3
}

func colliderBankError(reason string) error {
	return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "对撞机纯料短排：" + reason}
}

func colliderBanksEligible(input *PreparedInput) bool {
	req := input.request
	s := req.Setting
	if (req.Mode != 3 && req.Mode != 4) || input.RequiresNativeSurface() || s.StationInputPilerLevel > 1 ||
		s.UseMixed || s.EnableIntermediateBuffer || s.EnableFlowMonitor || len(req.productions) < 2 ||
		len(req.Plan.Leftovers) > 0 || input.policy.separateBelts || needsByproductPriority(req.Plan, input.graph, input.dataset) {
		return false
	}
	for _, p := range req.productions {
		if p.MachineID == 2310 && p.MachineCount >= 2 {
			r, err := datasetRecipeForProduction(input.dataset, p)
			if err == nil && len(r.Items) == 3 && len(r.Results) == 1 && !recipeHasMachineRecycle(r) {
				return true
			}
		}
	}
	return false
}
