package contentpacks

import (
	"testing"
)

func TestGOAPPlannerPersonalityCostsAndReplanning(t *testing.T) {
	actions := []ActionDef{
		{ID: "sell_heirloom", Requires: []string{"has_heirloom"}, Provides: []string{"has_gold"}, Consumes: []string{"has_heirloom"}, BaseCost: 5},
		{ID: "steal_gold", Requires: []string{"in_city", "!status:imprisoned"}, Provides: []string{"has_gold"}, BaseCost: 6},
		{ID: "buy_poison", Requires: []string{"has_gold"}, Provides: []string{"has_poison"}, Consumes: []string{"has_gold"}, BaseCost: 4},
		{ID: "forage_toxin", Requires: []string{"in_city"}, Provides: []string{"has_poison"}, BaseCost: 11},
		{ID: "poison_rival", Requires: []string{"has_poison", "has_target"}, Provides: []string{"target_eliminated"}, Consumes: []string{"has_poison"}, BaseCost: 4},
	}

	start := FactSet{"in_city": true, "has_heirloom": true, "has_target": true}
	desired := []string{"target_eliminated"}

	// 1. Deceptive character prefers stealing gold -> buy_poison -> poison_rival!
	resDeceptive := PlanGOAP(start, desired, actions, PlanOptions{
		CostFn: func(a *ActionDef) float64 {
			if a.ID == "steal_gold" {
				return 2.0
			}
			return a.BaseCost
		},
	})
	if !resDeceptive.Found || len(resDeceptive.Actions) != 3 || resDeceptive.Actions[0].ID != "steal_gold" {
		t.Fatalf("expected deceptive character to choose steal_gold -> buy_poison -> poison_rival, got %+v", resDeceptive)
	}

	// 2. Honest character strongly avoids stealing -> chooses sell_heirloom -> buy_poison -> poison_rival!
	resHonest := PlanGOAP(start, desired, actions, PlanOptions{
		CostFn: func(a *ActionDef) float64 {
			if a.ID == "steal_gold" {
				return 25.0
			}
			return a.BaseCost
		},
	})
	if !resHonest.Found || len(resHonest.Actions) != 3 || resHonest.Actions[0].ID != "sell_heirloom" {
		t.Fatalf("expected honest character to choose sell_heirloom -> buy_poison -> poison_rival, got %+v", resHonest)
	}

	// 3. Dynamic replanning: if steal_gold fails (blacklisted) and they have no heirloom, they pivot to forage_toxin!
	startBroke := FactSet{"in_city": true, "has_target": true}
	resReplan := PlanGOAP(startBroke, desired, actions, PlanOptions{
		ForbiddenActions: map[string]bool{"steal_gold": true},
	})
	if !resReplan.Found || len(resReplan.Actions) != 2 || resReplan.Actions[0].ID != "forage_toxin" || resReplan.Actions[1].ID != "poison_rival" {
		t.Fatalf("expected replan to pivot to forage_toxin -> poison_rival, got %+v", resReplan)
	}

	// 4. Imprisoned character cannot satisfy !status:imprisoned -> cannot steal_gold.
	imprisoned := FactSet{"in_city": true, "has_target": true, "status:imprisoned": true}
	resJail := PlanGOAP(imprisoned, desired, actions[:3], PlanOptions{})
	if resJail.Found {
		t.Fatalf("expected imprisoned character with no heirloom to find no plan via steal_gold")
	}

	// 5. Reachability linter helper catches unreachable goals.
	if !CheckGoalReachability(GoalDef{ID: "ok", Desired: desired}, actions) {
		t.Fatalf("expected reachable goal to pass CheckGoalReachability")
	}
	if CheckGoalReachability(GoalDef{ID: "bad", Desired: []string{"fly_to_moon"}}, actions) {
		t.Fatalf("expected unreachable goal to fail CheckGoalReachability")
	}
}
