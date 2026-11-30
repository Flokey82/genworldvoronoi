# genworldvoronoi: Graph-based Planetary Map & Emergent History Engine

`genworldvoronoi` is a planetary world-generation and emergent storytelling engine written in Go. Starting from spherical Voronoi plates, ocean currents, and live weather, it grows procedural ecosystems, vernacular material cultures, royal courts, dynastic houses, myths, plagues, ruins, and Dwarf-Fortress / Crusader-Kings–style chronicles — all explorable in an interactive web World Atlas.

This project is inspired by [Red Blob Games' planet generation](https://www.redblobgames.com/x/1843-planet-generation/), [SimpleHydrology](https://github.com/weigert/SimpleHydrology), [mewo2's terrain](https://github.com/mewo2/terrain), *Dwarf Fortress*, and *Crusader Kings*.

---

## 🌍 Features

### 🏔️ Geology, Climate & Dynamic Weather (`geo`)
- **Plate Tectonics & Volcanism**: Resolution-invariant plate drift, subduction ridges, mountain building, rifts, and volcanic arcs.
- **Erosion & Hydrology**: Hydraulic/thermal erosion, drainage basins, rivers, lakes, and waterfalls.
- **Global Winds, Ocean Currents & SST**: Prevailing wind bands, Coriolis-driven ocean gyres, warm/cold sea-surface temperature anomalies, rain shadows, and Whittaker biomes.
- **Synoptic Weather**: Multi-day and yearly simulation of cyclones, blizzards, droughts, ENSO oscillations, cloud cover, and sunlight.
- **Tectonic Ley Lines**: Resolution-invariant ley intensity field powering optional fantasy & arcane systems.

### 🌿 Procedural Biosphere (`bio`)
- Generates climate-, biome-, and ecosphere-adapted **plants, animals, and mushrooms/fungi** (~76+ species per world).
- Structured ecological traits feed directly into human civilization: grains, tubers, fruits, spices, meats, seafood, edible fungi, fibers, wool, fur, silk, mycelium leather, timber, **natural dyes (with hex color swatches)**, medicinals, poisons, and ley-touched bioluminescent spores.

### 🏛️ Vernacular Material Culture, Economy & Magic (`civ2`)
- **Vernacular Architecture**: Climate- and hazard-adapted building traditions (seismic, flood, cyclone, ley) evolving through *Folk → Civic → Monumental → Grand Arcane* eras, with live **SVG facade rendering** and disaster mitigation.
- **Clothing & Natural Dyes**: Everyday, noble, warrior, and ceremonial attire tailored from local fibers/furs/mycelium and colored by regional natural dyes.
- **Foodstuffs, Drinks & Cuisine**: Local staples, preservation techniques, regional ales/wines/teas, traditional dishes, cross-cultural **Trade Fusion** dishes, and local poisons/medicinals.
- **Ocean-Current Economies**: Maritime trade routes boosted by favorable ocean currents, **Trade Leagues**, **Embargoes**, **Golden Ages**, and **Vernacular Wonders**.
- **Configurable Magic (`-magic none|subtle|mythic`)**: Toggle between grounded historical worlds, low fantasy, or mythic worlds with **Arcane Orders**, heritable `ArcaneTalent`, and **Mythic Beasts** hunted by champions.

### 👑 Emergent History, Royal Courts & Living Legends (`civ2`)
- **Cradle of Civilization & Legacy Seeding Modes**: Start from nomadic clans (`-seed_entities=false`) or pre-seeded empires and watch history unfold century by century.
- **Royal Courts & Tribal Councils**: Tier-appropriate households (*Tribal Elders/Shamans* up to *Grand Viziers, Spymasters, High Marshals, Royal Physicians, Royal Tutors, Court Archmages*) with personal loyalties and agendas (*Benevolent*, *Loyal*, *Corrupting*, *Conspiring*).
- **Formative Childhood & Upbringing**: Children inherit genetics, learn from parents (mirroring or rejecting cruel/kind parenting), study under tutors, and graduate into adult `Education` focuses.
- **CK3-Style Psychology & Intrigue**: Trait-driven **Stress & Mental Breaks** (*Fit of Rage*, *Paranoid Purge*, *Obsessive Fey Mood*), **Envy Grudges**, **Secrets & Blackmail Hooks**, **Rumors & Fabricated Slanders** traveling along trade lanes, and **Multi-Year Conspiracies** (*Assassination*, *Palace Coup*, *Heirloom Heist*).
- **Clans, Dynastic Houses & Blood Feuds**: Ecological clan names, noble Houses with mottos, renown, heirlooms, **live heraldic Coat-of-Arms SVGs**, and multi-generational Blood Feuds.
- **Myths, Folk Ballads & Fulfillable Prophecies**: Culture-specific Creation Myths grounded in local terrain/species, auto-composed 4-line Folk Ballads, and live Prophecies checked against emergent world events.
- **Ruins, Expeditions, Plagues & Festivals**: Seeded Pre-History Ruins + Fallen Cities, heroic relic expeditions, trade-route epidemics fought by Court Physicians with local medicinals, and Grand Tournaments & Feasts.
- **Causal Chronicler & Persistent Archive**: Multi-participant causal event graph, ranked *Heartbreaking / Triumphant / Heartwarming / Epic* sagas, downloadable **Markdown** & **JSON** Chronicle Books, and full Archive JSON save/load.

### 🧩 Data-Driven Content & Event Pack System (`contentpacks`, `packs/`)
- Drop YAML or JSON folders into `./packs/` to add new **alternative phrasings**, **Tracery-style `#grammar#` fragments**, **ruins**, **plagues**, **ballads**, and **multi-stage declarative storylet events** — no Go code required.
- Includes a static **Pack Linter CLI (`cmd/packlint`)**, **live hot-reload** in the web explorer, and optional **Go Plugin Hooks** (`RegisterPredicate` / `RegisterEffect`).

---

## 🚀 Getting Started

### Prerequisites
- [Go 1.25+](https://golang.org/dl/) (or Go 1.21+ compatible toolchain)
- For the desktop Ebiten viewer (`cmd2`): [Ebiten dependencies](https://ebitengine.org/en/documents/install.html)

### Installation
```bash
git clone https://github.com/Flokey82/genworldvoronoi.git
cd genworldvoronoi
go mod download
```

---

## 🛠️ Running the Tools

### 1. Interactive Web Explorer & World Atlas (Recommended)
Serves the Leaflet map, live weather/storm overlays, Legends map pins, and the full **Legends & World Atlas** drawer at `http://localhost:3333`:
```bash
cd cmd/server
go run .
```

Press **`[L]`** in the browser (or click **Legends & World Atlas**) to browse:
- **Stories** (filter by *Heartbreaking*, *Triumphant*, *Heartwarming*, *Epic*, plus **↓ .MD / ↓ .JSON** Chronicle downloads)
- **Houses** (inline heraldic Coat-of-Arms SVGs, mottos, heirlooms, and Blood Feuds)
- **Myths & Songs** (Creation Myths, 4-line Folk Ballads, Standing & Fulfilled Prophecies)
- **Ruins & Plagues** (Ancient/Fallen Ruins, Expeditions, Trade-Route Plagues & Cures, Grand Festivals)
- **Cultures** (inline vernacular architecture SVGs, natural dye swatches, clothing & cuisine menus)
- **Ecology** (Plants, Animals, Mushrooms & Fungi field guide)
- **Heroes & Villains** (click any name to open the **Character Biography Modal** with interactive family-tree navigation!)
- **Intrigue & Courts**, **Wars & Relics**, **Ages & Magic**, and **Packs** (toggle packs, hot-reload YAML from disk, and test live phrase expansions!).

#### Useful Server Flags
```bash
cd cmd/server
go run . \
  -seed 2028 \
  -num_points 40000 \
  -magic mythic \
  -seed_entities=true \
  -packs "../../packs,./my-custom-packs"
```
| Flag | Default | Description |
| :--- | :--- | :--- |
| `-seed` | `12345` | Deterministic planetary seed |
| `-num_points` | `400000` | Voronoi mesh resolution (try `20000`–`60000` for fast local iteration) |
| `-magic` | `subtle` | Fantasy intensity: `none` (historical), `subtle` (low fantasy), or `mythic` |
| `-seed_entities` | `true` | `true` = Legacy Seeding Mode; `false` = organic Cradle of Civilization Mode |
| `-packs` | `../../packs,packs` | Comma-separated folders scanned for drop-in content packs |
| `-use_globe` | `false` | Serve Cesium 3D globe frontend instead of 2D Leaflet |

### 2. Pack Linter CLI (`cmd/packlint`)
Validates the embedded `core` pack and all drop-in packs in one or more directories:
```bash
go run ./cmd/packlint ./packs
```

### 3. Map Exporter CLI (`cmd`)
Generates a world and exports PNG, SVG, Wavefront OBJ (3D), WebP, and GeoJSON:
```bash
go run cmd/runner.go
```

### 4. Desktop Interactive Viewer (`cmd2`)
Real-time Ebiten map viewer:
```bash
go run cmd2/runner.go
```

---

## 🧩 Customization & Authoring Content Packs

You can expand prose variety, cultural catalogs, and emergent story events **without writing Go code** by dropping a folder into `packs/` (or any directory passed via `-packs`). See [`packs/README.md`](packs/README.md) for the complete reference and inspect the two shipped drop-in packs (`packs/maritime_tales/` and `packs/arcane_anomalies/`) for full working examples.

### 1. Create a Pack Folder
```text
packs/my_expansion/
├── pack.yaml                # Required manifest
├── phrases/flavor.yaml      # Additional phrasings & #grammar# symbols
├── generators/shops.yaml    # Nested genstory sub-generators ([var/shop_name], books, relics, etc.)
├── registries/catalog.yaml  # Additional ruins, plagues, and folk ballads
├── events/stories.yaml      # Declarative storylets (with assign:, roles, effects & follow-ups)
├── goals/my_goals.yaml      # GOAP character goals (desired facts, motives & priority modifiers)
└── actions/my_actions.yaml  # Modular GOAP action blocks (requires/provides, personality costs, outcomes)
```
Both `.yaml`/`.yml` and `.json` files are parsed automatically. Every template supports **`go_gens/genstory`** bracket tokens (`[var/pool:mod1:mod2]` with variable storage/reuse, fixed overrides, linguistic modifiers like `:a`, `:nounplural`, `:past`, `:quote`, `:title`, plus built-in `animal`, `color`, `material`, `book_title`, and `shop_name` generators) alongside `#symbols#` and `{vars}` — and stored `[var]` tokens carry across multi-year follow-up storylets! Storylets also support **conditional outcome branching** (`when:` / `fallback:`), **weather & catastrophe triggers** (`weather_is`, `recent_disaster`), **patient multi-year intrigues** (`wait_until` + `max_wait_years` + `on_timeout`), **persistent tagged character statuses** (`add_status` / `remove_status` rendered as UI badges), and wild effects (`usurp_throne`, `gain_archenemy`, `set_epithet`, `damage_reputation` / `boost_reputation`, `imprison_person`, `steal_artifact`, `record_grudge`). On top of storylets, a **personality-weighted A\* GOAP Narrative Planner** lets notables dynamically synthesize multi-step story graphs from modular `goals/*.yaml` and `actions/*.yaml` blocks (even discovering actions from drop-in packs like coastal smuggling!), dynamically replanning on failure and resolving **cross-scheme collisions** when independent plots disrupt each other!

#### `pack.yaml`
```yaml
id: my_expansion
name: Frost & Iron Chronicles
version: 1.0.0
author: YourName
description: Extra winter mottos, northern ruins, and hearth-feast storylets.
load_order: 40          # Higher numbers load after core (0) and can extend or replace keys
magic_min: None         # None, Subtle, or Mythic
themes: [northern, historical]
```

### 2. Add Alternative Phrasings & Grammars (`phrases/*.yaml`)
Pools merge automatically with `core` (or set `replace: true` to override a key completely). The `PhraseBank` expands `#symbol#` recursively, interpolates `{var}` with optional modifiers (`{var|cap}`, `{var|lower}`, `{var|upper}`, `{var|a}`), filters by `when:` tags (`climate`, `magic`, `coastal`, `tone`), and applies an **LRU anti-repetition window**:

```yaml
house.motto:
  - { text: "Ice Breaks Before Our Shieldwall", when: { climate: ["Cold Subpolar"] } }
  - "From Ember and Frost"

chronicle.ending.tragic:
  - "When #northern_gale# howls past {culture.name}, folks pour {culture.drink} in #hushed_mood#."

northern_gale:
  - "the wolf-wind"
  - "iron-gray sleet"
```

### 3. Add Ruins, Plagues & Ballads (`registries/*.yaml`)
```yaml
ruins:
  - id: my_exp.whalebone_hall
    name: The Whalebone Mead-Hall
    style: Arched leviathan ribs mortared in peat-stone
    lore: Built by ancient seal-hunters who vanished during a three-year winter.
    relic: Ivory Mead-Horn of the North
    climates: ["Cold Subpolar", "Continental"]

ballads:
  - id: my_exp.winter_ballad
    tag: default
    title: Ballad of the Frozen Hearth
    tone: epic
    verses:
      - "Pour high the {drink} while the icicles chime,"
      - "And remember {place} in that perilous time;"
      - "In {attire} they stood through the darkening year,"
      - "Leaving legends for {culture.name} children to hear."
```

### 4. Add Declarative Storylets & Multi-Year Chains (`events/*.yaml`)
Storylets bind live world roles (`actor`, `target`, `city`, `culture`), check conditions, adjust outcome weights by traits/education/court roles, run sandboxed effects, and can queue **delayed follow-up events** automatically linked in the Causal Archive:

```yaml
events:
  - id: my_exp.silver_wager
    title: The Hearthside Wager
    weight: 10
    cooldown_years: 20
    drama_weight: 8.0
    tags: [culture, intrigue]
    roles:
      actor:
        kind: person
        filter: { alive: true, min_age: 20, traits_any: [Brave, Ambitious] }
      target:
        kind: person
        from: actor.rival
      city:
        kind: city
        from: actor.city
    outcomes:
      - id: bold_victory
        weight: 55
        tone: triumphant
        modifiers:
          - { if: "actor.trait:Brave", mult: 2.0 }
        effects:
          - { op: grant_gold, who: actor, delta: 80 }
          - { op: add_opinion, from: target, to: actor, delta: -0.45 }
          - { op: add_epithet, who: actor, epithet: "the Bold-Throw" }
        text:
          - "Over cups of {culture.drink} in {city.name}, {actor.name} bested {target.name} in a high-stakes wager beneath #weather_omen#."
      - id: bitter_loss
        weight: 45
        tone: tragic
        effects:
          - { op: grant_gold, who: actor, delta: -60 }
          - { op: add_stress, who: actor, delta: 16, reason: "losing silver to a rival" }
        text:
          - "Laughter echoed through {city.name} as {target.name} swept {actor.name}'s silver off the table beside platters of {culture.dish}."
```

### 5. Validate & Hot-Reload Live
1. Lint your pack from the terminal to catch unresolved `#symbols#`, unknown `{variables}`, bad trait names, or missing follow-up IDs:
   ```bash
   go run ./cmd/packlint ./packs
   ```
2. While the web server is running, edit any YAML file in `packs/`, open **`[L]` → Packs**, click **↻ Reload Packs from Disk**, and roll samples immediately in the **Live Phrase & Grammar Tester** — no server restart required!

### 6. Optional Go Plugin Hooks
For custom simulation mechanics beyond the 14 built-in effect ops, register custom Go predicates and effects on `civ2.Civ` — any YAML pack can call them immediately (and `PackManager` automatically teaches the validator about them):
```go
civ.RegisterPredicate("is_golden_age", func(m *civ2.Civ, ctx *civ2.StoryletContext, args map[string]any) bool {
    c := m.GetCulture(ctx.RegionID)
    return c != nil && c.GoldenAgeYears > 0
})

civ.RegisterEffect("blessing_of_harvest", func(m *civ2.Civ, ctx *civ2.StoryletContext, params map[string]any) error {
    if city := ctx.Cities["city"]; city != nil {
        city.Population += 120
    }
    return nil
})
```

---

## 🔌 Web Server REST API Reference

| Endpoint | Description |
| :--- | :--- |
| `GET /api/stories?tone=all&limit=30` | Ranked emergent sagas (`all`, `tragic`, `triumphant`, `heartwarming`, `epic`) |
| `GET /api/chronicle`, `/api/chronicle.md`, `/api/chronicle.json` | Full Chronicle bundle & downloadable Markdown/JSON books |
| `GET /api/people`, `/api/people/{id}` | Search living/deceased archive & full Character Biography + family tree |
| `GET /api/cultures`, `/api/cultures/{id}/arch.svg` | Cultures, traditions, attire, cuisine & live vernacular architecture SVGs |
| `GET /api/houses`, `/api/houses/{id}/crest.svg` | Dynastic Houses, Blood Feuds & live heraldic Coat-of-Arms SVGs |
| `GET /api/folklore` | Creation Myths, Folk Ballads & Standing/Fulfilled Prophecies |
| `GET /api/world_events` | Ruins, Expeditions, Plagues, Festivals & map landmark pins |
| `GET /api/intrigue` | Royal Courts/Councils, Conspiracies, Secrets, Hooks & Rumors |
| `GET /api/ecology?kingdom=all` | Procedural flora, fauna & fungi field guide |
| `GET /api/wars`, `/api/artifacts`, `/api/eras`, `/api/magic`, `/api/weather` | Wars, Heirlooms, World Ages, Ley/Arcane Orders/Mythic Beasts & Live Weather |
| `GET /api/packs`, `/api/packs/toggle`, `/api/packs/reload`, `/api/packs/preview` | Inspect, toggle, hot-reload, and live-preview Content & Event Packs |

---

## 🖼️ Screenshots

### Grand World Atlas — Live Storms, Relief Shadows & City Inspector
![Grand World Atlas Overview](images/atlas_overview.png)

### Emergent Chronicles & Story Trail Playback
![Emergent Chronicles & Story Trail](images/atlas_stories.png)

### Dynastic Houses & Procedural Heraldic Crests
![Dynastic Houses & Heraldic Crests](images/atlas_houses.png)

### Vernacular Architecture, Natural Dyes & Local Cuisine
![Vernacular Material Culture](images/atlas_cultures.png)

### Drop-In Content Packs & Live Phrase Tester
![Content Packs & Phrase Tester](images/atlas_packs.png)

### Classic Map & 3D Exports
<details>
<summary>View SVG, Political, Climate, and 3D Blender OBJ Exports</summary>

#### SVG Export
![SVG Export](https://raw.githubusercontent.com/Flokey82/genworldvoronoi/master/images/svg.png)

#### Political Maps
![Political Maps](https://raw.githubusercontent.com/Flokey82/genworldvoronoi/master/images/political.png)

#### Biomes & Climate
![Biomes](https://raw.githubusercontent.com/Flokey82/genworldvoronoi/master/images/climate.png)

#### 3D Export (Blender)
![OBJ Export](https://raw.githubusercontent.com/Flokey82/genworldvoronoi/master/images/obj.png)

</details>

---

## 📜 Architecture & Tests

Run the full test suite (including race detection and pack linting):
```bash
go run ./cmd/packlint ./packs
go vet ./...
go test -short -race ./...
```
