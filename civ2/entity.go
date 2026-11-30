package civ2

import (
	"math/rand"

	"github.com/Flokey82/genetics/geneticshuman"
)

// BaseEntity represents common fields and methods for simulation entities.
type BaseEntity struct {
	ID         int
	Name       string
	Population int
	Culture    *Culture
	Type       byte // ObjectType
	*Storage
	*GoverningPeople
	*Infrastructure
	*ConstructionQueue
	*Military
	Regions   []int
	regionSet map[int]struct{}
	People    []*Person
}

func (b BaseEntity) GetType() byte {
	return b.Type
}

func (b BaseEntity) GetID() int {
	return b.ID
}

// GetRegionID returns the map region index for this entity (ID for stationary entities;
// overridden by Tribe to return Tribe.RegionID).
func (b BaseEntity) GetRegionID() int {
	return b.ID
}

func (b BaseEntity) Ref() ObjectReference {
	return ObjectReference{
		ID:   b.ID,
		Type: b.Type,
	}
}

func (b *BaseEntity) GetPopulation() int {
	return b.Population
}

func (b *BaseEntity) SetPopulation(pop int) {
	b.Population = pop
}

func (b *BaseEntity) GetCulture() *Culture {
	return b.Culture
}

func (b *BaseEntity) SetCulture(c *Culture) {
	b.Culture = c
}

func (b *BaseEntity) GetStorage() *Storage {
	return b.Storage
}

func (b *BaseEntity) GetGoverningPeople() *GoverningPeople {
	return b.GoverningPeople
}

func (b *BaseEntity) GetInfrastructure() *Infrastructure {
	return b.Infrastructure
}

func (b *BaseEntity) GetConstructionQueue() *ConstructionQueue {
	return b.ConstructionQueue
}

func (b *BaseEntity) GetMilitary() *Military {
	return b.Military
}

func (b *BaseEntity) GetRegions() []int {
	return b.Regions
}

func (b *BaseEntity) AddRegion(r int) {
	if b.regionSet == nil {
		b.regionSet = make(map[int]struct{}, len(b.Regions)+8)
		for _, existing := range b.Regions {
			b.regionSet[existing] = struct{}{}
		}
	}
	if _, ok := b.regionSet[r]; ok {
		return
	}
	b.regionSet[r] = struct{}{}
	b.Regions = append(b.Regions, r)
}

func (b *BaseEntity) RemoveRegion(r int) {
	if b.regionSet != nil {
		if _, ok := b.regionSet[r]; !ok {
			return
		}
		delete(b.regionSet, r)
	}
	for i, reg := range b.Regions {
		if reg == r {
			b.Regions = append(b.Regions[:i], b.Regions[i+1:]...)
			return
		}
	}
}

// ClearRegions resets the entity's owned regions list and lookup set.
func (b *BaseEntity) ClearRegions() {
	b.Regions = b.Regions[:0]
	clear(b.regionSet)
}

func (b *BaseEntity) GetPeople() []*Person {
	// Return living people belonging to this entity.
	var alive []*Person
	for _, p := range b.People {
		if p != nil && !p.Dead() {
			alive = append(alive, p)
		}
	}
	b.People = alive
	return alive
}

func (b *BaseEntity) NewRandomPerson(m *Civ, gender geneticshuman.Gender) *Person {
	p := m.newRandomPersonAt(b.GetRegionID(), b.Culture, gender, nil)
	if p != nil {
		b.People = append(b.People, p)
	}
	return p
}

func (b *BaseEntity) NewRandomChild(m *Civ, gender geneticshuman.Gender, parent *Person) *Person {
	p := m.newRandomPersonAt(b.GetRegionID(), b.Culture, gender, parent)
	if p != nil {
		b.People = append(b.People, p)
	}
	return p
}

func (b *BaseEntity) String() string {
	return b.Name
}

// Grow handles population growth for the entity.
func (b *BaseEntity) Grow(nDays int, growthRate float64) {
	// Apply infrastructure modifiers.
	growthRate += b.GetGrowthModifier()

	if growth := calcPopulationGrowth(b.Population, growthRate, nDays); growth >= 1 {
		b.Population += int(growth)
	} else if rand.Float64() < growth {
		b.Population++
	}

	// Cap population if it's a city.
	if b.Type == ObjectTypeCity {
		if maxPop := b.GetMaxPopulation(); b.Population > maxPop {
			b.Population = maxPop
		}
	}
}

func (b *BaseEntity) GetGrowthModifier() float64 {
	var modifier float64
	if b.Infrastructure != nil {
		for _, building := range b.Infrastructure.Buildings {
			if building == BlueprintAquaeduct {
				modifier += 0.002 // +0.2% growth
			}
		}
	}
	return modifier
}

func (b *BaseEntity) GetMaxPopulation() int {
	baseMax := 5000 // Base limit for a settlement
	if b.Infrastructure != nil {
		for _, building := range b.Infrastructure.Buildings {
			if building == BlueprintGranary {
				baseMax += 5000
			} else if building == BlueprintHut {
				baseMax += 100
			}
		}
	}
	return baseMax
}
