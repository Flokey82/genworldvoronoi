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
	Archetype    string   `json:"archetype,omitempty"`
	ArcaneSchool string   `json:"arcane_school,omitempty"`
	ArcaneTalent float64  `json:"arcane_talent,omitempty"`
	Karma           float64  `json:"karma,omitempty"`
	Popularity      float64  `json:"popularity,omitempty"`
	Stress          float64  `json:"stress,omitempty"`
	Education       string   `json:"education,omitempty"`
	CourtRole       string   `json:"court_role,omitempty"`
	CourtEntity     string   `json:"court_entity,omitempty"`
	TutorName       string         `json:"tutor_name,omitempty"`
	UpbringingNotes []string       `json:"upbringing_notes,omitempty"`
	Statuses        []PersonStatus `json:"statuses,omitempty"`
	Grudges         []Grudge       `json:"grudges,omitempty"`
	Obsessions      []Obsession    `json:"obsessions,omitempty"`
	Vows            []*Vow         `json:"vows,omitempty"`
}

// EventRecord is an indexed causal historical event stored in the Archive.
type EventRecord struct {
	ID           int               `json:"id"`
	Year         int64             `json:"year"`
	Day          int64             `json:"day"`
	EraID        int               `json:"era_id,omitempty"`
	Type         string            `json:"type"`
	Message      string            `json:"message"`
	ObjectID     int               `json:"object_id"`
	ObjectType   byte              `json:"object_type"`
	Participants []ObjectReference `json:"participants,omitempty"`
	RegionID     int               `json:"region_id,omitempty"`
	CauseEventID int               `json:"cause_event_id,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	DramaWeight  float64           `json:"drama_weight,omitempty"`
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

// Archive maintains an indexed, persistent causal history of all individuals
// (living and deceased), historical events, wars, artifacts, wonders, leagues,
// arcane orders, and mythic threats for Legends-style lookup and storytelling.
type Archive struct {
	mu             sync.RWMutex
	people         map[int]*PersonRecord
	events         []*EventRecord
	eventByID      map[int]*EventRecord
	causeToEffects map[int][]int
	eventsByObj    map[ObjectReference][]*EventRecord
	nextEventID    int

	Wars          []*War          `json:"wars,omitempty"`
	Artifacts     []*Artifact     `json:"artifacts,omitempty"`
	Wonders       []*Wonder       `json:"wonders,omitempty"`
	TradeLeagues  []*TradeLeague  `json:"trade_leagues,omitempty"`
	ArcaneOrders  []*ArcaneOrder  `json:"arcane_orders,omitempty"`
	MythicThreats []*MythicThreat `json:"mythic_threats,omitempty"`
	Secrets       []*Secret       `json:"secrets,omitempty"`
	Hooks         []*Hook         `json:"hooks,omitempty"`
	Rumors        []*Rumor        `json:"rumors,omitempty"`
	Schemes       []*Scheme       `json:"schemes,omitempty"`
	GOAPArcs      []*GOAPArc      `json:"goap_arcs,omitempty"`
	Houses        []*DynasticHouse `json:"houses,omitempty"`
	HouseFeuds    []*HouseFeud     `json:"house_feuds,omitempty"`
	CreationMyths []*CreationMyth  `json:"creation_myths,omitempty"`
	Ballads       []*FolkBallad    `json:"ballads,omitempty"`
	Prophecies    []*Prophecy      `json:"prophecies,omitempty"`
	Ruins         []*Ruin          `json:"ruins,omitempty"`
	Expeditions   []*Expedition    `json:"expeditions,omitempty"`
	Plagues       []*Plague        `json:"plagues,omitempty"`
	Festivals     []*Festival      `json:"festivals,omitempty"`
}

// NewArchive creates an empty historical Archive.
func NewArchive() *Archive {
	return &Archive{
		people:         make(map[int]*PersonRecord),
		eventByID:      make(map[int]*EventRecord),
		causeToEffects: make(map[int][]int),
		eventsByObj:    make(map[ObjectReference][]*EventRecord),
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
	rec.Archetype = p.Archetype
	rec.ArcaneSchool = p.ArcaneSchool
	rec.ArcaneTalent = p.ArcaneTalent
	rec.Karma = float64(p.Karma)
	rec.Popularity = float64(p.Popularity)
	rec.Stress = p.Stress
	rec.Education = p.Education
	rec.CourtRole = string(p.CourtRole)
	rec.CourtEntity = p.CourtEntity
	rec.TutorName = p.TutorName
	if len(p.UpbringingNotes) > 0 {
		rec.UpbringingNotes = append([]string(nil), p.UpbringingNotes...)
	}
	if len(p.Statuses) > 0 {
		rec.Statuses = append([]PersonStatus(nil), p.Statuses...)
	}
	if len(p.Grudges) > 0 {
		rec.Grudges = append([]Grudge(nil), p.Grudges...)
	}
	if len(p.Obsessions) > 0 {
		rec.Obsessions = append([]Obsession(nil), p.Obsessions...)
	}
	if len(p.Vows) > 0 {
		rec.Vows = make([]*Vow, len(p.Vows))
		for i, v := range p.Vows {
			cp := *v
			rec.Vows[i] = &cp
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

// RecordEvent indexes a historical event in the archive's causal graph.
func (a *Archive) RecordEvent(ev *Event) {
	if a == nil || ev == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	id := ev.EventID
	if id <= a.nextEventID {
		a.nextEventID++
		id = a.nextEventID
		ev.EventID = id
	} else {
		a.nextEventID = id
	}
	rec := &EventRecord{
		ID:           id,
		Year:         ev.Year,
		Day:          ev.Day,
		Type:         ev.Type,
		Message:      ev.Msg,
		ObjectID:     ev.ID.ID,
		ObjectType:   ev.ID.Type,
		Participants: append([]ObjectReference(nil), ev.Participants...),
		RegionID:     ev.RegionID,
		CauseEventID: ev.CauseEventID,
		Tags:         append([]string(nil), ev.Tags...),
		DramaWeight:  ev.DramaWeight,
	}
	a.indexEventLocked(rec)
}

func (a *Archive) indexEventLocked(rec *EventRecord) {
	a.events = append(a.events, rec)
	a.eventByID[rec.ID] = rec
	if rec.CauseEventID > 0 {
		a.causeToEffects[rec.CauseEventID] = append(a.causeToEffects[rec.CauseEventID], rec.ID)
	}
	seen := make(map[ObjectReference]bool, len(rec.Participants)+1)
	primary := ObjectReference{ID: rec.ObjectID, Type: rec.ObjectType}
	a.eventsByObj[primary] = append(a.eventsByObj[primary], rec)
	seen[primary] = true
	for _, ref := range rec.Participants {
		if !seen[ref] {
			seen[ref] = true
			a.eventsByObj[ref] = append(a.eventsByObj[ref], rec)
		}
	}
}

// GetEvent returns a copy of an indexed event by ID.
func (a *Archive) GetEvent(id int) (*EventRecord, bool) {
	if a == nil {
		return nil, false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	ev, ok := a.eventByID[id]
	if !ok {
		return nil, false
	}
	cp := *ev
	return &cp, true
}

// GetCausalChain returns the connected causal lineage (ancestors + descendants)
// of an event ordered chronologically.
func (a *Archive) GetCausalChain(eventID int) []*EventRecord {
	if a == nil {
		return nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	start, ok := a.eventByID[eventID]
	if !ok {
		return nil
	}
	// Walk upward to root cause (bounded to avoid cycles).
	root := start
	for depth := 0; depth < 32 && root.CauseEventID > 0; depth++ {
		parent, ok := a.eventByID[root.CauseEventID]
		if !ok || parent.ID == root.ID {
			break
		}
		root = parent
	}
	// BFS downward from root.
	visited := map[int]bool{root.ID: true}
	queue := []*EventRecord{root}
	var chain []*EventRecord
	for len(queue) > 0 && len(chain) < 64 {
		cur := queue[0]
		queue = queue[1:]
		cp := *cur
		chain = append(chain, &cp)
		for _, childID := range a.causeToEffects[cur.ID] {
			if visited[childID] {
				continue
			}
			visited[childID] = true
			if ch, ok := a.eventByID[childID]; ok {
				queue = append(queue, ch)
			}
		}
	}
	sort.Slice(chain, func(i, j int) bool {
		if chain[i].Year != chain[j].Year {
			return chain[i].Year < chain[j].Year
		}
		return chain[i].ID < chain[j].ID
	})
	return chain
}

// SyncWorldState snapshots world-level historical registries (wars, artifacts,
// wonders, trade leagues, arcane orders, mythic threats) into the Archive.
func (a *Archive) SyncWorldState(m *Civ) {
	if a == nil || m == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Wars = append([]*War(nil), m.Wars...)
	a.Artifacts = append([]*Artifact(nil), m.Artifacts...)
	a.Wonders = append([]*Wonder(nil), m.Wonders...)
	a.TradeLeagues = append([]*TradeLeague(nil), m.TradeLeagues...)
	a.ArcaneOrders = append([]*ArcaneOrder(nil), m.ArcaneOrders...)
	a.MythicThreats = append([]*MythicThreat(nil), m.MythicThreats...)
	a.Secrets = append([]*Secret(nil), m.Secrets...)
	a.Hooks = append([]*Hook(nil), m.Hooks...)
	a.Rumors = append([]*Rumor(nil), m.Rumors...)
	a.Schemes = append([]*Scheme(nil), m.Schemes...)
	a.GOAPArcs = append([]*GOAPArc(nil), m.GOAPArcs...)
	a.Houses = append([]*DynasticHouse(nil), m.Houses...)
	a.HouseFeuds = append([]*HouseFeud(nil), m.HouseFeuds...)
	a.CreationMyths = append([]*CreationMyth(nil), m.CreationMyths...)
	a.Ballads = append([]*FolkBallad(nil), m.Ballads...)
	a.Prophecies = append([]*Prophecy(nil), m.Prophecies...)
	a.Ruins = append([]*Ruin(nil), m.Ruins...)
	a.Expeditions = append([]*Expedition(nil), m.Expeditions...)
	a.Plagues = append([]*Plague(nil), m.Plagues...)
	a.Festivals = append([]*Festival(nil), m.Festivals...)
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
	usedObjIndex := false
	if q.ObjectID != nil && q.ObjectType != nil {
		source = a.eventsByObj[ObjectReference{ID: *q.ObjectID, Type: *q.ObjectType}]
		usedObjIndex = true
	} else {
		source = a.events
	}

	needle := strings.ToLower(q.Text)
	var res []*EventRecord
	for _, ev := range source {
		if q.Type != "" && !strings.EqualFold(ev.Type, q.Type) {
			continue
		}
		if !usedObjIndex {
			if q.ObjectID != nil && ev.ObjectID != *q.ObjectID {
				continue
			}
			if q.ObjectType != nil && ev.ObjectType != *q.ObjectType {
				continue
			}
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
	People        []*PersonRecord `json:"people"`
	Events        []*EventRecord  `json:"events"`
	Wars          []*War          `json:"wars,omitempty"`
	Artifacts     []*Artifact     `json:"artifacts,omitempty"`
	Wonders       []*Wonder       `json:"wonders,omitempty"`
	TradeLeagues  []*TradeLeague  `json:"trade_leagues,omitempty"`
	ArcaneOrders  []*ArcaneOrder  `json:"arcane_orders,omitempty"`
	MythicThreats []*MythicThreat `json:"mythic_threats,omitempty"`
	Secrets       []*Secret       `json:"secrets,omitempty"`
	Hooks         []*Hook         `json:"hooks,omitempty"`
	Rumors        []*Rumor        `json:"rumors,omitempty"`
	Schemes       []*Scheme       `json:"schemes,omitempty"`
	GOAPArcs      []*GOAPArc      `json:"goap_arcs,omitempty"`
	Houses        []*DynasticHouse `json:"houses,omitempty"`
	HouseFeuds    []*HouseFeud     `json:"house_feuds,omitempty"`
	CreationMyths []*CreationMyth  `json:"creation_myths,omitempty"`
	Ballads       []*FolkBallad    `json:"ballads,omitempty"`
	Prophecies    []*Prophecy      `json:"prophecies,omitempty"`
	Ruins         []*Ruin          `json:"ruins,omitempty"`
	Expeditions   []*Expedition    `json:"expeditions,omitempty"`
	Plagues       []*Plague        `json:"plagues,omitempty"`
	Festivals     []*Festival      `json:"festivals,omitempty"`
}

// SaveJSON persists the entire causal archive and world registries to a JSON file.
func (a *Archive) SaveJSON(path string) error {
	a.mu.RLock()
	dump := archiveDump{
		People:        make([]*PersonRecord, 0, len(a.people)),
		Events:        make([]*EventRecord, len(a.events)),
		Wars:          a.Wars,
		Artifacts:     a.Artifacts,
		Wonders:       a.Wonders,
		TradeLeagues:  a.TradeLeagues,
		ArcaneOrders:  a.ArcaneOrders,
		MythicThreats: a.MythicThreats,
		Secrets:       a.Secrets,
		Hooks:         a.Hooks,
		Rumors:        a.Rumors,
		Schemes:       a.Schemes,
		GOAPArcs:      a.GOAPArcs,
		Houses:        a.Houses,
		HouseFeuds:    a.HouseFeuds,
		CreationMyths: a.CreationMyths,
		Ballads:       a.Ballads,
		Prophecies:    a.Prophecies,
		Ruins:         a.Ruins,
		Expeditions:   a.Expeditions,
		Plagues:       a.Plagues,
		Festivals:     a.Festivals,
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
		a.indexEventLocked(ev)
		if ev.ID > a.nextEventID {
			a.nextEventID = ev.ID
		}
	}
	a.Wars = dump.Wars
	a.Artifacts = dump.Artifacts
	a.Wonders = dump.Wonders
	a.TradeLeagues = dump.TradeLeagues
	a.ArcaneOrders = dump.ArcaneOrders
	a.MythicThreats = dump.MythicThreats
	a.Secrets = dump.Secrets
	a.Hooks = dump.Hooks
	a.Rumors = dump.Rumors
	a.Schemes = dump.Schemes
	a.GOAPArcs = dump.GOAPArcs
	a.Houses = dump.Houses
	a.HouseFeuds = dump.HouseFeuds
	a.CreationMyths = dump.CreationMyths
	a.Ballads = dump.Ballads
	a.Prophecies = dump.Prophecies
	a.Ruins = dump.Ruins
	a.Expeditions = dump.Expeditions
	a.Plagues = dump.Plagues
	a.Festivals = dump.Festivals
	return a, nil
}
