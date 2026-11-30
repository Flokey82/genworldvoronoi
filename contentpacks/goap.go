package contentpacks

import (
	"container/heap"
	"math"
	"sort"
	"strings"
)

// FactSet represents a symbolic world/character state for GOAP planning.
type FactSet map[string]bool

// Clone returns an independent shallow copy of fs.
func (fs FactSet) Clone() FactSet {
	cp := make(FactSet, len(fs))
	for k, v := range fs {
		if v {
			cp[k] = true
		}
	}
	return cp
}

// Satisfies returns true if every fact requirement in reqs holds in fs.
// Prefixing a fact with "!" asserts its absence (e.g. "!status:imprisoned").
func (fs FactSet) Satisfies(reqs []string) bool {
	for _, r := range reqs {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if strings.HasPrefix(r, "!") {
			if fs[strings.TrimSpace(r[1:])] {
				return false
			}
		} else if !fs[r] {
			return false
		}
	}
	return true
}

// Apply returns a new FactSet with an action's Consumes removed and Provides added.
func (fs FactSet) Apply(a *ActionDef) FactSet {
	next := fs.Clone()
	for _, c := range a.Consumes {
		delete(next, strings.TrimSpace(c))
	}
	for _, p := range a.Provides {
		p = strings.TrimSpace(p)
		if strings.HasPrefix(p, "!") {
			delete(next, strings.TrimSpace(p[1:]))
		} else if p != "" {
			next[p] = true
		}
	}
	return next
}

// CanonicalKey returns a deterministic string signature of true facts for A* visited pruning.
func (fs FactSet) CanonicalKey() string {
	keys := make([]string, 0, len(fs))
	for k, v := range fs {
		if v {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, "|")
}

// UnsatisfiedCount returns how many desired goal facts are not yet satisfied.
func (fs FactSet) UnsatisfiedCount(desired []string) int {
	n := 0
	for _, d := range desired {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if strings.HasPrefix(d, "!") {
			if fs[strings.TrimSpace(d[1:])] {
				n++
			}
		} else if !fs[d] {
			n++
		}
	}
	return n
}

// ActionCostFunc computes the effective planning cost of action a for a specific
// character and world state. Return <= 0 or math.Inf(1) to forbid the action.
type ActionCostFunc func(a *ActionDef) float64

// PlanOptions configures the GOAP A* planner.
type PlanOptions struct {
	MaxDepth         int             // Maximum steps in a plan (default 6)
	MaxExpansions    int             // Maximum A* node pops (default 256)
	ForbiddenActions map[string]bool // Action IDs blacklisted (e.g., already failed in this arc)
	CostFn           ActionCostFunc  // Optional character-specific cost evaluator
}

// PlanResult holds the synthesized multi-step GOAP story plan.
type PlanResult struct {
	Actions   []*ActionDef
	TotalCost float64
	Found     bool
}

type goapNode struct {
	state   FactSet
	actions []*ActionDef
	gCost   float64
	fCost   float64
	index   int
}

type goapPQ []*goapNode

func (pq goapPQ) Len() int { return len(pq) }
func (pq goapPQ) Less(i, j int) bool {
	if pq[i].fCost != pq[j].fCost {
		return pq[i].fCost < pq[j].fCost
	}
	return len(pq[i].actions) < len(pq[j].actions)
}
func (pq goapPQ) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}
func (pq *goapPQ) Push(x any) {
	n := x.(*goapNode)
	n.index = len(*pq)
	*pq = append(*pq, n)
}
func (pq *goapPQ) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*pq = old[:n-1]
	return item
}

// PlanGOAP runs personality-weighted A* search over available ActionDef building blocks
// from start facts to satisfy all desired goal facts.
func PlanGOAP(start FactSet, desired []string, actions []ActionDef, opts PlanOptions) PlanResult {
	if len(desired) == 0 {
		return PlanResult{Found: false}
	}
	if start.Satisfies(desired) {
		return PlanResult{Found: true}
	}
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 6
	}
	maxExp := opts.MaxExpansions
	if maxExp <= 0 {
		maxExp = 256
	}

	// Pre-filter and price usable actions for this character.
	type pricedAction struct {
		def  *ActionDef
		cost float64
	}
	usable := make([]pricedAction, 0, len(actions))
	minStepCost := math.Inf(1)
	for i := range actions {
		a := &actions[i]
		if opts.ForbiddenActions != nil && opts.ForbiddenActions[a.ID] {
			continue
		}
		if len(a.Provides) == 0 {
			continue
		}
		cost := a.BaseCost
		if cost <= 0 {
			cost = 5.0
		}
		if opts.CostFn != nil {
			cost = opts.CostFn(a)
		}
		if math.IsInf(cost, 0) || math.IsNaN(cost) || cost <= 0 {
			continue
		}
		if cost < 0.25 {
			cost = 0.25
		}
		if cost < minStepCost {
			minStepCost = cost
		}
		usable = append(usable, pricedAction{def: a, cost: cost})
	}
	if len(usable) == 0 {
		return PlanResult{Found: false}
	}
	if math.IsInf(minStepCost, 0) {
		minStepCost = 1.0
	}

	startNode := &goapNode{
		state: start.Clone(),
		gCost: 0,
		fCost: float64(start.UnsatisfiedCount(desired)) * minStepCost,
	}
	pq := &goapPQ{startNode}
	heap.Init(pq)

	bestG := map[string]float64{
		startNode.state.CanonicalKey(): 0,
	}

	expansions := 0
	for pq.Len() > 0 && expansions < maxExp {
		cur := heap.Pop(pq).(*goapNode)
		expansions++

		if cur.state.Satisfies(desired) {
			return PlanResult{
				Actions:   cur.actions,
				TotalCost: cur.gCost,
				Found:     true,
			}
		}
		if len(cur.actions) >= maxDepth {
			continue
		}

		for _, pa := range usable {
			if !cur.state.Satisfies(pa.def.Requires) {
				continue
			}
			// Avoid trivially repeating the exact same action back-to-back in one plan.
			alreadyInPlan := false
			for _, prev := range cur.actions {
				if prev.ID == pa.def.ID {
					alreadyInPlan = true
					break
				}
			}
			if alreadyInPlan {
				continue
			}

			nextState := cur.state.Apply(pa.def)
			key := nextState.CanonicalKey()
			newG := cur.gCost + pa.cost
			if prevG, seen := bestG[key]; seen && prevG <= newG {
				continue
			}
			bestG[key] = newG

			nextActions := make([]*ActionDef, len(cur.actions)+1)
			copy(nextActions, cur.actions)
			nextActions[len(cur.actions)] = pa.def

			h := float64(nextState.UnsatisfiedCount(desired)) * minStepCost
			heap.Push(pq, &goapNode{
				state:   nextState,
				actions: nextActions,
				gCost:   newG,
				fCost:   newG + h,
			})
		}
	}

	return PlanResult{Found: false}
}

// CheckGoalReachability tests whether a GoalDef can be reached by at least one
// action sequence from a generous baseline world FactSet (used by packlint).
func CheckGoalReachability(goal GoalDef, actions []ActionDef) bool {
	seed := FactSet{
		"in_city":         true,
		"in_coastal_city": true,
		"has_heirloom":    true,
		"has_target":      true,
	}
	res := PlanGOAP(seed, goal.Desired, actions, PlanOptions{
		MaxDepth:      6,
		MaxExpansions: 512,
	})
	return res.Found
}
