package civ2

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
)

// PersonRecord is an immutable-friendly snapshot of a historical or living
// individual stored in the Archive so their life and fate remain queryable
// even after death and removal from the active simulation slice.
type PersonRecord struct {
	ID           int      `json:"id"`
	FirstName    string   `json:"first_name"`
	LastName     string   `json:"last_name"`
	NickName     string   `json:"nick_name,omitempty"`
	FullName     string   `json:"full_name"`
	Title        string   `json:"title,omitempty"`
	Gender       string   `json:"gender"`
	CultureID    int      `json:"culture_id"`
	CultureName  string   `json:"culture_name,omitempty"`
	Region       int      `json:"region"`
	Age          int      `json:"age"`
	Alive        bool     `json:"alive"`
	BirthYear    int      `json:"birth_year"`
	BirthDay     int      `json:"birth_day"`
	BirthRegion  int      `json:"birth_region"`
	DeathYear    int      `json:"death_year,omitempty"`
	DeathDay     int      `json:"death_day,omitempty"`
	DeathRegion  int      `json:"death_region,omitempty"`
	CauseOfDeath string   `json:"cause_of_death,omitempty"`
	FatherID     int      `json:"father_id,omitempty"`
	MotherID     int      `json:"mother_id,omitempty"`
	SpouseID     int      `json:"spouse_id,omitempty"`
	ChildrenIDs  []int    `json:"children_ids,omitempty"`
	Artifacts    []string `json:"artifacts,omitempty"`
}

// EventRecord is an indexed historical event stored in the Archive.
type EventRecord struct {
	ID         int    `json:"id"`
	Year       int64  `json:"year"`
	Day        int64  `json:"day"`
	Type       string `json:"type"`
	Message    string `json:"message"`
	ObjectID   int    `json:"object_id"`
	ObjectType byte   `json:"object_type"`
}

// PersonBiography bundles a person's record with their chronological life
// events and resolved family links.
type PersonBiography struct {
	Person   *PersonRecord   `json:"person"`
	Father   *PersonRecord   `json:"father,omitempty"`
	Mother   *PersonRecord   `json:"mother,omitempty"`
	Spouse   *PersonRecord   `json:"spouse,omitempty"`
	Children []*PersonRecord `json:"children,omitempty"`
	Events   []*EventRecord  `json:"events"`
}

// PersonQuery filters individuals in Archive.SearchPeople.
type PersonQuery struct {
	NameContains string
	Alive        *bool
	CultureID    *int
	Region       *int
	Limit        int
}

// EventQuery filters historical events in Archive.SearchEvents.
type EventQuery struct {
	Type        string
	Text        string
	ObjectID    *int
	ObjectType  *byte
	YearMin     *int64
	YearMax     *int64
	Limit       int
}

// Archive maintains an indexed, persistent history of all individuals (living
// and deceased) and historical events for Legends-style lookup.
type Archive struct {
	mu           sync.RWMutex
	people       map[int]*PersonRecord
	events       []*EventRecord
	eventsByObj  map[ObjectReference][]*EventRecord
	nextEventID  int
}

// NewArchive creates an empty historical Archive.
func NewArchive() *Archive {
	return &Archive{
		people:      make(map[int]*PersonRecord),
		eventsByObj: make(map[ObjectReference][]*EventRecord),
	}
}

