package civ2

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/Flokey82/genetics"
	"github.com/Flokey82/genetics/geneticshuman"
)

type Gender = geneticshuman.Gender

const (
	GenderMale   = geneticshuman.GenderMale
	GenderFemale = geneticshuman.GenderFemale
)

// randGender returns a random gender.
func randGender() Gender {
	if rand.Intn(2) == 0 {
		return GenderFemale
	}
	return GenderMale
}

type ClampedVal float64

func (c *ClampedVal) Add(v float64) {
	*c = ClampedVal(math.Max(0, math.Min(1, float64(*c)+v)))
}

// LifeEvent represents a date and place in the world.
type LifeEvent struct {
	Year   int
	Day    int
	Region int
}

// IsSet returns true if the life event is set.
func (l LifeEvent) IsSet() bool {
	return l.Year != 0 || l.Day != 0 || l.Region != 0
}

// Person represents a person in the world.
type Person struct {
	ID          int                      // ID of the person
	Region      int                      // Location of the person
	Genes       genetics.Genes           // Genes.
	Personality geneticshuman.FiveFactor // Personality of the person
	Traits      geneticshuman.Trait      // Traits of the person
	City        *City                    // City of the person
	Culture     *Culture                 // Culture of the person
	Opinions    *Opinions                // Opinions of the person
	Conditions  *Conditions              // Conditions of the person
	Popularity  ClampedVal               // Popularity of the person (reputation, 0.0-1.0)
	Karma       ClampedVal               // Karma of the person (good/bad deeds, 0.0-1.0)

	// Todo: Allow different naming conventions.
	FirstName string
	LastName  string
	NickName  string
	Title     string // Title of the person.

	// Birth, death...
	Age   int // Age of the person.
	Birth LifeEvent
	Death LifeEvent

	// Pregnancy
	PregnancyCounter int     // Days of pregnancy
	Prengancy        *Person // baby

	// Gold.
	Gold float64

	// Family
	Mother   *Person
	Father   *Person
	Spouse   *Person
	Children []*Person

	// Artifacts
	Artifacts []*Artifact

	// Arcane & Emergent Drama
	ArcaneTalent    float64   // [0..1] ley-touched affinity (heritable)
	ArcaneSchool    string    // Dominant arcane school if ley-touched
	Archetype       string    // Emergent role ("Champion", "Tyrant", "Archmage", "Merchant Prince", "Martyr", "Avenger", "Master Artisan")
	Vows            []*Vow    // Personal quests, grudges, forbidden loves, masterwork fey moods
	Stress          float64   // [0..100] psychological pressure; >=100 triggers trait-driven Mental Break
	Education       string    // Adult education focus ("Diplomacy", "Martial", "Intrigue", "Stewardship", "Learning", "Arcane")
	TutorID         int       // Assigned childhood tutor/mentor ID
	TutorName       string    // Assigned childhood tutor/mentor name
	CourtRole       CourtRole // Active court/council role if serving a ruler
	CourtEntity     string    // Name of the realm/tribe/city whose court they serve
	UpbringingNotes []string       // Formative childhood, parenting & tutoring milestones
	Statuses        []PersonStatus // Persistent tagged statuses/quirks added or removed by events (e.g. "lunatic_nudist", "disgraced")
	Grudges         []Grudge       // Named personal grudges & slights (stolen goats, stolen artifacts, cruelty, betrayal) driving GOAP schemes
	Obsessions      []Obsession    // Romantic crushes, fixations & obsessions that can bloom into marriage or flip into burning hate
	upbringingStage int            // Tracks completed developmental milestones (ages 7, 11, 15, 18)
}

// Obsession tracks a character's intense romantic fixation ("Love" -> "Obsession" -> "Hatred")
// toward another person, driving courtship GOAP plans, marriage, or dark heartbreak spirals.
type Obsession struct {
	TargetID   int     `json:"target_id"`
	TargetName string  `json:"target_name"`
	Kind       string  `json:"kind"` // "Love", "Obsession", "Hatred"
	Reason     string  `json:"reason"`
	Year       int64   `json:"year"`
	Intensity  float64 `json:"intensity"` // 0..1
}

