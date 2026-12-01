package civ2

import (
	"fmt"
	"log"
	"math"
	"math/rand"
)

// Convert the distance between two regions to kilometers.
const unitDistToKm = 6371.0 // km

func (m *Civ) LogTribes() {
	for _, t := range m.Tribes.Objects {
		log.Printf("Tribe %d (%s): %d people, region %d", t.ID, t.Culture.Type.String(), t.Population, t.RegionID)
	}

	for _, s := range m.Settlements.Objects {
		log.Printf("Settlement %d (%s): %d people, region %d", s.ID, s.Culture.Type, s.Population, s.ID)
	}

	for _, c := range m.Cities.Objects {
		log.Printf("City %d (%s): %d people, region %d", c.ID, c.Culture.Type, c.Population, c.ID)
	}
}

// TickTribes ticks the tribes in the simulation.
// NOTE: This function is currently implemented to tick 365 days.
//
// Executed steps:
// At the beginning of the year, we decide where to migrate after
// the year has passed. We will try to migrate to the region with
// the highest fitness score (arable land - exhaustion).
func (m *Civ) tickTribes(nDays int) {

	// First sort the tribes by population size.
	m.Tribes.Sort(func(a, b *Tribe) bool {
		return a.Population > b.Population
	})
	log.Printf("Tribes: %d", len(m.Tribes.Objects))

	// Now the year should commence.
	// For each tribe, handle growth, economy, and diplomacy.
	for _, t := range m.Tribes.Objects {
		if t.Population <= 0 {
			continue
		}
		// Grow the population.
		t.Grow(nDays)

		// Centralized economic tick.
		m.tickEconomyBase(t, nDays)

		// Tick diplomatic relations.
		m.tickDiplomacyBase(t, nDays)

		// Tick leadership.
		m.tickLeadership(t, nDays)
	}

	// Update the resource exhaustion for each region that
	// the tribes have caused.
	m.updateResourceExhaustion()

	// Migrate the tribes to a new region.
	m.migrateTribes(nDays)

	// Cleanup tribes with a population of 0.
	m.cleanupTribes()
}

func (m *Civ) calcMaxPopPerRegion(r int) int {
	// Get the area of the region (which is the area on a unit sphere).
	regArea := m.GetRegArea(r, nil) * unitDistToKm * unitDistToKm
	// Calculate the maximum population for each region.
	// NOTE: Survival is normally not dependent on arable land!
	return int(regArea * m.arableLandFunc(r) * 10) // 10 people per km^2
}

// cleanupTribes removes tribes with a population of 0.
func (m *Civ) cleanupTribes() {
	var toRemove []*Tribe
	for _, t := range m.Tribes.Objects {
		if t.Population <= 0 {
			toRemove = append(toRemove, t)
		} else if t.Culture != nil {
			m.Cultures.SetIDAt(t.RegionID, t.Culture.ID)
		}
	}
	for _, t := range toRemove {
		m.Tribes.RemoveObject(t)
		m.Cultures.SetIDAt(t.RegionID, -1)
	}
}

// Update the resource exhaustion for each region.
func (m *Civ) updateResourceExhaustion() {
	for r := range m.SoilExhaustion {
		if tar := m.Tribes.GetAt(r); tar != nil {
			maxPop := float64(m.calcMaxPopPerRegion(r))
			if maxPop > 0 {
				m.SoilExhaustion[r] += float64(tar.Population) / maxPop
			} else {
				m.SoilExhaustion[r] = 1.0
			}
			if m.SoilExhaustion[r] > 1.0 {
				m.SoilExhaustion[r] = 1.0
			}
		} else if m.SoilExhaustion[r] > 0 {
			m.SoilExhaustion[r] *= 0.5
			if m.SoilExhaustion[r] < 0.05 {
				m.SoilExhaustion[r] = 0.0
			}
		}
	}
}

// checkIfSplit returns true if the tribe should split.
func (m *Civ) checkIfSplit(t *Tribe, nDays int) bool {
	if t.Population <= 150 {
		return false
	}
	prob := (float64(t.Population) / 1000.0) * (float64(nDays) / 365.0) * 0.25
	return m.Rand.Float64() < prob
}