func snapshotPerson(p *Person, causeOfDeath string) *PersonRecord {
	if p == nil {
		return nil
	}
	rec := &PersonRecord{
		ID:          p.ID,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		NickName:    p.NickName,
		FullName:    p.Name(),
		Title:       p.Title,
		Region:      p.Region,
		Age:         p.Age,
		Alive:       !p.Dead(),
		BirthYear:   p.Birth.Year,
		BirthDay:    p.Birth.Day,
		BirthRegion: p.Birth.Region,
		DeathYear:   p.Death.Year,
		DeathDay:    p.Death.Day,
		DeathRegion: p.Death.Region,
		CauseOfDeath: causeOfDeath,
		CultureID:   -1,
	}
	if p.Gender() == GenderFemale {
		rec.Gender = "female"
	} else {
		rec.Gender = "male"
	}
	if p.Culture != nil {
		rec.CultureID = p.Culture.ID
		rec.CultureName = p.Culture.Name
	}
	if p.Father != nil {
		rec.FatherID = p.Father.ID
	}
	if p.Mother != nil {
		rec.MotherID = p.Mother.ID
	}
	if p.Spouse != nil {
		rec.SpouseID = p.Spouse.ID
	}
	if len(p.Children) > 0 {
		rec.ChildrenIDs = make([]int, 0, len(p.Children))
		for _, ch := range p.Children {
			if ch != nil {
				rec.ChildrenIDs = append(rec.ChildrenIDs, ch.ID)
			}
		}
	}
	if len(p.Artifacts) > 0 {
		rec.Artifacts = make([]string, 0, len(p.Artifacts))
		for _, a := range p.Artifacts {
			if a != nil {
				rec.Artifacts = append(rec.Artifacts, a.Name)
			}
		}
	}
	return rec
}

// RecordPerson inserts or updates a person's record in the archive.
func (a *Archive) RecordPerson(p *Person) {
	if a == nil || p == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var prevCause string
	if existing, ok := a.people[p.ID]; ok {
		prevCause = existing.CauseOfDeath
	}
	a.people[p.ID] = snapshotPerson(p, prevCause)
}

