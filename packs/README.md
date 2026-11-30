# GenWorldVoronoi Content & Event Packs

Drop any folder containing a `pack.yaml` (or `pack.json`) manifest into this `packs/` directory to add new **alternative phrasings**, **grammar fragments**, **ancient ruins**, **plagues**, **folk ballads**, and **multi-stage emergent storylet events** — zero Go code required!

## Folder Structure

```text
packs/my_cool_pack/
├── pack.yaml                # Required manifest (id, name, version, load_order, magic_min)
├── phrases/*.yaml           # Alternative phrasings & #grammar# symbols (merged with core!)
├── generators/*.yaml        # Nested genstory-style sub-generators (shop_name, tavern_name, books, etc.)
├── registries/*.yaml        # Additional ruins, plagues, and ballads
├── events/*.yaml            # Declarative storylets (triggers, assign:, roles, outcomes, effects, follow-ups)
├── goals/*.yaml             # GOAP character goals (desired facts, priority modifiers, motives)
└── actions/*.yaml           # Modular GOAP action blocks (requires/provides/consumes, cost_modifiers, outcomes)
```

> Both `.yaml`/`.yml` and `.json` files are supported automatically.

## `genstory` Variable Tokens, Modifiers & Nested Generators

Every phrase, generator, and storylet supports the full **`go_gens/genstory/grammar.go`** bracket syntax alongside `{vars}` and `#symbols#`:

- **`[var/pool:mod1:mod2]`**: Picks a value from `pool` (a pack phrase pool, nested generator, or built-in `go_gens` pool), **stores it in `var`**, and applies linguistic modifiers!
  - Example: `"[hero/actor:quote] opened [shop/shop_name:quote] selling [mat/material] [goods/weapon_type:nounplural] dyed [hue/color]. Later, [shop] was famed for its [hue] [mat]!"`
- **Fixed vs. Random Fill**: Pre-assign tokens in a storylet's `assign:` block (or pass fixed values like `[owner]`) — if a variable is already assigned, `[var]` reuses that exact value (even across **delayed multi-year follow-up events**!). If unassigned, it fills randomly from the pool!
- **Built-In `go_gens` Pools**: `animal`, `color`, `adjective`, `being`, `number`, `genitive`, `the_genitive`, `material`, `weapon_type`, `weapon_name`, `weapon_method`, `weapon_quality`, `weapon_age`, `faith_prefix`.
- **Built-In & Core Nested Generators**: `shop_name`, `tavern_name` (alliterative!), `masterwork_name`, `forbidden_tome`, `guild_order`, `book_title` (`genbooks`), `weapon_desc` (`genweapons`).
- **Modifiers (`:mod`)**: `:a` (indefinite article), `:title`, `:capitalize`, `:upper`, `:lower`, `:quote`, `:doublequote`, `:adjective`, `:nounplural`, `:past`, `:presentsingular`, `:presentparticiple`, `:trimvowels`.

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

## Branching Outcomes, Weather/Catastrophes & Patient Intrigue

Storylets support full conditional branching, world-state triggers, persistent tagged character statuses, and multi-year conspiracies that **wait for the perfect moment**:

- **Conditional Outcome Branches (`when:` & `fallback: true`)**: Attach `when:` conditions to any individual outcome. Eligible non-fallback outcomes compete by weight (and trait/status/weather modifiers); if none match, `fallback: true` branches catch the rest.
- **Weather & Catastrophe Triggers**:
  - `weather_is`: `{ kind: good | bad | storm | blizzard | drought | rain }`
  - `recent_disaster`: `{ kind: any | Earthquake | Volcanic | Rockslide | Flood | Cyclone | Blizzard | Drought, within_years: 2, local_only: false }`
- **Patient Multi-Step Intrigue (`wait_until` + `on_timeout`)**:
  ```yaml
  - op: schedule_followup
    event: core.storm_night_strike
    delay_min: 1
    delay_max: 2
    max_wait_years: 6
    on_timeout: core.plot_abandoned
    wait_until:
      - { check: weather_is, args: { kind: bad } }
  ```
- **Persistent Tagged Character Statuses**: Tag any person with custom conditions (e.g. `lunatic_nudist` / `"Refuses to Wear Clothes"`, `folk_hero`, `deposed`), filter roles with `has_status_any:` / `has_status_none:` / `is_ruler: true`, check with `actor_has_status` / `target_has_status`, and cure/clear them later via `remove_status`! Active statuses render as badges in the Atlas UI Biography and Heroes & Villains views.

