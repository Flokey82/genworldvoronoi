package civ2

import (
	"fmt"

	"github.com/Flokey82/genetics/geneticshuman"
)

// tickUpbringing shapes children (ages 4-17) through parental love or cruelty,
// childhood bereavement/trauma, and formal tutoring — creating nature-vs-nurture
// character arcs (mirroring a harsh parent OR growing up despising cruelty!).
func (m *Civ) tickUpbringing(p *Person) {
	if p == nil || p.Dead() || p.Age < 4 || p.Age > ageOfAdulthood {
		return
	}

	// Stage 1 (~age 7): Early Parental Influence (Mirror vs. Rejection!).
	if p.Age >= 7 && p.upbringingStage < 1 {
		p.upbringingStage = 1
		m.applyParentalInfluence(p)
	}

	// Stage 2 (~age 12): Tutoring & Education Molding.
	if p.Age >= 12 && p.upbringingStage < 2 {
		p.upbringingStage = 2
		m.applyTutoringInfluence(p)
	}

	// Stage 3 (age 18): Coming of Age & Finalized Education Focus.
	if p.Age >= ageOfAdulthood && p.upbringingStage < 3 {
		p.upbringingStage = 3
		m.finalizeEducation(p)
	}
}

func (m *Civ) applyParentalInfluence(child *Person) {
	// Identify primary living (or recently remembered) parent.
	var parent *Person
	switch {
	case child.Mother != nil && !child.Mother.Dead():
		parent = child.Mother
	case child.Father != nil && !child.Father.Dead():
		parent = child.Father
	case child.Mother != nil:
		parent = child.Mother
	case child.Father != nil:
		parent = child.Father
	}

	// Check childhood orphanhood / bereavement trauma first.
	bothDead := (child.Mother == nil || child.Mother.Dead()) && (child.Father == nil || child.Father.Dead())
	oneDead := (child.Mother != nil && child.Mother.Dead()) || (child.Father != nil && child.Father.Dead())
	if bothDead && (child.Mother != nil || child.Father != nil) {
		child.Traits |= geneticshuman.TraitCareful
		child.Traits &^= geneticshuman.TraitCareless
		note := "Orphaned young, learning fierce self-reliance in a hard world"
		child.UpbringingNotes = append(child.UpbringingNotes, note)
		child.Stress = min(100.0, child.Stress+15.0)
		m.Archive.RecordPerson(child)
		return
	}
	if parent == nil {
		return
	}

	// Genetic temperament shapes whether the child mirrors or rebels against the parent!
	agreeable := float64(child.Personality.Agreeableness) / 100.0
	openness := float64(child.Personality.Openness) / 100.0

	switch {
	case parent.Traits.HasTrait(geneticshuman.TraitCruel) || parent.Traits.HasTrait(geneticshuman.TraitAggressive):
		// Mirror vs. Rejection of a cruel/harsh parent!
		rejectChance := 0.35 + agreeable*0.45 + openness*0.15
		if m.Rand.Float64() < rejectChance {
			// REJECTION: grows up despising cruelty!
			child.Traits &^= geneticshuman.TraitCruel
			child.Traits |= geneticshuman.TraitKind | geneticshuman.TraitBrave
			child.Karma.Add(0.20)
			note := fmt.Sprintf("Raised by a harsh parent (%s), grew up despising cruelty and swearing to rule with mercy", parent.Name())
			child.UpbringingNotes = append(child.UpbringingNotes, note)
			ev := m.History.AddCausalEvent("upbringing",
				fmt.Sprintf("Growing up under %s's cruel hand, young %s came to despise tyranny and vowed never to become the same monster.",
					parent.Name(), child.Name()),
				child.Ref(), EventMeta{
					Participants: []ObjectReference{child.Ref(), parent.Ref()},
					RegionID:     child.Region,
					Tags:         []string{"upbringing", "triumphant", "compassion"},
					DramaWeight:  6.2,
				})
			if child.Opinions != nil {
				child.Opinions.AddOpinion(parent, -0.55, ev)
			}
		} else {
			// MIRROR: hardens into cruelty as well!
			child.Traits |= geneticshuman.TraitCruel
			child.Traits &^= geneticshuman.TraitKind
			child.Karma.Add(-0.18)
			note := fmt.Sprintf("Hardened by %s's brutal discipline, learned to command through fear", parent.Name())
			child.UpbringingNotes = append(child.UpbringingNotes, note)
			m.History.AddCausalEvent("upbringing",
				fmt.Sprintf("Shaped by %s's harsh upbringing, young %s hardened into a cold and merciless youth.",
					parent.Name(), child.Name()),
				child.Ref(), EventMeta{
					Participants: []ObjectReference{child.Ref(), parent.Ref()},
					RegionID:     child.Region,
					Tags:         []string{"upbringing", "tragic", "cruelty"},
					DramaWeight:  5.5,
				})
		}

	case parent.Traits.HasTrait(geneticshuman.TraitKind) || parent.Traits.HasTrait(geneticshuman.TraitHonest):
		// Loving / honorable upbringing!
		child.Traits |= geneticshuman.TraitKind
		child.Traits &^= geneticshuman.TraitCruel
		if parent.Traits.HasTrait(geneticshuman.TraitHonest) {
			child.Traits |= geneticshuman.TraitHonest
			child.Traits &^= geneticshuman.TraitDeceptive
		}
		child.Karma.Add(0.12)
		note := fmt.Sprintf("Nurtured by %s's warmth and integrity", parent.Name())
		child.UpbringingNotes = append(child.UpbringingNotes, note)
		if child.Opinions != nil {
			child.Opinions.AddOpinion(parent, 0.65, nil)
		}

	case parent.Traits.HasTrait(geneticshuman.TraitParanoid) || parent.Traits.HasTrait(geneticshuman.TraitDeceptive):
		if m.Rand.Float64() < 0.55 {
			child.Traits |= geneticshuman.TraitDeceptive | geneticshuman.TraitCareful
			child.Traits &^= geneticshuman.TraitTrusting
			child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Taught by %s to trust no one and read every shadow in court", parent.Name()))
		} else {
			child.Traits |= geneticshuman.TraitParanoid
			child.Traits &^= geneticshuman.TraitTrusting
			child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Inherited %s's deep suspicion of courtiers and strangers", parent.Name()))
		}
	}

	if oneDead && !bothDead {
		child.UpbringingNotes = append(child.UpbringingNotes, "Shadowed early by the loss of a parent")
	}
	m.Archive.RecordPerson(child)
}