// RecordDeath records a person's final state and cause of death in the archive.
func (a *Archive) RecordDeath(p *Person, cause string) {
	if a == nil || p == nil {
		return
	}
	if cause == "" {
		cause = "natural causes"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := snapshotPerson(p, cause)
	rec.Alive = false
	a.people[p.ID] = rec
}

// RecordEvent indexes a historical event in the archive.
func (a *Archive) RecordEvent(ev *Event) {
	if a == nil || ev == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nextEventID++
	rec := &EventRecord{
		ID:         a.nextEventID,
		Year:       ev.Year,
		Day:        ev.Day,
		Type:       ev.Type,
		Message:    ev.Msg,
		ObjectID:   ev.ID.ID,
		ObjectType: ev.ID.Type,
	}
	a.events = append(a.events, rec)
	a.eventsByObj[ev.ID] = append(a.eventsByObj[ev.ID], rec)
}

// GetPerson returns the archived record for person ID (living or deceased).
func (a *Archive) GetPerson(id int) (*PersonRecord, bool) {
	if a == nil {
		return nil, false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	rec, ok := a.people[id]
	if !ok {
		return nil, false
	}
	cp := *rec
	return &cp, true
}

// GetPersonBiography returns the full biography, family links, and event
// timeline for any living or deceased person by ID.
func (a *Archive) GetPersonBiography(id int) (*PersonBiography, bool) {
	if a == nil {
		return nil, false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	rec, ok := a.people[id]
	if !ok {
		return nil, false
	}
	cp := *rec
	bio := &PersonBiography{
		Person: &cp,
	}
	if rec.FatherID != 0 {
		if f, ok := a.people[rec.FatherID]; ok {
			fc := *f
			bio.Father = &fc
		}
	}
	if rec.MotherID != 0 {
		if m, ok := a.people[rec.MotherID]; ok {
			mc := *m
			bio.Mother = &mc
		}
	}
	if rec.SpouseID != 0 {
		if s, ok := a.people[rec.SpouseID]; ok {
			sc := *s
			bio.Spouse = &sc
		}
	}
	for _, cid := range rec.ChildrenIDs {
		if ch, ok := a.people[cid]; ok {
			cc := *ch
			bio.Children = append(bio.Children, &cc)
		}
	}
	ref := ObjectReference{ID: id, Type: ObjectTypePerson}
	if evs := a.eventsByObj[ref]; len(evs) > 0 {
		bio.Events = make([]*EventRecord, len(evs))
		copy(bio.Events, evs)
	}
	return bio, true
}

// SearchPeople queries archived people (living and deceased) matching q.
func (a *Archive) SearchPeople(q PersonQuery) []*PersonRecord {
	if a == nil {
		return nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()

	needle := strings.ToLower(q.NameContains)
	var res []*PersonRecord
	for _, rec := range a.people {
		if q.Alive != nil && rec.Alive != *q.Alive {
			continue
		}
		if q.CultureID != nil && rec.CultureID != *q.CultureID {
			continue
		}
		if q.Region != nil && rec.Region != *q.Region {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(rec.FullName), needle) &&
			!strings.Contains(strings.ToLower(rec.Title), needle) {
			continue
		}
		cp := *rec
		res = append(res, &cp)
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].ID < res[j].ID
	})
	if q.Limit > 0 && len(res) > q.Limit {
		res = res[:q.Limit]
	}
	return res
}

// SearchEvents queries archived historical events matching q.
func (a *Archive) SearchEvents(q EventQuery) []*EventRecord {
	if a == nil {
		return nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()

	var source []*EventRecord
	if q.ObjectID != nil && q.ObjectType != nil {
		source = a.eventsByObj[ObjectReference{ID: *q.ObjectID, Type: *q.ObjectType}]
	} else {
		source = a.events
	}

	needle := strings.ToLower(q.Text)
	var res []*EventRecord
	for _, ev := range source {
		if q.Type != "" && !strings.EqualFold(ev.Type, q.Type) {
			continue
		}
		if q.ObjectID != nil && ev.ObjectID != *q.ObjectID {
			continue
		}
		if q.ObjectType != nil && ev.ObjectType != *q.ObjectType {
			continue
		}
		if q.YearMin != nil && ev.Year < *q.YearMin {
			continue
		}
		if q.YearMax != nil && ev.Year > *q.YearMax {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(ev.Message), needle) {
			continue
		}
		cp := *ev
		res = append(res, &cp)
	}
	if q.Limit > 0 && len(res) > q.Limit {
		res = res[len(res)-q.Limit:]
	}
	return res
}

// Stats returns counts of total people, living people, deceased people, and events.
func (a *Archive) Stats() (totalPeople, living, deceased, totalEvents int) {
	if a == nil {
		return 0, 0, 0, 0
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	totalPeople = len(a.people)
	for _, p := range a.people {
		if p.Alive {
			living++
		} else {
			deceased++
		}
	}
	totalEvents = len(a.events)
	return
}

type archiveDump struct {
	People []*PersonRecord `json:"people"`
	Events []*EventRecord  `json:"events"`
}

// SaveJSON persists the entire people and events archive to a JSON file.
func (a *Archive) SaveJSON(path string) error {
	a.mu.RLock()
	dump := archiveDump{
		People: make([]*PersonRecord, 0, len(a.people)),
		Events: make([]*EventRecord, len(a.events)),
	}
	for _, p := range a.people {
		cp := *p
		dump.People = append(dump.People, &cp)
	}
	sort.Slice(dump.People, func(i, j int) bool {
		return dump.People[i].ID < dump.People[j].ID
	})
	copy(dump.Events, a.events)
	a.mu.RUnlock()

	data, err := json.MarshalIndent(dump, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// LoadJSON loads a previously saved JSON archive file into a new Archive.
func LoadJSON(path string) (*Archive, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var dump archiveDump
	if err := json.Unmarshal(data, &dump); err != nil {
		return nil, err
	}
	a := NewArchive()
	for _, p := range dump.People {
		a.people[p.ID] = p
	}
	for _, ev := range dump.Events {
		a.events = append(a.events, ev)
		ref := ObjectReference{ID: ev.ObjectID, Type: ev.ObjectType}
		a.eventsByObj[ref] = append(a.eventsByObj[ref], ev)
		if ev.ID > a.nextEventID {
			a.nextEventID = ev.ID
		}
	}
	return a, nil
}