// SetObsession records or escalates a romantic fixation toward target.
func (p *Person) SetObsession(target *Person, kind, reason string, year int64, intensity float64) {
	if p == nil || target == nil || p == target {
		return
	}
	if kind == "" {
		kind = "Love"
	}
	if intensity <= 0 {
		intensity = 0.6
	}
	for i := range p.Obsessions {
		if p.Obsessions[i].TargetID == target.ID {
			p.Obsessions[i].Kind = kind
			if reason != "" {
				p.Obsessions[i].Reason = reason
			}
			p.Obsessions[i].Year = year
			p.Obsessions[i].Intensity = intensity
			p.Obsessions[i].TargetName = target.Name()
			return
		}
	}
	p.Obsessions = append(p.Obsessions, Obsession{
		TargetID:   target.ID,
		TargetName: target.Name(),
		Kind:       kind,
		Reason:     reason,
		Year:       year,
		Intensity:  intensity,
	})
	if len(p.Obsessions) > 6 {
		p.Obsessions = p.Obsessions[len(p.Obsessions)-6:]
	}
}

// TopObsession returns p's strongest non-hatred romantic obsession (or nil).
func (p *Person) TopObsession() *Obsession {
	if p == nil || len(p.Obsessions) == 0 {
		return nil
	}
	var best *Obsession
	for i := range p.Obsessions {
		o := &p.Obsessions[i]
		if o.Kind == "Hatred" {
			continue
		}
		if best == nil || o.Intensity > best.Intensity {
			best = o
		}
	}
	return best
}

// Grudge records a specific grievance held by a person against another individual
// (from petty thefts like a stolen goat to stolen heirlooms or failed murder attempts).
type Grudge struct {
	AgainstID   int     `json:"against_id"`
	AgainstName string  `json:"against_name"`
	Reason      string  `json:"reason"`
	Year        int64   `json:"year"`
	Severity    float64 `json:"severity"` // 0..1 (petty ~0.35, theft ~0.65, blood ~1.0)
}

// AddGrudge records or escalates a named personal grudge against target.
func (p *Person) AddGrudge(target *Person, reason string, year int64, severity float64) {
	if p == nil || target == nil || p == target || reason == "" {
		return
	}
	if severity <= 0 {
		severity = 0.5
	}
	for i := range p.Grudges {
		if p.Grudges[i].AgainstID == target.ID {
			if severity >= p.Grudges[i].Severity {
				p.Grudges[i].Reason = reason
				p.Grudges[i].Severity = severity
				p.Grudges[i].Year = year
				p.Grudges[i].AgainstName = target.Name()
			}
			return
		}
	}
	p.Grudges = append(p.Grudges, Grudge{
		AgainstID:   target.ID,
		AgainstName: target.Name(),
		Reason:      reason,
		Year:        year,
		Severity:    severity,
	})
	if len(p.Grudges) > 8 {
		p.Grudges = p.Grudges[len(p.Grudges)-8:]
	}
}

// TopGrudge returns the highest-severity grudge held by p, or nil if none.
func (p *Person) TopGrudge() *Grudge {
	if p == nil || len(p.Grudges) == 0 {
		return nil
	}
	best := &p.Grudges[0]
	for i := 1; i < len(p.Grudges); i++ {
		if p.Grudges[i].Severity > best.Severity {
			best = &p.Grudges[i]
		}
	}
	return best
}

// ClearGrudgeAgainst removes any recorded grudge against targetID.
func (p *Person) ClearGrudgeAgainst(targetID int) {
	if p == nil || targetID == 0 {
		return
	}
	out := p.Grudges[:0]
	for _, g := range p.Grudges {
		if g.AgainstID != targetID {
			out = append(out, g)
		}
	}
	p.Grudges = out
}

// PersonStatus represents a persistent, queryable tagged effect or quirk on a person
// (e.g., "lunatic_nudist", "haunted", "disgraced", "blessed") that packs can add,
// branch on, or remove later.
type PersonStatus struct {
	Tag         string `json:"tag"`
	Label       string `json:"label"`
	SinceYear   int64  `json:"since_year"`
	ExpiresYear int64  `json:"expires_year,omitempty"` // 0 = permanent until explicitly removed
	Source      string `json:"source,omitempty"`
}

// HasStatus reports whether p currently has an active status with the given tag.
func (p *Person) HasStatus(tag string, curYear int64) bool {
	if p == nil || tag == "" {
		return false
	}
	for _, st := range p.Statuses {
		if strings.EqualFold(st.Tag, tag) {
			if st.ExpiresYear == 0 || curYear <= st.ExpiresYear {
				return true
			}
		}
	}
	return false
}

