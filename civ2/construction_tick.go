package civ2

// tickConstruction advances the current construction project.
// Resources are paid once when starting a project (Progress == 0), then
// construction advances proportionally to nDays and population labor.
func (m *Civ) tickConstruction(e Constructible, nDays int) {
	q := e.GetConstructionQueue()
	if q == nil {
		return
	}

	if q.Current == nil {
		m.tickConstructionAI(e)
	}
	if q.Current == nil {
		return
	}

	p := q.Current
	storage := e.GetStorage()
	if p.Progress == 0 {
		if !storage.CanFulfill(p.Blueprint.Cost) {
			return
		}
		storage.Fulfill(p.Blueprint.Cost)
	}

	laborFactor := 1.0 + float64(e.GetPopulation())/2000.0
	if laborFactor > 3.0 {
		laborFactor = 3.0
	}
	p.Progress += 0.25 * (float64(nDays) / 365.0) * laborFactor
	if p.Progress >= 1.0 {
		m.completeProject(e, p)
	}
}

// tickInfrastructure handles upkeep, production, and effects of completed buildings.
func (m *Civ) tickInfrastructure(e Constructible, nDays int) {
	infra := e.GetInfrastructure()
	if infra == nil {
		return
	}

	storage := e.GetStorage()
	for _, b := range infra.Buildings {
		if b.Upkeep != nil && !storage.Fulfill(b.Upkeep) {
			continue
		}
		for _, pr := range b.Produces {
			storage.AddResource(pr.Res, pr.Amount)
		}
		if b.Effects != nil {
			b.Effects(e, m)
		}
	}
}

func (m *Civ) completeProject(e Constructible, p *Project) {
	infra := e.GetInfrastructure()
	infra.Buildings = append(infra.Buildings, p.Blueprint)

	q := e.GetConstructionQueue()
	if len(q.Pending) > 0 {
		q.Current = q.Pending[0]
		q.Pending = q.Pending[1:]
	} else {
		q.Current = nil
	}

	m.History.AddEvent(HistoryEventConstruction, "Completed construction of "+p.Blueprint.Name, e.Ref())
}

func (m *Civ) tickConstructionAI(e Constructible) {
	infra := e.GetInfrastructure()
	if infra == nil {
		return
	}

	// Helper to check if entity already has a building.
	hasBuilding := func(name string) bool {
		for _, b := range infra.Buildings {
			if b.Name == name {
				return true
			}
		}
		return false
	}

	// Try to find a suitable blueprint.
	for _, b := range AllBlueprints {
		// Skip if we already have it.
		if hasBuilding(b.Name) {
			continue
		}

		// Skip if requirements are not met.
		if b.Requires != nil && !b.Requires(e, m) {
			continue
		}

		// Found a building! Add it to the queue.
		m.AddProject(e, b)
		return
	}
}

// AddProject adds a new construction project to the entity's queue.
func (m *Civ) AddProject(e Constructible, b *ConstructionBlueprint) {
	q := e.GetConstructionQueue()
	if q == nil {
		return
	}

	p := &Project{
		Blueprint: b,
		Progress:  0,
	}

	if q.Current == nil {
		q.Current = p
	} else {
		q.Pending = append(q.Pending, p)
	}
}

// Helper methods for Storage to handle ConstructionCost
func (s *Storage) CanFulfill(c *ConstructionCost) bool {
	if c == nil {
		return true
	}
	for _, rt := range c.ResourceTypes {
		if !s.HasNOfType(rt.Type, rt.Amount) {
			return false
		}
	}
	for _, res := range c.Resources {
		if s.Resources[res.Res] < res.Amount {
			return false
		}
	}
	return true
}

func (s *Storage) Fulfill(c *ConstructionCost) bool {
	if !s.CanFulfill(c) {
		return false
	}
	for _, rt := range c.ResourceTypes {
		s.TakeNOfType(rt.Type, rt.Amount)
	}
	for _, res := range c.Resources {
		s.Resources[res.Res] -= res.Amount
	}
	return true
}
