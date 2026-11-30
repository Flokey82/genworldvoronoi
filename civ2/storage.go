package civ2

import (
	"sort"

	"github.com/Flokey82/genworldvoronoi/geo"
)

// Storage holds resource quantities for a civilization entity, optionally
// bounded by MaxStorage (0 means unbounded).
type Storage struct {
	MaxStorage int
	Resources  map[*geo.Resource]int
}

func NewStorage() *Storage {
	return &Storage{
		MaxStorage: 10000,
		Resources:  make(map[*geo.Resource]int),
	}
}

func (s *Storage) TotalStored() int {
	total := 0
	for _, c := range s.Resources {
		total += c
	}
	return total
}

func (s *Storage) GetResource(res *geo.Resource) int {
	return s.Resources[res]
}

func (s *Storage) AddResources(r LocalResources) {
	for _, res := range r.Resources {
		s.AddResource(res, 1)
	}
}

func (s *Storage) AddResource(res *geo.Resource, count int) {
	if count <= 0 || res == nil {
		return
	}
	if s.MaxStorage > 0 {
		avail := s.MaxStorage - s.TotalStored()
		if avail <= 0 {
			return
		}
		if count > avail {
			count = avail
		}
	}
	s.Resources[res] += count
}

func (s *Storage) RemoveResource(res *geo.Resource, count int) bool {
	if s.Resources[res] < count {
		return false
	}
	s.Resources[res] -= count
	if s.Resources[res] <= 0 {
		delete(s.Resources, res)
	}
	return true
}

func (s *Storage) HasNOfType(rType geo.ResourceType, n int) bool {
	count := 0
	for res, c := range s.Resources {
		if res.Type == rType {
			count += c
		}
	}
	return count >= n
}

func (s *Storage) TakeNOfType(rType geo.ResourceType, n int) bool {
	if !s.HasNOfType(rType, n) {
		return false
	}
	// Sort matching resources by name for deterministic consumption order.
	var matching []*geo.Resource
	for res, c := range s.Resources {
		if res.Type == rType && c > 0 {
			matching = append(matching, res)
		}
	}
	sort.Slice(matching, func(i, j int) bool {
		return matching[i].Name < matching[j].Name
	})
	for _, res := range matching {
		c := s.Resources[res]
		if c >= n {
			s.Resources[res] -= n
			if s.Resources[res] <= 0 {
				delete(s.Resources, res)
			}
			return true
		}
		n -= c
		delete(s.Resources, res)
	}
	return true
}

func (s *Storage) HasAnyOfType(rType geo.ResourceType) bool {
	for res, c := range s.Resources {
		if res.Type == rType && c > 0 {
			return true
		}
	}
	return false
}