## Available Storylet Predicates (`when:` & `wait_until:`)

- **World & Environment**: `has_active_war`, `has_active_plague`, `has_trade_routes`, `has_coastal_city`, `has_recent_festival`, `weather_is`, `recent_disaster`, `magic_at_least`, `min_year`, `city_has_role`, `culture_has_fungi`
- **Character State**: `actor_has_trait`, `target_has_trait`, `actor_has_status`, `target_has_status`, `actor_is_ruler`, `target_is_ruler`, `actor_min_stress`, `target_min_stress` (any check supports `not: true`)

## Available Storylet Effects (`op:`)

- `add_stress`: `{ who: actor, delta: 15, reason: "..." }`
- `add_opinion`: `{ from: target, to: actor, delta: -0.5 }`
- `grant_gold`: `{ who: actor, delta: 80 }`
- `add_popularity` / `add_karma`: `{ who: actor, delta: 0.2 }`
- `damage_reputation` / `boost_reputation`: `{ who: actor, amount: light | moderate | severe }`
- `add_epithet` / `set_epithet`: `{ who: actor, epithet: "the Barebutt", force: true }`
- `add_trait` / `remove_trait`: `{ who: actor, trait: Brave }`
- `add_status` / `remove_status`: `{ who: actor, tag: lunatic_nudist, label: "Refuses to Wear Clothes", duration_years: 0 }`
- `usurp_throne`: `{ who: actor }` (installs `who` as ruler of `{city}` and tags the former ruler `deposed`)
- `gain_archenemy`: `{ who: actor, target: target }` (mutual `-0.95` rivalry; picks a random notable if `target` omitted)
- `trigger_mental_break`: `{ who: actor, reason: "..." }`
- `set_var`: `{ key: weapon, value: "[weapon_name]" }`
- `record_secret`: `{ subject: actor, kind: Smuggling, summary: "..." }`
- `plant_rumor`: `{ target: actor, is_true: true, text: "..." }`
- `spawn_artifact`: `{ owner: actor, name: "...", material: "...", engraving: "..." }`
- `add_tradition`: `{ id: "...", name: "...", description: "..." }`
- `start_feud`: `{ who: actor, target: target, cause: "..." }`
- `kill_person`: `{ who: target, cause: "..." }`
- `schedule_followup`: `{ event: pack.followup_id, delay_min: 1, delay_max: 4, wait_until: [...], max_wait_years: 6, on_timeout: pack.timeout_id }`

## GOAP Dynamic Story Plans (`goals/*.yaml` & `actions/*.yaml`)

In addition to hand-authored storylets, characters can dynamically **synthesize their own multi-step story graphs** using a personality-weighted **A\* GOAP Planner**:

- **Goals (`goals/*.yaml`)**: Declare `desired:` symbolic facts (e.g. `[target_eliminated]`, `[is_ruler]`, `[cured_of_madness]`, `[reputation_restored]`, `[owns_masterwork]`, `[heirloom_reclaimed]`), `priority_modifiers:` (driven by real personal `Grudges`, `Vows`, `Statuses`, and `Traits`), and `motive_templates:`.
- **Modular Action Blocks (`actions/*.yaml`)**: Declare `requires:` (with `!fact` negation), `provides:` / `consumes:`, `base_cost:` + `cost_modifiers:` (so an Honest noble pawns an heirloom while a Deceptive schemer raids the tax vault, and a coastal smuggler from `maritime_tales` runs contraband!), optional `wait_until:` / `recruits_co_conspirator: true`, and branching `outcomes:` (`result: success | messy | failure | abort`).
- **Dynamic Re-Planning & Cross-Scheme Collisions**: If a step fails, the actor blacklists it and re-runs A\* to pivot around the setback. If another character kills, arrests (`imprison_person`), or deposes an active schemer, accomplice, or target (e.g., an assassin getting killed over a stolen goat!), colliding schemes dynamically disrupt — either exposing the half-finished plot and disgracing co-conspirators, flipping an arrested accomplice under interrogation, or sparking a fresh grudge for a stolen kill!

## Go Plugin Hooks (Optional)

For custom mechanical behaviors, Go code can register new condition predicates and effect verbs on `civ2.Civ`:

```go
civ.RegisterPredicate("is_blood_moon", func(m *civ2.Civ, ctx *civ2.StoryletContext, args map[string]any) bool { ... })
civ.RegisterEffect("summon_storm", func(m *civ2.Civ, ctx *civ2.StoryletContext, params map[string]any) error { ... })
```
