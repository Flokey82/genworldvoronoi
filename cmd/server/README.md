# Leaflet & Cesium Tile Server

This server provides a web-based interface to explore the generated world using Leaflet (2D) or Cesium (3D Globe).

## 🚀 How to Run

To start the server, simply use `go run .` from this directory:

```bash
go run .
```

The server will be available at `http://localhost:3333`.

### 🌍 3D Globe Mode (Cesium)
If you want to see the generated world on a 3D globe, use the `--use_globe` flag:

```bash
go run . --use_globe=true
```

### 🕰️ Simulation Generation Modes
When instantiating the simulation, the initial world's state is heavily influenced by the `--seed_entities` flag (`SeedEntities` in `civ2.CivConfig`, default `true`).
- If `--seed_entities=true` (default, Legacy Seeding): The map is pre-populated with established cultures, empires, and borders generated over the full landmass instantaneously via flood-filling upon startup.
- If `--seed_entities=false` (Cradle of Civilization): The map begins with nomadic tribes in fertile cradles and pre-simulates 200 years so cities, states, and borders naturally emerge along geography.

## ⌨️ UI Controls

When viewing the map in the browser, you can use the following keys to toggle visualizations:

- **D**: Cycle through Display modes (Biomes, Elevation, Temperature, Suitability, SoilExhaustion, Tribes, etc.)
- **B**: Cycle Borders
- **W**: Cycle Wind and ocean current vectors
- **R**: Toggle Rivers
- **T**: Toggle Trade Routes
- **S**: Toggle Shadows (shaded relief)
- **A**: Toggle Aspect shading (improved contrast for shadows)

## 📋 Prerequisites
- Ensure the `static` (for Leaflet) and `static_cesium` (for Cesium) directories are present in this folder as they contain the web assets.
