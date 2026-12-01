package civ2

import (
	"fmt"

	"github.com/Flokey82/genworldvoronoi/geo"
)

type History struct {
	*geo.Calendar
	Events  []*Event
	OnEvent func(*Event)
}

func NewHistory(c *geo.Calendar) *History {
	return &History{
		Calendar: c,
	}
}

const (
	ObjectTypeCity = iota
	ObjectTypeCityState
	ObjectTypeEmpire
	ObjectTypeCulture
	ObjectTypeReligion
	ObjectTypeRegion
	ObjectTypeMountain
	ObjectTypeRiver
	ObjectTypeLake
	ObjectTypeSea
	ObjectTypeVolcano
	ObjectTypePerson
	ObjectTypeTribe
	ObjectTypeFaction
	ObjectTypeLeadership
	ObjectTypeArtifact
	ObjectTypeSettlement
	ObjectTypeWar
	ObjectTypeWonder
	ObjectTypeBeast
	ObjectTypeTradeLeague
	ObjectTypeArcaneOrder
)

type ObjectReference struct {
	ID   int  `json:"id"`   // ID of the object that the event is about.
	Type byte `json:"type"` // Type of the object that the event is about.
}

type Event struct {
	EventID      int               // Assigned sequentially by History
	Year         int64             // Year the event occurred.
	Day          int64             // Day of year the event occurred.
	Type         string            // Event category (e.g., Death, Founding, War, Trade).
	Msg          string            // Message that describes the event.
	ID           ObjectReference   // Reference to the primary object that the event is about.
	Participants []ObjectReference // All entities involved in this event.
	RegionID     int               // Geographic region where the event happened (-1 if none).
	CauseEventID int               // Upstream event that triggered this event (0 if root).
	Tags         []string          // Emotional/narrative tags ("betrayal", "sacrifice", "vengeance", "romance", "heroic", "tragic", "magic", "feast", "poison").
	DramaWeight  float64           // Narrative weight [0..10] for Chronicler ranking.
}

// EventMeta carries optional causal, spatial, and narrative annotations for an event.
type EventMeta struct {
	Participants []ObjectReference
	RegionID     int
	CauseEventID int
	Tags         []string
	DramaWeight  float64
}

func (e *Event) String() string {
	return fmt.Sprintf("%s: %s", e.Type, e.Msg)
}

func (h *History) GetEvents(id int, t byte) []*Event {
	var events []*Event
	for _, e := range h.Events {
		if e.ID.ID == id && e.ID.Type == t {
			events = append(events, e)
		}
	}
	return events
}

// GetLocationHistory returns all chronological events tied to a geographic location
// (matching RegionID, or primary ID / participants for the city, settlement, or region at regionID).
func (h *History) GetLocationHistory(regionID int) []*Event {
	var events []*Event
	for _, e := range h.Events {
		matched := e.RegionID == regionID ||
			(e.ID.ID == regionID && (e.ID.Type == ObjectTypeCity || e.ID.Type == ObjectTypeSettlement || e.ID.Type == ObjectTypeRegion))
		if !matched {
			for _, p := range e.Participants {
				if p.ID == regionID && (p.Type == ObjectTypeCity || p.Type == ObjectTypeSettlement || p.Type == ObjectTypeRegion) {
					matched = true
					break
				}
			}
		}
		if matched {
			events = append(events, e)
		}
	}
	return events
}

// AddEvent adds an event to the history and returns a pointer to the event.
func (h *History) AddEvent(t string, msg string, id ObjectReference) *Event {
	return h.AddCausalEvent(t, msg, id, EventMeta{RegionID: -1})
}

// AddCausalEvent adds an event with full causal, participant, regional, and narrative metadata.
func (h *History) AddCausalEvent(t string, msg string, id ObjectReference, meta EventMeta) *Event {
	event := &Event{
		EventID:      len(h.Events) + 1,
		Year:         h.GetYear(),
		Day:          int64(h.GetDayOfYear()),
		Type:         t,
		Msg:          msg,
		ID:           id,
		Participants: meta.Participants,
		RegionID:     meta.RegionID,
		CauseEventID: meta.CauseEventID,
		Tags:         meta.Tags,
		DramaWeight:  meta.DramaWeight,
	}
	h.Events = append(h.Events, event)
	if h.OnEvent != nil {
		h.OnEvent(event)
	}
	return event
}

// AddEventf adds an event to the history, with a formatted message, and returns a pointer to the event.
func (h *History) AddEventf(t string, id ObjectReference, format string, a ...interface{}) *Event {
	return h.AddEvent(t, fmt.Sprintf(format, a...), id)
}

/*
Ok, here are my thoughts on the history system:
Each event is connected to a specific object (e.g. a city, a person, a tribe,
a nation, a regionetc.). The event has a type (e.g. "city founded", "city
destroyed", "city conquered", "city renamed", "city renamed", "volcano erupted",
"earthquake", etc.). Of course, each event might have additional data (e.g.
"city destroyed" might have a reference to what destroyed the city, "city
conquered" might have a reference to who conquered the city, etc.).

When we tick the world, we have in each sub-system (e.g. the geo system, the
city system, the tribe system, the nation system, etc.) a list of events that
happened in the last tick. We then add these events to the history system.

Right now we use a simple slice to store the events, but this might become inefficient
if we have a lot of events. We might want to use a more efficient data structure
that allows us to quickly find events that happened in a specific time range.
There is for example a one dimensional range tree that might be useful, if we
want to find all events that happened in a specific time range.

Cross references might be useful to quickly identify events that are related to
a specific object or to each other.
The downside is, that we need to keep track of those cross references, which takes
additional memory... but once we switch to some form of database, we can probably
just store the cross references there and not in momory.
*/