// AddStatus adds or refreshes a tagged status on p.
func (p *Person) AddStatus(st PersonStatus) {
	if p == nil || st.Tag == "" {
		return
	}
	if st.Label == "" {
		st.Label = st.Tag
	}
	for i := range p.Statuses {
		if strings.EqualFold(p.Statuses[i].Tag, st.Tag) {
			p.Statuses[i] = st
			return
		}
	}
	p.Statuses = append(p.Statuses, st)
}

// RemoveStatus removes a tagged status from p. Returns true if removed.
func (p *Person) RemoveStatus(tag string) bool {
	if p == nil || tag == "" {
		return false
	}
	for i := range p.Statuses {
		if strings.EqualFold(p.Statuses[i].Tag, tag) {
			p.Statuses = append(p.Statuses[:i], p.Statuses[i+1:]...)
			return true
		}
	}
	return false
}

// VowKind classifies a person's driving personal arc.
type VowKind string

const (
	VowVengeance       VowKind = "Vengeance"
	VowProtectHome     VowKind = "Protect Home"
	VowReclaimHeirloom VowKind = "Reclaim Heirloom"
	VowBreakCurse      VowKind = "Break Curse"
	VowForbiddenLove   VowKind = "Forbidden Love"
	VowMasterwork      VowKind = "Fey Masterwork"
	VowSeizePower      VowKind = "Seize Power"
)

// Vow tracks an individual's personal motivation, target, causal origin, and resolution.
type Vow struct {
	Kind         VowKind         `json:"kind"`
	TargetRef    ObjectReference `json:"target_ref"`
	TargetName   string          `json:"target_name"`
	Description  string          `json:"description"`
	SwornYear    int64           `json:"sworn_year"`
	ResolvedYear int64           `json:"resolved_year,omitempty"`
	CauseEventID int             `json:"cause_event_id,omitempty"`
	Fulfilled    bool            `json:"fulfilled,omitempty"`
	Failed       bool            `json:"failed,omitempty"`
}