func (m *Civ) findPersonByID(id int) *Person {
	if id <= 0 {
		return nil
	}
	for _, p := range m.People {
		if p != nil && p.ID == id {
			return p
		}
	}
	return nil
}

func (m *Civ) applyTutoringInfluence(child *Person) {
	tutor := m.findPersonByID(child.TutorID)
	if tutor == nil || tutor.Dead() {
		// Fall back to a living parent if no court tutor was assigned.
		if child.Mother != nil && !child.Mother.Dead() {
			tutor = child.Mother
		} else if child.Father != nil && !child.Father.Dead() {
			tutor = child.Father
		}
	}
	if tutor == nil {
		return
	}
	child.TutorID = tutor.ID
	child.TutorName = tutor.Name()

	switch {
	case tutor.ArcaneTalent >= 0.45 && m.MagicLevel != MagicNone:
		child.Education = "Arcane"
		child.ArcaneTalent = max(child.ArcaneTalent, 0.30+m.Rand.Float64()*0.35)
		if child.ArcaneSchool == "" {
			child.ArcaneSchool = tutor.ArcaneSchool
		}
		child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Tutored in %s mysteries by %s", child.ArcaneSchool, tutor.Name()))

	case tutor.Traits.HasTrait(geneticshuman.TraitDeceptive) || tutor.CourtRole == RoleSpymaster:
		child.Education = "Intrigue"
		child.Traits |= geneticshuman.TraitDeceptive | geneticshuman.TraitCareful
		child.Traits &^= geneticshuman.TraitTrusting
		note := fmt.Sprintf("Groomed in courtly intrigue and subtle manipulation by %s", tutor.Name())
		child.UpbringingNotes = append(child.UpbringingNotes, note)
		if tutor.Traits.HasTrait(geneticshuman.TraitCruel) {
			m.History.AddCausalEvent("upbringing",
				fmt.Sprintf("Behind closed doors, tutor %s corrupted young %s's mind with ruthless schemes and whispered cynicism.",
					tutor.Name(), child.Name()),
				child.Ref(), EventMeta{
					Participants: []ObjectReference{child.Ref(), tutor.Ref()},
					RegionID:     child.Region,
					Tags:         []string{"upbringing", "corruption", "intrigue", "tragic"},
					DramaWeight:  6.0,
				})
		}

	case tutor.Traits.HasTrait(geneticshuman.TraitBrave) || tutor.CourtRole == RoleMarshal:
		child.Education = "Martial"
		child.Traits |= geneticshuman.TraitBrave
		child.Traits &^= geneticshuman.TraitCowardly
		child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Drilled in arms and battlefield command by %s", tutor.Name()))

	case tutor.Traits.HasTrait(geneticshuman.TraitKind) || tutor.Traits.HasTrait(geneticshuman.TraitHonest):
		child.Education = "Diplomacy"
		wasCruel := child.Traits.HasTrait(geneticshuman.TraitCruel)
		child.Traits |= geneticshuman.TraitHonest
		child.Traits &^= geneticshuman.TraitCruel
		if wasCruel {
			child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Steered away from bitterness by benevolent mentor %s", tutor.Name()))
			m.History.AddCausalEvent("upbringing",
				fmt.Sprintf("Through years of patient counsel, mentor %s steered young %s away from cruelty toward honorable statesmanship.",
					tutor.Name(), child.Name()),
				child.Ref(), EventMeta{
					Participants: []ObjectReference{child.Ref(), tutor.Ref()},
					RegionID:     child.Region,
					Tags:         []string{"upbringing", "counsel", "triumphant"},
					DramaWeight:  6.0,
				})
		} else {
			child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Educated in statecraft and empathy by %s", tutor.Name()))
		}

	case tutor.Gold > 120:
		child.Education = "Stewardship"
		child.Traits |= geneticshuman.TraitCareful
		child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Trained in ledgers, trade, and stewardship by %s", tutor.Name()))

	default:
		child.Education = "Learning"
		child.UpbringingNotes = append(child.UpbringingNotes, fmt.Sprintf("Schooled in chronicles and philosophy by %s", tutor.Name()))
	}

	if child.Opinions != nil {
		child.Opinions.AddOpinion(tutor, 0.45, nil)
	}
	m.Archive.RecordPerson(child)
}

func (m *Civ) finalizeEducation(p *Person) {
	if p.Education == "" {
		switch {
		case p.ArcaneTalent >= 0.45 && m.MagicLevel != MagicNone:
			p.Education = "Arcane"
		case p.Traits.HasTrait(geneticshuman.TraitDeceptive):
			p.Education = "Intrigue"
		case p.Traits.HasTrait(geneticshuman.TraitBrave) || p.Traits.HasTrait(geneticshuman.TraitAggressive):
			p.Education = "Martial"
		case p.Traits.HasTrait(geneticshuman.TraitKind) || p.Traits.HasTrait(geneticshuman.TraitHonest):
			p.Education = "Diplomacy"
		default:
			p.Education = "Stewardship"
		}
	}
	m.Archive.RecordPerson(p)
}