// checkIfSettle returns true if the tribe should settle.
func (m *Civ) checkIfSettle(t *Tribe, nDays int) bool {
	if t.Settling {
		return true
	}
	if t.Population <= 200 {
		return false
	}
	prob := 0.1 * (float64(nDays) / 365.0)
	return m.Rand.Float64() < prob
}

func (m *Civ) completeSettle(t *Tribe) {
	// Settle.
	// Check if there is a city or a settlement in the region.
	if s := m.Settlements.GetAt(t.RegionID); s != nil {
		// There is already a settlement in the region.
		// We will merge the tribe with the settlement.
		// If the settlement is abandoned, we will rename it and record its rebirth.
		wasAbandoned := s.Population == 0
		oldName := s.Name
		if wasAbandoned {
			s.Name = t.Culture.Language.MakeCityName() + " (resettled)"
			s.Culture = t.Culture
			s.AbandonedYear = 0
			s.AbandonCause = ""
		}
		incomingPop := t.Population
		s.Population += incomingPop
		t.Population = 0
		if wasAbandoned {
			m.History.AddCausalEvent(HistoryEventFounding, fmt.Sprintf("The abandoned ruins of %s were resettled by %s (%d souls) and reborn as %s.", oldName, t.Name(), incomingPop, s.Name), s.Ref(), EventMeta{
				RegionID:     s.ID,
				Participants: []ObjectReference{s.Ref(), t.Ref()},
				Tags:         []string{"founding", "resettlement"},
				DramaWeight:  4.0,
			})
		} else {
			m.History.AddCausalEvent(HistoryEventFounding, fmt.Sprintf("%s (%d souls) joined the settlement of %s.", t.Name(), incomingPop, s.Name), s.Ref(), EventMeta{
				RegionID:     s.ID,
				Participants: []ObjectReference{s.Ref(), t.Ref()},
				DramaWeight:  2.0,
			})
		}

		// Remove the tribe.
		m.Tribes.RemoveObject(t)
	} else if c := m.GetCity(t.RegionID); c != nil {
		// There is already a city in the region.
		// We will merge the tribe with the city.
		// If the city is abandoned, we will rename it.
		wasAbandoned := c.Population == 0
		oldName := c.Name
		if wasAbandoned {
			c.Name = t.Culture.Language.MakeCityName() + " (resettled)"
			c.Culture = t.Culture
		}
		incomingPop := t.Population
		c.Population += incomingPop
		t.Population = 0
		if wasAbandoned {
			m.History.AddCausalEvent(HistoryEventFounding, fmt.Sprintf("The fallen city of %s was resettled by %s (%d souls) and reborn as %s.", oldName, t.Name(), incomingPop, c.Name), c.Ref(), EventMeta{
				RegionID:     c.ID,
				Participants: []ObjectReference{c.Ref(), t.Ref()},
				Tags:         []string{"founding", "resettlement"},
				DramaWeight:  4.5,
			})
		}

		// Remove the tribe.
		m.Tribes.RemoveObject(t)
	} else {
		// No settlement or city in the region.
		// Create a new settlement.
		settlement := t.ToSettlement(t.Population)
		settlement.Founded = m.Geo.Calendar.GetYear()
		if t.Culture != nil {
			// Calculate distance to origin.
			dist := m.GetDistance(t.Culture.ID, t.RegionID) * unitDistToKm
			if dist > 500.0 {
				settlement.Culture = t.Culture.Fork(t.RegionID)
				m.Cultures.PlaceObjectAt(settlement.Culture, t.RegionID)
			} else {
				settlement.Culture = t.Culture
			}
		}
		settlement.GoverningPeople = newGoverningPeople()
		m.Settlements.PlaceObjectAt(settlement, t.RegionID)
		originNote := ""
		if t.Origin != nil {
			originNote = fmt.Sprintf(" from %s", t.Origin.Name)
		}
		m.History.AddCausalEvent(HistoryEventFounding, fmt.Sprintf("Settlers of %s%s founded the settlement of %s (%d souls).", t.Name(), originNote, settlement.Name, settlement.Population), settlement.Ref(), EventMeta{
			RegionID:     settlement.ID,
			Participants: []ObjectReference{settlement.Ref(), t.Ref()},
			Tags:         []string{"founding"},
			DramaWeight:  2.8,
		})

		// Remove the tribe.
		m.Tribes.RemoveObject(t)
	}
}