// triggerBereavementVows causes surviving children or spouse of a slain person to swear
// a Vow of Vengeance linked directly to causeEventID.
func (m *Civ) triggerBereavementVows(victim *Person, killerRef ObjectReference, killerName string, causeEventID int) {
	if victim == nil {
		return
	}
	year := m.Geo.Calendar.GetYear()
	candidates := make([]*Person, 0, len(victim.Children)+1)
	if victim.Spouse != nil && !victim.Spouse.Dead() {
		candidates = append(candidates, victim.Spouse)
	}
	for _, ch := range victim.Children {
		if ch != nil && !ch.Dead() && ch.Age >= 10 {
			candidates = append(candidates, ch)
		}
	}
	for _, avenger := range candidates {
		// Avoid duplicate vengeance vows against the same killer.
		dup := false
		for _, v := range avenger.Vows {
			if v.Kind == VowVengeance && v.TargetRef == killerRef {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		vow := &Vow{
			Kind:         VowVengeance,
			TargetRef:    killerRef,
			TargetName:   killerName,
			Description:  fmt.Sprintf("Swore to avenge %s against %s", victim.Name(), killerName),
			SwornYear:    year,
			CauseEventID: causeEventID,
		}
		avenger.Vows = append(avenger.Vows, vow)
		m.History.AddCausalEvent("vow",
			fmt.Sprintf("%s swore a solemn Vow of Vengeance against %s for the death of %s.",
				avenger.Name(), killerName, victim.Name()),
			avenger.Ref(), EventMeta{
				Participants: []ObjectReference{avenger.Ref(), victim.Ref(), killerRef},
				RegionID:     avenger.Region,
				CauseEventID: causeEventID,
				Tags:         []string{"vow", "vengeance", "tragic"},
				DramaWeight:  7.0,
			})
		break // One primary avenger keeps narratives focused!
	}
}

func (p *Person) GetID() int {
	return p.ID
}

// Ref returns the object reference of the person.
func (p *Person) Ref() ObjectReference {
	return ObjectReference{
		ID:   p.ID,
		Type: ObjectTypePerson,
	}
}

// String returns a string representation of the person.
func (p *Person) String() string {
	name := p.Name()
	if p.Title != "" {
		name = p.Title + " " + name
	}
	gender := "°"
	if p.Gender() == GenderFemale {
		gender = "♀"
	} else if p.Gender() == GenderMale {
		gender = "♂"
	}
	isDead := " "
	if p.Dead() {
		isDead = "†"
	}
	str := fmt.Sprintf("%s (%s%s%d) (P:%.1f, K:%.1f, G:%.1f, A:%d)", name, gender, isDead, p.Age, p.Popularity, p.Karma, p.Gold, len(p.Artifacts))
	if p.Traits != 0 {
		str += " [" + p.Traits.String() + "]"
	}
	return fmt.Sprintf("(%d) %s", p.ID, str)
}

func (p *Person) addArtifact(m *Civ, a *Artifact) {
	p.Artifacts = append(p.Artifacts, a)
	// Apply any condition (blessing, curse, etc.) from the artifact.
	if a.Condition != nil {
		if p.Conditions == nil {
			p.Conditions = NewConditions()
		}
		p.Conditions.Add(a.Condition, m, p)
	}
}

func (p *Person) removeArtifact(m *Civ, a *Artifact) {
	for i, art := range p.Artifacts {
		if art == a {
			p.Artifacts = append(p.Artifacts[:i], p.Artifacts[i+1:]...)
			// Remove any condition (blessing, curse, etc.) from the artifact.
			if a.Condition != nil && p.Conditions != nil {
				p.Conditions.Remove(a.Condition, true, m, p)
			}
			break
		}
	}
}

func (p *Person) transferArtifact(m *Civ, a *Artifact, to *Person) {
	p.removeArtifact(m, a)
	to.addArtifact(m, a)
	if a != nil && to != nil && m != nil {
		a.OwnerHistory = append(a.OwnerHistory, ArtifactOwnership{
			OwnerID:   to.ID,
			OwnerName: to.Name(),
			Year:      m.Geo.Calendar.GetYear(),
			How:       "inherited",
		})
		m.Archive.RecordPerson(to)
	}
}

func (p *Person) compare(other *Person) float64 {
	if p == nil || other == nil {
		return -1.0
	}
	if p == other {
		return 1.0
	}
	// Compute similarity in [-1, 1] from FiveFactor personality distance,
	// shared culture, and direct social opinion.
	diff := absFloat(float64(p.Personality.Openness-other.Personality.Openness)) +
		absFloat(float64(p.Personality.Conscientiousness-other.Personality.Conscientiousness)) +
		absFloat(float64(p.Personality.Extraversion-other.Personality.Extraversion)) +
		absFloat(float64(p.Personality.Agreeableness-other.Personality.Agreeableness)) +
		absFloat(float64(p.Personality.Neuroticism-other.Personality.Neuroticism))
	personalitySim := 1.0 - (diff / 250.0) // range [-1, 1]
	if personalitySim < -1.0 {
		personalitySim = -1.0
	}
	var opinion float64
	if p.Opinions != nil {
		opinion = p.Opinions.GetOpinion(other)
	}
	cultureBonus := 0.0
	if p.Culture != nil && other.Culture != nil && p.Culture.ID == other.Culture.ID {
		cultureBonus = 0.2
	}
	score := 0.5*personalitySim + 0.35*opinion + cultureBonus
	if score > 1.0 {
		return 1.0
	}
	if score < -1.0 {
		return -1.0
	}
	return score
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// Name returns the name of the person.
func (p *Person) Name() string {
	if p.FirstName == "" && p.LastName == "" {
		if p.NickName != "" {
			return p.NickName
		}
		return ""
	}
	if p.NickName != "" {
		return fmt.Sprintf("%s %q %s", p.FirstName, p.NickName, p.LastName)
	}
	return p.FirstName + " " + p.LastName
}

// Dead returns true if the person is dead.
func (p *Person) Dead() bool {
	return p.Death.IsSet()
}

// Gender returns the gender of the person.
func (p *Person) Gender() Gender {
	return geneticshuman.GetGender(&p.Genes)
}

const (
	ageOfAdulthood     = 18
	ageEndChildbearing = 45
	pregnancyDays      = 280 // for humans
)

func (m *Civ) newRandomPersonAt(r int, culture *Culture, gender Gender, parent *Person) *Person {
	// Random genes / gender.
	var genes genetics.Genes
	if parent != nil {
		genes = genetics.Mix(parent.Genes, genetics.NewRandom(), 1)
	} else {
		genes = genetics.NewRandom()
	}
	geneticshuman.SetGender(&genes, gender)

	lang := culture.Language

	// If the first/last name pool is large enough, we should
	// start reusing names because generating new names is expensive.
	var firstName string
	if poolSize := lang.GetFirstNamePoolSize(); poolSize > 100 && rand.Intn(poolSize) > 10 {
		firstName = lang.GetFirstName()
	}
	if firstName == "" {
		firstName = lang.MakeFirstName()
	}

	// Same for last names.
	var lastName string
	if parent != nil {
		lastName = parent.LastName
	} else if poolSize := lang.GetLastNamePoolSize(); poolSize > 300 && rand.Intn(poolSize) > 10 {
		lastName = lang.GetLastName()
	}
	if lastName == "" {
		lastName = lang.MakeLastName()
	}

	// Infer personality and traits from genes.
	fiveFactor := geneticshuman.GetFiveFactor(&genes)
	traits := geneticshuman.GetTraits(fiveFactor)

	// Pick an age safely (guard against parent.Age <= 16).
	var age int
	if parent != nil {
		maxChildAge := parent.Age - 16
		if maxChildAge > 1 {
			age = max(m.Rand.Intn(maxChildAge), parent.Age/2)
		} else if parent.Age > 1 {
			age = m.Rand.Intn(parent.Age)
		}
	} else {
		age = ageOfAdulthood + m.Rand.Intn(2*ageOfAdulthood)
	}

	p := &Person{
		ID:          m.getNextPersonID(),
		Culture:     culture,
		Opinions:    NewOpinions(),
		Genes:       genes,
		FirstName:   firstName,
		LastName:    lastName,
		Personality: fiveFactor,
		Traits:      traits,
		Age:         age,
		Region:      r,
		Birth: LifeEvent{
			Year:   int(m.Geo.Calendar.GetYear()) - age,
			Day:    rand.Intn(365),
			Region: r,
		},
	}

	// Assign as child to parent.
	if parent != nil {
		if parent.Gender() == GenderFemale {
			p.Mother = parent
		} else {
			p.Father = parent
		}
		parent.Children = append(parent.Children, p)
		m.awakenPersonArcaneTalent(p)
	}

	m.People = append(m.People, p)
	m.Archive.RecordPerson(p)
	if parent != nil {
		m.Archive.RecordPerson(parent)
	}
	return p
}

func (p *Person) isOfChildbearingAge() bool {
	return p.Age >= ageOfAdulthood && p.Age < ageEndChildbearing
}

func (p *Person) isEligibleSingle() bool {
	return p.Age > ageOfAdulthood && p.Spouse == nil
}

func (p *Person) canBePregnant() bool {
	return p.Gender() == GenderFemale && p.Spouse != nil && p.Prengancy == nil
}

func (p *Person) newPersonPregnancy(id int, father *Person) *Person {
	var genes genetics.Genes
	if father != nil {
		genes = genetics.Mix(p.Genes, father.Genes, 1)
	} else {
		genes = genetics.Mix(p.Genes, genetics.NewRandom(), 1)
	}
	geneticshuman.SetGender(&genes, randGender())

	fiveFactor := geneticshuman.GetFiveFactor(&genes)
	traits := geneticshuman.GetTraits(fiveFactor)

	child := &Person{
		ID:          id,
		Genes:       genes,
		Mother:      p,
		Father:      father,
		Personality: fiveFactor,
		Traits:      traits,
		Opinions:    NewOpinions(),
	}

	p.PregnancyCounter = pregnancyDays
	p.Prengancy = child
	return child
}

func isRelated(a, b *Person) bool {
	if a == b.Father || a == b.Mother || b == a.Father || b == a.Mother {
		return true
	}
	if (a.Father == nil && a.Mother == nil) || (b.Father == nil && b.Mother == nil) {
		return false
	}
	return a.Mother == b.Mother || a.Father == b.Father
}

type personNode struct {
	p    *Person
	next *personNode
	prev *personNode
}

func NewPersonQueue() *PersonQueue {
	return &PersonQueue{}
}

// PersonQueue is a simple FIFO queue based on a doubly linked list.
type PersonQueue struct {
	head, tail *personNode
	len        int
}

// Len returns the number of elements in the queue.
func (q *PersonQueue) Len() int {
	return q.len
}

// PushBack adds a new element to the back of the queue.
func (q *PersonQueue) PushBack(p *Person) {
	node := &personNode{p: p}
	if q.tail == nil {
		q.head = node
		q.tail = node
	} else {
		q.tail.next = node
		node.prev = q.tail
		q.tail = node
	}
	q.len++
}

// PopFront removes and returns the element at the front of the queue.
func (q *PersonQueue) PopFront() *Person {
	if q.head == nil {
		return nil
	}
	node := q.head
	q.head = node.next
	if q.head == nil {
		q.tail = nil
	} else {
		q.head.prev = nil
	}
	q.len--
	return node.p
}
