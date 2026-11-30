// Package civ2 implements the historical civilization simulation layer on top
// of a geo.Geo planet.
//
// Two initialization modes are controlled by CivConfig.SeedEntities:
//   - Legacy Seeding Mode (SeedEntities: true, default): Pre-seeds cultures,
//     cities, specialized towns, city-states, empires, and organized religions
//     with immediate territorial flood-fill.
//   - Cradle of Civilization Mode (SeedEntities: false): Starts from nomadic
//     tribes in fertile cradles and pre-simulates 200 years of organic migration,
//     settlement founding, city-state/empire emergence, trade, diplomacy, and
//     political faction dynamics.
package civ2