func (m *Civ) hasPopulatedSettlement(r int) bool {
	return m.Settlements.GetAt(r) != nil && m.Settlements.GetAt(r).Population > 0
}

func (m *Civ) hasPopulatedCity(r int) bool {
	return m.GetCity(r) != nil && m.GetCity(r).Population > 0
}

func (m *Civ) findSettleRegion(t *Tribe, navCache *NavCache) bool {
	// Find a suitable region within a certain radius.
	// We'll do it brute force for now.
	maxRadius := rand.Float64() * 2000.0 / unitDistToKm // km

	// Get the best region to settle in.
	bestRegion, ok := m.findSettleRegionFor(t.RegionID, t.Population, maxRadius, optCultureType(t.Culture.Type), optNearbyCities, optAbandonedSettlements)
	if !ok {
		return false
	}

	// Plan a path.
	if m.navigateMultiStep(t, bestRegion, m.navCache) {
		t.Settling = true
		return true
	}
	return false
}

type findSettleOpt func(m *Civ, r int) (float64, bool)

func optCultureType(cultureType CultureType) findSettleOpt {
	return func(m *Civ, r int) (float64, bool) {
		if m.cultureFunc(r) != cultureType {
			return -1.0, false
		}
		return 0, true
	}
}

func optNearbyCities(m *Civ, r int) (float64, bool) {
	var score float64
	for _, nb := range m.R_circulate_r(nil, r) {
		if m.Cities.GetIDAt(nb) != -1 {
			score = +0.1
		}
	}
	return score, true
}

func optAbandonedSettlements(m *Civ, r int) (float64, bool) {
	if s := m.Settlements.GetAt(r); s != nil && s.Population == 0 {
		return 0.1, true
	}
	if c := m.GetCity(r); c != nil && c.Population == 0 {
		return 0.1, true
	}
	return 0, true
}

// TODO: Introduce options that can be passed to the findSettleRegionFor function.
func (m *Civ) findSettleRegionFor(srcReg, settleSize int, maxRadius float64, opts ...findSettleOpt) (int, bool) {
	// Fast local bounded BFS from srcReg stopping at maxRadius (~150 regions instead of
	// running a full 1M-region CalcCityScore + global BFS on every colony search!).
	elevs := m.Elevation.GetValues()
	visited := make(map[int]bool, 256)
	queue := make([]int, 0, 256)
	queue = append(queue, srcReg)
	visited[srcReg] = true

	bestScore := 0.0
	bestRegion := -1
	outR := make([]int, 0, 8)
	const maxVisited = 2048

	for head := 0; head < len(queue) && len(visited) < maxVisited; head++ {
		cur := queue[head]
		for _, nb := range m.SphereMesh.R_circulate_r(outR[:0], cur) {
			if visited[nb] {
				continue
			}
			dist := m.GetDistance(srcReg, nb)
			if dist > maxRadius {
				continue
			}
			visited[nb] = true
			queue = append(queue, nb)

			if elevs[nb] <= 0 || m.Waterpool[nb] > 0 {
				continue
			}
			if m.Tribes.GetIDAt(nb) != -1 || m.hasPopulatedSettlement(nb) || m.hasPopulatedCity(nb) {
				continue
			}
			multiplier := 1.0
			okOpt := true
			for _, opt := range opts {
				sc, ok := opt(m, nb)
				if !ok {
					okOpt = false
					break
				}
				multiplier += sc
			}
			if !okOpt {
				continue
			}
			maxPop := float64(m.calcMaxPopPerRegion(nb)) * (1 - m.SoilExhaustion[nb])
			if maxPop < float64(settleSize) {
				continue
			}
			resSum := float64(m.ResourceLocations.SumValueOfRegion(nb))
			if resSum <= 0 {
				resSum = 1.0
			}
			// Prefer farther out within maxRadius (mirrors previous distance-field preference).
			distWeight := 0.35 + 0.65*(dist/math.Max(maxRadius, 1e-6))
			score := maxPop * multiplier * resSum * distWeight
			if score > bestScore {
				bestScore = score
				bestRegion = nb
			}
		}
	}
	return bestRegion, bestRegion != -1
}

