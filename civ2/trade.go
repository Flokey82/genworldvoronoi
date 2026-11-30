package civ2

import (
	"fmt"
	"sort"

	"github.com/Flokey82/genworldvoronoi/geo"
)

const (
	tradeRadiusKm    = 900.0 // Maximum trade range in km
	surplusThreshold = 100   // Amount above which we consider a resource for export
	needThreshold    = 10    // Amount below which we consider a resource for import
)

// AnalyzeNeeds returns a list of resources the entity is low on.
func (m *Civ) AnalyzeNeeds(e peopleThing) []ResAmount {
	s := e.GetStorage()
	if s == nil {
		return nil
	}

	var needs []ResAmount
	if s.GetResource(ResFood) < needThreshold {
		needs = append(needs, ResAmount{Res: ResFood, Amount: needThreshold - s.GetResource(ResFood)})
	}
	if !s.HasNOfType(geo.ResourceTypeWood, needThreshold) {
		needs = append(needs, ResAmount{Res: geo.ResWoodsOak, Amount: needThreshold})
	}
	if !s.HasNOfType(geo.ResourceTypeStone, needThreshold/2) {
		needs = append(needs, ResAmount{Res: geo.ResStoneMarble, Amount: needThreshold / 2})
	}
	if !s.HasNOfType(geo.ResourceTypeMetal, needThreshold/2) {
		needs = append(needs, ResAmount{Res: geo.ResMetalIron, Amount: needThreshold / 2})
	}
	return needs
}

// AnalyzeSurplus returns a deterministic list of resources the entity has in excess.
func (m *Civ) AnalyzeSurplus(e peopleThing) []ResAmount {
	s := e.GetStorage()
	if s == nil {
		return nil
	}

	var surplus []ResAmount
	for res, amount := range s.Resources {
		if amount > surplusThreshold {
			surplus = append(surplus, ResAmount{Res: res, Amount: amount - surplusThreshold})
		}
	}
	sort.Slice(surplus, func(i, j int) bool {
		return surplus[i].Res.Name < surplus[j].Res.Name
	})
	return surplus
}

func (m *Civ) hasActiveTradeRoute(a, b peopleThing) bool {
	aRef, bRef := a.Ref(), b.Ref()
	for _, r := range m.TradeRoutes {
		if !r.Active {
			continue
		}
		if (r.Source.Ref() == aRef && r.Destination.Ref() == bRef) ||
			(r.Source.Ref() == bRef && r.Destination.Ref() == aRef) {
			return true
		}
	}
	return false
}

// EstablishTradeRoute attempts to create a bidirectional trade connection between two entities.
func (m *Civ) EstablishTradeRoute(src, dst peopleThing) bool {
	if src == nil || dst == nil || src.Ref() == dst.Ref() {
		return false
	}
	if m.hasActiveTradeRoute(src, dst) {
		return false
	}
	// Do not trade while at war.
	if m.GetRelationship(src.Ref(), dst.Ref()) == DiplomacyRelationshipWar {
		return false
	}

	// Distance check in unit-sphere radians converted from km.
	distRad := m.Geo.GetDistance(src.GetRegionID(), dst.GetRegionID())
	if distRad*unitDistToKm > tradeRadiusKm {
		return false
	}

	route := &TradeRoute{
		Source:      src,
		Destination: dst,
		Active:      true,
	}

	// Match src surplus -> dst needs (exports) and dst surplus -> src needs (imports).
	srcSurplus := m.AnalyzeSurplus(src)
	dstNeeds := m.AnalyzeNeeds(dst)
	for _, s := range srcSurplus {
		for _, n := range dstNeeds {
			if s.Res == n.Res || s.Res.Type == n.Res.Type {
				amount := min3(s.Amount, n.Amount, 10)
				route.Exp = append(route.Exp, ResAmount{Res: s.Res, Amount: amount})
			}
		}
	}

	dstSurplus := m.AnalyzeSurplus(dst)
	srcNeeds := m.AnalyzeNeeds(src)
	for _, s := range dstSurplus {
		for _, n := range srcNeeds {
			if s.Res == n.Res || s.Res.Type == n.Res.Type {
				amount := min3(s.Amount, n.Amount, 10)
				route.Imp = append(route.Imp, ResAmount{Res: s.Res, Amount: amount})
			}
		}
	}

	if len(route.Exp) == 0 && len(route.Imp) == 0 {
		return false
	}

	// Plan an A* path along the Voronoi graph so the route can be rendered.
	if m.navCache != nil {
		if path, found := PlanPath(m.navCache.GetTile(src.GetRegionID()), m.navCache.GetTile(dst.GetRegionID())); found {
			route.Path = path.Steps
		}
	}

	m.TradeRoutes = append(m.TradeRoutes, route)
	m.History.AddEvent("trade", fmt.Sprintf("Established trade route between %s and %s", src.String(), dst.String()), src.Ref())
	return true
}

// tickTrade processes all active trade routes and prunes invalid or war-broken routes.
func (m *Civ) tickTrade(nDays int) {
	if len(m.TradeRoutes) == 0 {
		return
	}
	scale := max(1, nDays/365)
	active := m.TradeRoutes[:0]
	for _, r := range m.TradeRoutes {
		if r == nil || !r.Active || r.Source == nil || r.Destination == nil {
			continue
		}
		if r.Source.GetPopulation() <= 0 || r.Destination.GetPopulation() <= 0 {
			r.Active = false
			continue
		}
		if m.GetRelationship(r.Source.Ref(), r.Destination.Ref()) == DiplomacyRelationshipWar {
			r.Active = false
			continue
		}

		srcStorage := r.Source.GetStorage()
		dstStorage := r.Destination.GetStorage()
		if srcStorage == nil || dstStorage == nil {
			continue
		}

		for _, item := range r.Exp {
			qty := item.Amount * scale
			if srcStorage.RemoveResource(item.Res, qty) {
				dstStorage.AddResource(item.Res, qty)
				if g := r.Source.GetGoverningPeople(); g != nil {
					g.Gold += qty
				}
				if g := r.Destination.GetGoverningPeople(); g != nil {
					g.Gold += qty / 2
				}
			}
		}
		for _, item := range r.Imp {
			qty := item.Amount * scale
			if dstStorage.RemoveResource(item.Res, qty) {
				srcStorage.AddResource(item.Res, qty)
				if g := r.Destination.GetGoverningPeople(); g != nil {
					g.Gold += qty
				}
				if g := r.Source.GetGoverningPeople(); g != nil {
					g.Gold += qty / 2
				}
			}
		}
		active = append(active, r)
	}
	m.TradeRoutes = active
}

func min3(a, b, c int) int {
	if a < b && a < c {
		return a
	}
	if b < c {
		return b
	}
	return c
}
