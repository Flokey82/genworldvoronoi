# GenWorldVoronoi Content & Event Packs

Drop any folder containing a `pack.yaml` (or `pack.json`) manifest into this `packs/` directory to add new **alternative phrasings**, **grammar fragments**, **ancient ruins**, **plagues**, **folk ballads**, and **multi-stage emergent storylet events** — zero Go code required!

## Folder Structure

```text
packs/my_cool_pack/
├── pack.yaml                # Required manifest (id, name, version, load_order, magic_min)
├── phrases/*.yaml           # Alternative phrasings & #grammar# symbols (merged with core!)
├── registries/*.yaml        # Additional ruins, plagues, and ballads
└── events/*.yaml            # Declarative storylets (triggers, roles, outcomes, effects, follow-ups)
```

> Both `.yaml`/`.yml` and `.json` files are supported automatically.

## Validate Your Pack

Run the built-in pack linter anytime to catch unresolved `#symbols#`, unknown `{vars}`, bad trait names, or invalid effect ops before launching the sim:

```bash
go run ./cmd/packlint ./packs
```

Or edit your YAML files while the web server is running (`cd cmd/server && go run .`) and click **Reload Packs** in the **Legends & World Atlas → Packs** tab (`[L]`) to hot-reload instantly!

## Available Template Placeholders (`{var}`)

Modifiers: `{var|cap}`, `{var|lower}`, `{var|upper}`, `{var|a}` (adds `"a "` or `"an "`).

- **People**: `{actor.name}`, `{actor.first_name}`, `{actor.last_name}`, `{actor.title}`, `{actor.education}`, `{target.name}`, `{target.first_name}`, `{target.last_name}`
- **Places & Weather**: `{city.name}`, `{place}`, `{weather.atmosphere}`, `{weather.climate}`, `{year}`
- **Culture**: `{culture.name}`, `{culture.arch}`, `{culture.attire}`, `{culture.dish}`, `{culture.drink}`, `{culture.primary_dye}`
- **Local Ecology (`bio/`)**: `{bio.local_poison}`, `{bio.local_medicinal}`, `{bio.local_mushroom}`, `{bio.local_beast}`, `{bio.local_timber}`

## Available Storylet Effects (`op:`)

- `add_stress`: `{ who: actor, delta: 15, reason: "..." }`
- `add_opinion`: `{ from: target, to: actor, delta: -0.5 }`
- `grant_gold`: `{ who: actor, delta: 80 }`
- `add_popularity`: `{ who: actor, delta: 0.2 }`
- `add_karma`: `{ who: actor, delta: -0.15 }`
- `add_epithet`: `{ who: actor, epithet: "the Tide-Walker" }`
- `add_trait`: `{ who: actor, trait: Brave }`
- `record_secret`: `{ subject: actor, kind: Smuggling, summary: "..." }`
- `plant_rumor`: `{ target: actor, is_true: true, text: "..." }`
- `spawn_artifact`: `{ owner: actor, name: "...", material: "...", engraving: "..." }`
- `add_tradition`: `{ id: "...", name: "...", description: "..." }`
- `start_feud`: `{ who: actor, target: target, cause: "..." }`
- `kill_person`: `{ who: target, cause: "..." }`
- `schedule_followup`: `{ event: pack.followup_id, delay_min: 1, delay_max: 4 }`

## Go Plugin Hooks (Optional)

For custom mechanical behaviors, Go code can register new condition predicates and effect verbs on `civ2.Civ`:

```go
civ.RegisterPredicate("is_blood_moon", func(m *civ2.Civ, ctx *civ2.StoryletContext, args map[string]any) bool { ... })
civ.RegisterEffect("summon_storm", func(m *civ2.Civ, ctx *civ2.StoryletContext, params map[string]any) error { ... })
```