func (m *Civ) migrateTribes(nDays int) {
	// Check random tribe splits.
	// TODO: Move this out.
	for _, t := range m.Tribes.Objects {
		if t.Population <= 0 {
			continue
		}

		// Check if we randomly split the tribe.
		if m.checkIfSplit(t, nDays) {
			// Get an empty neighbor region.
			elevs := m.Elevation.GetValues()
			neighbors := m.R_circulate_r(nil, t.RegionID)
			emptyNeighbors := make([]int, 0, len(neighbors))
			for _, nb := range neighbors {
				if elevs[nb] > 0 && m.Tribes.GetIDAt(nb) == -1 {
					emptyNeighbors = append(emptyNeighbors, nb)
				}
			}
			if len(emptyNeighbors) == 0 {
				continue
			}
			// Random split onto a habitable land neighbor.
			targetNb := emptyNeighbors[m.Rand.Intn(len(emptyNeighbors))]
			newTr := t.Split(m, t.Population/2)
			newTr.RegionID = targetNb
			m.Tribes.PlaceObjectAt(newTr, targetNb)
		}
	}

	// - First, for every tribe, plan where they want to go.
	// - If there are no suitable regions, we need to split the tribe.
	// - Move every tribe where there is no conflict.
	// - Then deconflict the regions and move the remaining tribes.
	// - Loop until there are no conflicts.
	var toRelocate []*Tribe
	for _, t := range m.Tribes.Objects {
		if t.Population <= 0 {
			continue
		}
		// Check if we decide to settle (if we aren't already), and if we can find a suitable region.
		if !t.Settling && m.checkIfSettle(t, nDays) && !m.findSettleRegion(t, m.navCache) {
			log.Printf("tribe %d could not find a suitable region to settle in", t.ID)
		}
		toRelocate = append(toRelocate, t)
	}

	// Keep track of final locations for each tribe that can move without conflict.
	finalLocations := make([]*Tribe, m.Geo.NumRegions)

	var currentTribe *Tribe

	// Create a navigation cache for navigating around other tribes.
	// This will be used to find alternative routes if the direct path is blocked.
	navCache := NewNavCache(m.Geo, func(from, to *NavTile, cost float64) (float64, bool) {
		if dstT := finalLocations[to.ID]; dstT != nil && dstT != currentTribe {
			return 0, false
		}
		return cost, true
	})

	for len(toRelocate) > 0 {
		regionToTribes := make(map[int][]*Tribe)

		// Loop over all tribes that still need to be relocated / placed on the next turn
		// and take note where they would like to go on the next turn.
		var nextRelocate []*Tribe
		for _, t := range toRelocate {
			var nextRegion int

			if t.Settling && t.Path != nil {
				// If we are settling, we check if the next region in the path is available
				// for us to move to.
				nextRegion = t.Path.Peek()

				// Check if the region is already settled or will be occupied by another tribe
				// on the end of the turn.
				if m.hasPopulatedSettlement(nextRegion) || m.hasPopulatedCity(nextRegion) ||
					finalLocations[nextRegion] != nil {
					
					// If the tribe is aggressive, we might choose to fight for the region.
					if t.Aggressive {
						// Check if we are attacking a settlement or city.
						var defender peopleThing
						if s := m.Settlements.GetAt(nextRegion); s != nil && s.Population > 0 {
							defender = s
						} else if c := m.GetCity(nextRegion); c != nil && c.Population > 0 {
							defender = c
						}

						if defender != nil {
							// Attack the settlement/city.
							if m.resolveCombat(t, defender) {
								// We won! Choice between sacking and capturing.
								m.handleTribeVictory(t, defender)
							} else {
								// We lost! Displacement.
								m.handleTribeDisplacement(t)
								nextRegion = t.RegionID // Stay put for now.
							}
						}
					}

					if t.Path.PeekDone() {
						// This is our destination, but we can't settle here,
						// so we have to find a new region to settle in.
						if m.findSettleRegion(t, m.navCache) {
							nextRegion = t.Path.Peek()
						} else {
							log.Printf("tribe %d could not find a suitable region to settle in", t.ID)
						}
					} else {
						// This transit region is already occupied, so we have to find a new path.
						currentTribe = t // This is a hack and should be fixed.
						if m.navigateMultiStep(t, t.Path.To, navCache) {
							nextRegion = t.Path.Peek()
						}
					}
				}
			} else {
				// Still nomadic, so we look at direct neighbors for a suitable region.
				nextRegion, _ = m.FindBestNeighbor(t.RegionID, func(r int) float64 {
					if finalLocations[r] != nil {
						return -1.0
					}
					multiplier := 1.0
					// Check if the region would accomodate the tribe culturally.
					if m.cultureFunc(r) != t.Culture.Type {
						multiplier -= 0.1
					}
					return float64(m.calcMaxPopPerRegion(r)) * (1 - m.SoilExhaustion[r]) * multiplier
				})
				if nextRegion == -1 {
					// No suitable region found, so we have to split the tribe.
					// TODO: split the tribe. For now, we just stay in the same region.
					nextRegion = t.RegionID
					log.Printf("tribe %d has no suitable region to move to", t.ID)
				}
			}
			regionToTribes[nextRegion] = append(regionToTribes[nextRegion], t)
		}

		// Move all tribes that can move without conflict.
		for r, tribes := range regionToTribes {
			if len(tribes) == 1 {
				finalLocations[r] = tribes[0]
				continue
			}

			// Now we have to deconflict the regions.
			// We loop through all the tribes and non-aggressive tribes will
			// try to move to another region. If there are two or more aggressive
			// tribes attempting to move into the same region, we will have to
			// resolve the conflict.
			aggressiveTribes := make([]*Tribe, 0, len(tribes))
			otherTribes := make([]*Tribe, 0, len(tribes))
			for _, t := range tribes {
				if t.Aggressive {
					aggressiveTribes = append(aggressiveTribes, t)
				} else {
					otherTribes = append(otherTribes, t)
				}
			}

			if len(aggressiveTribes) == 1 {
				// If there is one aggressive tribe, it will move to the region
				// and all other tribes will be added to the list of tribes to relocate.
				finalLocations[r] = aggressiveTribes[0]
				nextRelocate = append(nextRelocate, otherTribes...)
			} else if len(aggressiveTribes) > 1 {
				// We let the aggressive tribes fight it out.
				var winner *Tribe
				for _, at := range aggressiveTribes {
					if winner == nil {
						winner = at
					} else {
						// Resolve combat.
						if m.resolveCombat(at, winner) {
							// The winner becomes the new winner, the previous winner
							// will be relocated and displaced.
							m.handleTribeDisplacement(winner)
							nextRelocate = append(nextRelocate, winner)
							winner = at
						} else {
							// The loser will be relocated and displaced.
							m.handleTribeDisplacement(at)
							nextRelocate = append(nextRelocate, at)
						}
					}
				}
				// The last winner will move to the region and the other tribes will
				// be added to the list of tribes to relocate.
				finalLocations[r] = winner
				nextRelocate = append(nextRelocate, otherTribes...)
			} else {
				// If there are no aggressive tribes, one can move to the region.
				// We use the first one, since it is the largest tribe.
				// The other tribes will be added to the list of tribes to relocate.
				finalLocations[r] = otherTribes[0]
				nextRelocate = append(nextRelocate, otherTribes[1:]...)
			}
		}

		if false {
			// TODO: Do a pass to check if the destination regions are suitable for
			// the tribes. If not, we have to split the tribe and add the new tribes
			// to the list of tribes to relocate.
			for r, t := range finalLocations {
				if t == nil {
					continue
				}

				// Check if the new region can sustain the tribe.
				// If not, we have to split the tribe.
				if maxPop := m.calcMaxPopPerRegion(r); maxPop < t.Population {
					// Split the tribe!
					diff := t.Population - maxPop
					newTribe := t.Split(m, diff)
					nextRelocate = append(nextRelocate, newTribe)
					log.Printf("tribe %d has split into two tribes. Population: %d, Max population: %d, Diff: %d", t.ID, t.Population, maxPop, diff)
					// Add the tribe to the object map? If we don't do this, we will run into a nil pointer.
				}
			}
		}

		// Continue with the tribes that need to be relocated.
		toRelocate = nextRelocate
	}

	// Now place the tribes in their final locations.
	for r, t := range finalLocations {
		if t == nil {
			continue
		}

		// Log the culture of the tribe.
		log.Printf("Tribe %d: %s", t.ID, t.Culture.Type)

		// Apply fatality chance during migration if the tribe has moved.
		if t.RegionID != r && m.MigrationFatalityChance > 0 {
			deaths := int(float64(t.Population) * m.MigrationFatalityChance)
			if deaths > 0 || (deaths == 0 && rand.Float64() < m.MigrationFatalityChance) {
				if deaths == 0 {
					deaths = 1
				}
				t.Population -= deaths
				log.Printf("tribe %d has lost %d people during migration (%d remaining)", t.ID, deaths, t.Population)
			}
		}

		// Check if the new region can sustain the tribe.
		// If not, we have to split the tribe. For now we kill part of the population.
		if maxPop := float64(m.calcMaxPopPerRegion(r)); maxPop < float64(t.Population) {
			deaths := t.Population - int(maxPop)
			t.Population -= deaths
			log.Printf("tribe %d has suffered from famine, losing %d people (%d remaining)", t.ID, deaths, t.Population)
		}

		// Move the culture to the new region.
		m.Cultures.SetIDAt(r, t.Culture.ID)
		m.Cultures.SetIDAt(t.RegionID, -1)

		// Move the tribe to the new region.
		m.Tribes.PlaceObjectAt(t, r)
		t.RegionID = r

		// Advance the path and if we have reached the destination, we will settle.
		if t.Path != nil {
			if t.Path.Next() != r {
				log.Printf("tribe %d is moving to region %d, which is not the next step in the path %d", t.ID, r, t.Path.Peek())
			}
			if t.Path.Done() {
				if t.Culture == nil || t.Culture.Language == nil {
					log.Printf("tribe %d has no culture or language", t.ID)
				}
				m.completeSettle(t)
			}
		}
	}
}

func (m *Civ) handleTribeVictory(t *Tribe, defender peopleThing) {
	// Choice between Sacking (Looting) and Capturing (Occupation).
	if rand.Float64() < 0.5 {
		// Capture!
		m.handleTribeCapture(t, defender)
	} else {
		// Sack!
		m.handleTribeSacking(t, defender)
	}
}

func (m *Civ) handleTribeCapture(t *Tribe, defender peopleThing) {
	// Capture the settlement/city.
	// The tribe becomes the new population / ruling class.
	defender.SetPopulation(defender.GetPopulation() + t.Population)
	t.Population = 0

	// Infrastructure damage (30% loss).
	if infra := defender.GetInfrastructure(); infra != nil && len(infra.Buildings) > 0 {
		damaged := int(float64(len(infra.Buildings)) * 0.3)
		if damaged > 0 {
			infra.Buildings = infra.Buildings[:len(infra.Buildings)-damaged]
		}
	}

	// Apply the tribe's culture to the settlement.
	defender.SetCulture(t.Culture)

	m.History.AddEvent("Capture", fmt.Sprintf("Tribe %d has captured %s and established itself as the new ruling class.", t.ID, defender.String()), t.Ref())
}

func (m *Civ) handleTribeSacking(t *Tribe, defender peopleThing) {
	// Sack the settlement/city.
	// Transfer some population (as slaves or new members).
	capturedPop := int(float64(defender.GetPopulation()) * 0.2)
	t.Population += capturedPop

	// Depopulate the defender.
	defender.SetPopulation(defender.GetPopulation() - capturedPop)

	// If the defender is very low on population, it might be fully sacked.
	if defender.GetPopulation() < 50 {
		m.History.AddEvent("Sacking", fmt.Sprintf("Tribe %d has fully sacked %s.", t.ID, defender.String()), t.Ref())
		defender.SetPopulation(0)
	} else {
		m.History.AddEvent("Sacking", fmt.Sprintf("Tribe %d has sacked %s.", t.ID, defender.String()), t.Ref())
	}
}

func (m *Civ) handleTribeDisplacement(t *Tribe) {
	// If the tribe is displaced, it loses some population and its path is disrupted.
	losses := int(float64(t.Population) * 0.1)
	t.Population -= losses
	t.Path = nil
	t.Settling = false
	m.History.AddEvent("Displacement", fmt.Sprintf("Tribe %d has been displaced and lost %d people.", t.ID, losses), t.Ref())
}
