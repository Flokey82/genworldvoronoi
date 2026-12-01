// --- Map, Weather, Epoch HUD & Rich City Inspector ---

const displayModeNames = [
  'Terrain', 'OceanPressure', 'Moisture', 'Rainfall', 'Flux',
  'PlateCompression', 'Earthquakes', 'Volcanism', 'Rockslide', 'Flood',
  'ErosionA', 'ErosionB', 'Steepness', 'Slope', 'CityStates',
  'Empires', 'Cultures', 'Religions', 'Species', 'Plates',
  'Elevation', 'Temperature', 'OceanTemp', 'Insolation', 'Population',
  'Suitability', 'SoilExhaustion', 'Tribes', 'CloudCover', 'EffectiveSunlight', 'Drought'
];

const drawVectorModeNames = ['None', 'Wind', 'LocalWind', 'Currents'];
const displayModeBordersNames = ['Empires', 'CityStates', 'Cultures', 'Plates', 'Biomes', 'None'];

const biomeLegend = [
  { name: 'Tropical Rainforest', color: '#004d00' },
  { name: 'Tropical Savannah', color: '#77dd77' },
  { name: 'Subtropical Desert', color: '#e2725b' },
  { name: 'Temperate Rainforest', color: '#316650' },
  { name: 'Temperate Forest', color: '#448c48' },
  { name: 'Shrubland', color: '#b2ac88' },
  { name: 'Temperate Grassland', color: '#96ad73' },
  { name: 'Boreal Forest', color: '#006262' },
  { name: 'Tundra', color: '#99badd' },
  { name: 'Ice', color: '#ffffff' }
];

const state = {
  displayMode: 0,
  drawVectorMode: 0,
  drawRivers: true,
  drawTradeRoutes: false,
  drawLakes: false,
  drawShadows: true,
  drawAspectShadows: false,
  drawTribes: true,
  drawStorms: true,
  showLandmarks: true,
  displayModeBorders: 5,
  timeOfDay: 12,
  isSimulating: false,
  simInterval: null,
  isWatchingWeather: false,
  weatherInterval: null
};

function escHtml(s) {
  if (s === null || s === undefined) return '';
  return String(s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

// --- Leaflet Initialization ---
const map = L.map('map', {
  crs: L.CRS.EPSG3857,
  zoomControl: false
}).setView([10, 0], 2);

L.control.zoom({ position: 'bottomright' }).addTo(map);
new L.Hash(map);

const tl = L.tileLayer('tiles/{z}/{x}/{y}?d={d}&vectors={vectors}&rivers={rivers}&trade={trade}&lakes={lakes}&shadows={shadows}&aspectshadows={aspectshadows}&t={t}', {
  attribution: '&copy; GenWorldVoronoi',
  maxZoom: 20, minZoom: 1, tms: true,
  d: () => state.displayMode,
  vectors: () => state.drawVectorMode,
  rivers: () => state.drawRivers,
  trade: () => state.drawTradeRoutes,
  lakes: () => state.drawLakes,
  shadows: () => state.drawShadows,
  aspectshadows: () => state.drawAspectShadows,
  t: () => state.timeOfDay
}).addTo(map);

const geojsonLayer = L.geoJSON().addTo(map);
const weatherLayer = L.layerGroup().addTo(map);
const landmarksLayer = L.layerGroup().addTo(map);
const storyTrailLayer = L.layerGroup().addTo(map);
let focusMarker = null;

function initUI() {
  const modeSelect = document.getElementById('displayModeSelect');
  displayModeNames.forEach((name, i) => {
    const opt = document.createElement('option');
    opt.value = i; opt.innerText = name;
    modeSelect.appendChild(opt);
  });

  const borderSelect = document.getElementById('borderSelect');
  displayModeBordersNames.forEach((name, i) => {
    const opt = document.createElement('option');
    opt.value = i; opt.innerText = name;
    if (i === state.displayModeBorders) opt.selected = true;
    borderSelect.appendChild(opt);
  });

  const vectorSelect = document.getElementById('vectorSelect');
  drawVectorModeNames.forEach((name, i) => {
    const opt = document.createElement('option');
    opt.value = i; opt.innerText = name;
    vectorSelect.appendChild(opt);
  });

  const legendEl = document.getElementById('legend-container');
  legendEl.innerHTML = biomeLegend.map(item =>
    `<div class="legend-item"><div class="legend-color" style="background:${item.color}"></div><span>${item.name}</span></div>`
  ).join('');

  if (window.lucide) lucide.createIcons();
}

// --- Epoch HUD Refresh ---
async function refreshHUD() {
  try {
    const h = await fetch('api/hud').then(r => r.json());
    document.getElementById('hud-era').textContent = h.current_era || 'Age of First Hearths';
    document.getElementById('hud-date').textContent = `Year ${h.year} · ${h.season} · ${h.houses || 0} Houses · ${h.total_people || 0} Souls`;
    document.getElementById('hud-cities').textContent = `Cities: ${h.cities || 0}`;
    document.getElementById('hud-magic').textContent = `Magic: ${h.magic_level || 'Subtle'}`;
    document.getElementById('hud-weather').textContent = `${h.enso || 'Neutral'} · ${h.active_storms || 0} Storms`;
    const crisesEl = document.getElementById('hud-crises');
    const crisisParts = [];
    if (h.active_wars > 0) crisisParts.push(`${h.active_wars} War${h.active_wars > 1 ? 's' : ''}`);
    if (h.active_plagues > 0) crisisParts.push(`${h.active_plagues} Plague${h.active_plagues > 1 ? 's' : ''}`);
    if (crisisParts.length) {
      crisesEl.style.display = 'inline-flex';
      crisesEl.textContent = crisisParts.join(' · ');
    } else {
      crisesEl.style.display = 'none';
    }
  } catch (e) { /* non-fatal */ }
}

// --- Map Refresh & Layers ---
function updateMap() {
  tl.redraw();
  reloadGeoJSON();
  reloadLandmarks();
  refreshHUD();
}

function reloadGeoJSON() {
  geojsonLayer.clearLayers();
  const bounds = map.getBounds();
  const zoom = map.getZoom();
  const params = `${zoom}/${bounds.getNorth()}/${bounds.getWest()}/${bounds.getSouth()}/${bounds.getEast()}`;

  fetch(`geojson_cities/${params}`)
    .then(r => r.json())
    .then(data => {
      L.geoJSON(data, {
        filter: (feature) => {
          if (feature.properties.type === 'tribe') return state.drawTribes;
          return true;
        },
        onEachFeature: (feature, layer) => {
          layer.on('click', (e) => {
            L.DomEvent.stopPropagation(e);
            showInfoPanel(feature.properties);
          });
        },
        pointToLayer: (feature, latlng) => {
          const isTribe = feature.properties.type === 'tribe';
          const label = isTribe ? feature.properties.name : feature.properties.name;
          const color = isTribe ? '#f3cf84' : (feature.properties.population > 0 ? '#f8fafc' : '#94a3b8');
          const dot = isTribe ? '▲' : '●';
          return L.marker(latlng, {
            icon: L.divIcon({
              className: 'text-labels' + (feature.properties.population > 0 || isTribe ? '' : ' grey'),
              html: `<span style="color:${color}">${dot} ${escHtml(label)}</span>`
            })
          });
        }
      }).addTo(geojsonLayer);
    })
    .catch(() => {});

  fetch(`geojson_borders/${params}?d=${state.displayModeBorders}`)
    .then(r => r.json())
    .then(data => {
      L.geoJSON(data, {
        style: { color: '#f3cf84', opacity: 0.35, weight: 1.2 }
      }).addTo(geojsonLayer);
    })
    .catch(() => {});

  reloadWeather();
}

function reloadWeather() {
  weatherLayer.clearLayers();
  if (!state.drawStorms) return;
  fetch('api/weather')
    .then(r => r.json())
    .then(data => {
      (data.droughts || []).forEach(dr => {
        L.circle([dr.lat, dr.lon], {
          radius: dr.radius_deg * 111000,
          color: '#f59e0b', fillColor: '#ef4444',
          fillOpacity: 0.1 + dr.severity * 0.14, weight: 1.4, dashArray: '6, 4'
        }).bindTooltip(`Drought (${Math.round(dr.severity * 100)}%, ${dr.days_left}d left)`).addTo(weatherLayer);
      });

      (data.storms || []).forEach(st => {
        const isCyclone = st.kind === 0;
        const isBlizzard = st.kind === 2;
        const color = isCyclone ? '#ef6461' : (isBlizzard ? '#38bdf8' : '#a78bfa');
        const glyph = isCyclone ? '🌀' : (isBlizzard ? '❄️' : '🌩️');

        if (st.track && st.track.length > 1) {
          let seg = [st.track[0]];
          for (let k = 1; k < st.track.length; k++) {
            if (Math.abs(st.track[k][1] - st.track[k - 1][1]) > 180) {
              if (seg.length > 1) L.polyline(seg, { color, weight: 2, opacity: 0.65, dashArray: '4, 4' }).addTo(weatherLayer);
              seg = [st.track[k]];
            } else {
              seg.push(st.track[k]);
            }
          }
          if (seg.length > 1) L.polyline(seg, { color, weight: 2, opacity: 0.65, dashArray: '4, 4' }).addTo(weatherLayer);
        }

        L.circle([st.lat, st.lon], {
          radius: st.radius_deg * 90000,
          color, fillColor: color, fillOpacity: 0.12 + st.intensity * 0.16, weight: 1.5
        }).addTo(weatherLayer);

        L.marker([st.lat, st.lon], {
          icon: L.divIcon({
            className: 'text-labels',
            html: `<span style="color:${color};font-weight:700;">${glyph} ${escHtml(st.name)} (Cat ${st.category})</span>`
          })
        }).bindTooltip(`${st.kind_name} ${st.name} — Cat ${st.category}`).addTo(weatherLayer);
      });
    })
    .catch(() => {});
}

async function reloadLandmarks() {
  landmarksLayer.clearLayers();
  if (!state.showLandmarks) return;
  try {
    const data = await fetch('api/world_events').then(r => r.json());
    const styleMap = {
      wonder: { color: '#f3cf84', fill: '#d8ad5a', glyph: '★', radius: 7 },
      ruin:   { color: '#cbd5e1', fill: '#64748b', glyph: '🏛', radius: 5.5 },
      mythic: { color: '#ef6461', fill: '#dc2626', glyph: '🐉', radius: 6.5 },
      plague: { color: '#a3e635', fill: '#65a30d', glyph: '☣', radius: 6.5 }
    };
    (data.landmarks || []).forEach(lm => {
      if (typeof lm.lat !== 'number' || typeof lm.lon !== 'number' || (lm.lat === 0 && lm.lon === 0)) return;
      const st = styleMap[lm.kind] || styleMap.ruin;
      const m = L.circleMarker([lm.lat, lm.lon], {
        radius: st.radius, color: st.color, fillColor: st.fill,
        fillOpacity: lm.active ? 0.92 : 0.45, weight: 2
      });
      m.bindPopup(`<div style="color:#0f172a;"><strong>${st.glyph} ${escHtml(lm.name)}</strong><br/><span style="font-size:0.84em;color:#475569;">${escHtml(lm.subtitle)}</span></div>`);
      m.addTo(landmarksLayer);
    });
  } catch (e) { /* non-fatal */ }
}

// --- Map Navigation & Story Beat Trail ---
function flyToLocation(lat, lon, label) {
  if (typeof lat !== 'number' || typeof lon !== 'number' || (lat === 0 && lon === 0)) return;
  map.flyTo([lat, lon], Math.max(map.getZoom(), 4), { duration: 0.85 });
  if (focusMarker) map.removeLayer(focusMarker);
  focusMarker = L.circleMarker([lat, lon], {
    radius: 11, color: '#f3cf84', fillColor: '#d8ad5a', fillOpacity: 0.35, weight: 2.5
  }).addTo(map).bindPopup(`<strong style="color:#0f172a;">${escHtml(label)}</strong>`).openPopup();
}

function plotStoryTrail(story) {
  storyTrailLayer.clearLayers();
  const validBeats = (story.beats || []).filter(b => typeof b.lat === 'number' && typeof b.lon === 'number' && !(b.lat === 0 && b.lon === 0));
  if (!validBeats.length) {
    flyToLocation(story.lat, story.lon, story.title);
    return;
  }
  const coords = [];
  validBeats.forEach((b, idx) => {
    coords.push([b.lat, b.lon]);
    L.marker([b.lat, b.lon], {
      icon: L.divIcon({
        className: '',
        html: `<div class="beat-pin">${idx + 1}</div>`,
        iconSize: [24, 24], iconAnchor: [12, 12]
      })
    }).bindPopup(`<div style="color:#0f172a;"><strong>#${idx + 1} · Year ${b.year}</strong><br/>${escHtml(b.text)}</div>`).addTo(storyTrailLayer);
  });
  if (coords.length > 1) {
    L.polyline(coords, { color: '#f3cf84', weight: 2.5, opacity: 0.85, dashArray: '6, 5' }).addTo(storyTrailLayer);
    const padLeft = sidebar.classList.contains('collapsed') ? 40 : 320;
    const padRight = (window.legendsDrawerOpen && window.legendsDrawerOpen()) ? 590 : 40;
    map.fitBounds(L.latLngBounds(coords), {
      maxZoom: 4,
      paddingTopLeft: [padLeft, 80],
      paddingBottomRight: [padRight, 40]
    });
  } else {
    flyToLocation(coords[0][0], coords[0][1], story.title);
  }
  document.getElementById('hud-clear-trail').style.display = 'inline-flex';
}

function clearStoryTrail() {
  storyTrailLayer.clearLayers();
  document.getElementById('hud-clear-trail').style.display = 'none';
}

// --- Rich City Inspector ---
async function showInfoPanel(props) {
  const panel = document.getElementById('info-panel');
  document.getElementById('info-title').innerText = props.name || 'Location';
  const body = document.getElementById('info-body');
  const isTribe = props.type === 'tribe';

  let baseHtml = `
    <div style="display:flex; gap:6px; flex-wrap:wrap;">
      <span class="ld-badge epic">${escHtml(isTribe ? 'Nomadic Clan' : (props.type || 'City'))}</span>
      <span class="ld-badge">${escHtml(props.culture || 'Unknown Culture')}</span>
      <span class="ld-badge">${escHtml(props.biome || '')}</span>
    </div>
    <div class="info-row"><span class="info-label">Population</span><strong>${(props.population || 0).toLocaleString()}</strong></div>
  `;

  if (isTribe) {
    baseHtml += `
      <div class="info-row"><span class="info-label">Temperament</span><span>${props.aggressive ? 'Aggressive' : 'Peaceful'}</span></div>
      <div class="info-row"><span class="info-label">Status</span><span>${props.settling ? 'Seeking Settlement' : 'Wandering'}</span></div>
    `;
    body.innerHTML = baseHtml;
    panel.classList.add('visible');
    return;
  }

  body.innerHTML = baseHtml + '<div class="ld-meta">Loading vernacular architecture, cuisine &amp; court...</div>';
  panel.classList.add('visible');

  try {
    const det = await fetch(`api/city_detail?name=${encodeURIComponent(props.name)}`).then(r => {
      if (!r.ok) throw new Error('no detail');
      return r.json();
    });
    const dyes = (det.dyes || []).filter(d => d && d.name);
    const rulerHtml = det.ruler
      ? `<span class="ld-link" onclick="openPersonBio(${det.ruler.id})">${escHtml(det.ruler.title ? det.ruler.title + ' ' : '')}${escHtml(det.ruler.name)}</span>`
      : 'Vacant';
    const courtHtml = (det.court || []).length
      ? det.court.map(cm => `
          <div style="display:flex; justify-content:space-between; align-items:center; margin-top:3px;">
            <span><strong>${escHtml(cm.title)}:</strong> <span class="ld-link" onclick="openPersonBio(${cm.person_id})">${escHtml(cm.name)}</span></span>
            <span class="ld-badge ${cm.agenda==='Benevolent'?'triumphant':(cm.agenda==='Conspiring'||cm.agenda==='Corrupting'?'tragic':'')}">${escHtml(cm.agenda)}</span>
          </div>`).join('')
      : '<div class="ld-meta">No royal advisors appointed yet.</div>';

    body.innerHTML = `
      <div style="display:flex; gap:5px; flex-wrap:wrap;">
        <span class="ld-badge epic">${escHtml(det.climate || props.biome || 'City')}</span>
        <span class="ld-badge">${escHtml(det.culture_name || props.culture || '')}</span>
        ${det.ley > 0.45 ? `<span class="ld-badge magic">Ley ${det.ley.toFixed(2)}</span>` : ''}
        ${(det.active_plagues || []).map(pl => `<span class="ld-badge tragic">☣ ${escHtml(pl)}</span>`).join('')}
        ${(det.wonders || []).map(w => `<span class="ld-badge triumphant">★ ${escHtml(w)}</span>`).join('')}
      </div>
      ${det.culture_id !== undefined ? `
        <div class="ld-arch-row" style="margin:2px 0;">
          <img src="api/cultures/${det.culture_id}/arch.svg" alt="${escHtml(det.culture_name)} architecture" style="width:126px; height:94px;" />
          <div style="flex:1;">
            <div style="font-weight:700; color:var(--gold-bright); font-size:0.8rem;">${escHtml(det.arch_style || 'Vernacular Hall')}</div>
            <div class="ld-meta" style="margin-top:2px;">Pop ${(det.population || 0).toLocaleString()} · Founded Yr ${det.founded || 0}</div>
            <div class="ld-meta">Skies: ${escHtml(det.weather || 'calm')}</div>
            ${det.feast_dish ? `<div class="ld-meta" style="color:var(--ink-body); margin-top:3px;"><strong>Table:</strong> ${escHtml(det.feast_dish)} &amp; ${escHtml(det.signature_drink || '')}</div>` : ''}
          </div>
        </div>` : ''}
      ${dyes.length ? `<div>${dyes.map(d => `<span class="ld-swatch"><span class="ld-dot" style="background:${escHtml(d.hex)}"></span>${escHtml(d.name)}</span>`).join('')}</div>` : ''}
      ${det.flavor_text ? `<div class="info-flavor">${escHtml(det.flavor_text)}</div>` : ''}
      <div>
        <div class="ld-section-lbl" style="margin-top:2px;">Seat of Power</div>
        <div class="info-row"><span class="info-label">Ruler</span><span>${rulerHtml}</span></div>
        ${courtHtml}
      </div>
      <div>
        <div class="ld-section-lbl">Atmosphere &amp; Economy</div>
        <div class="info-row"><span class="info-label">Clouds / Sun / Yield</span><span>${Math.round((props.cloudCover||0)*100)}% / ${Math.round((props.sunlight||0)*100)}% / ${Math.round((props.harvestYield||1)*100)}%</span></div>
        <div class="info-row"><span class="info-label">Agri / Trade / Res</span><span>${(props.agriculture||0).toFixed(2)} / ${(props.trade||0).toFixed(2)} / ${(props.resources||0).toFixed(2)}</span></div>
      </div>
    `;
  } catch (e) {
    // Fallback for settlements not in Cities slice.
    body.innerHTML = baseHtml + (props.flavortext ? `<div class="info-flavor">${escHtml(props.flavortext)}</div>` : '');
  }
}

// --- Event Listeners ---
map.on('moveend zoomend', reloadGeoJSON);

const sidebar = document.getElementById('sidebar');
function toggleDock() {
  sidebar.classList.toggle('collapsed');
}
document.getElementById('dock-toggle-btn').onclick = toggleDock;
document.getElementById('btn-collapse-dock').onclick = toggleDock;
document.getElementById('btn-close-info').onclick = () => document.getElementById('info-panel').classList.remove('visible');
document.getElementById('hud-clear-trail').onclick = clearStoryTrail;

document.getElementById('displayModeSelect').onchange = (e) => { state.displayMode = parseInt(e.target.value, 10); updateMap(); };
document.getElementById('borderSelect').onchange = (e) => { state.displayModeBorders = parseInt(e.target.value, 10); reloadGeoJSON(); };
document.getElementById('vectorSelect').onchange = (e) => { state.drawVectorMode = parseInt(e.target.value, 10); updateMap(); };

function setupToggle(id, prop, callback = updateMap) {
  const btn = document.getElementById(id);
  if (!btn) return;
  btn.onclick = () => {
    state[prop] = !state[prop];
    btn.classList.toggle('active', state[prop]);
    callback();
  };
}
setupToggle('btn-rivers', 'drawRivers');
setupToggle('btn-trade', 'drawTradeRoutes');
setupToggle('btn-shadows', 'drawShadows');
setupToggle('btn-aspect', 'drawAspectShadows');
setupToggle('btn-tribes', 'drawTribes', reloadGeoJSON);
setupToggle('btn-storms', 'drawStorms', reloadWeather);
setupToggle('btn-landmarks', 'showLandmarks', reloadLandmarks);

function doTickYear() {
  fetch('tick_year').then(() => {
    updateMap();
    if (window.legendsDrawerOpen && window.legendsDrawerOpen()) window.loadLegendsTab();
  });
}
function doTickCentury() {
  fetch('tick_century').then(() => {
    updateMap();
    if (window.legendsDrawerOpen && window.legendsDrawerOpen()) window.loadLegendsTab();
  });
}

document.getElementById('btn-tick-day').onclick = () => { fetch('tick_day?days=2').then(() => updateMap()); };
document.getElementById('btn-tick-year').onclick = doTickYear;
document.getElementById('hud-tick-year').onclick = doTickYear;
document.getElementById('btn-tick-century').onclick = doTickCentury;
document.getElementById('hud-tick-century').onclick = doTickCentury;

document.getElementById('btn-watch-weather').onclick = () => {
  state.isWatchingWeather = !state.isWatchingWeather;
  const btn = document.getElementById('btn-watch-weather');
  const txt = document.getElementById('weather-play-text');
  btn.classList.toggle('active', state.isWatchingWeather);
  if (state.isWatchingWeather) {
    txt.innerText = 'Stop';
    state.weatherInterval = setInterval(() => {
      fetch('tick_day?days=2').then(() => { tl.redraw(); reloadWeather(); refreshHUD(); });
    }, 650);
  } else {
    txt.innerText = 'Watch';
    clearInterval(state.weatherInterval);
  }
};

document.getElementById('btn-play-pause').onclick = () => {
  state.isSimulating = !state.isSimulating;
  const btn = document.getElementById('btn-play-pause');
  const text = document.getElementById('play-text');
  const icon = document.getElementById('play-icon');
  if (state.isSimulating) {
    btn.classList.add('playing');
    text.innerText = 'Pause Chronicle';
    icon.setAttribute('data-lucide', 'pause');
    state.simInterval = setInterval(doTickYear, 1200);
  } else {
    btn.classList.remove('playing');
    text.innerText = 'Play Chronicle';
    icon.setAttribute('data-lucide', 'play');
    clearInterval(state.simInterval);
  }
  if (window.lucide) lucide.createIcons();
};

const timeRange = document.getElementById('timeOfDayRange');
const timeLabel = document.getElementById('timeOfDayLabel');
timeRange.oninput = (e) => {
  const val = parseFloat(e.target.value);
  const hours = Math.floor(val);
  const mins = Math.floor((val - hours) * 60);
  timeLabel.innerText = `${hours.toString().padStart(2, '0')}:${mins.toString().padStart(2, '0')}`;
  state.timeOfDay = val;
};
timeRange.onchange = () => { fetch(`set_hour_of_day/${state.timeOfDay}`).then(() => updateMap()); };

document.addEventListener('keydown', (e) => {
  if (e.target.tagName === 'INPUT' || e.target.tagName === 'SELECT') return;
  const k = e.key.toLowerCase();
  if (k === 'd') {
    state.displayMode = (state.displayMode + 1) % displayModeNames.length;
    document.getElementById('displayModeSelect').value = state.displayMode;
    updateMap();
  } else if (k === 'b') {
    state.displayModeBorders = (state.displayModeBorders + 1) % displayModeBordersNames.length;
    document.getElementById('borderSelect').value = state.displayModeBorders;
    reloadGeoJSON();
  } else if (k === 'w') {
    state.drawVectorMode = (state.drawVectorMode + 1) % drawVectorModeNames.length;
    document.getElementById('vectorSelect').value = state.drawVectorMode;
    updateMap();
  } else if (k === 'r') document.getElementById('btn-rivers').click();
  else if (k === 's') document.getElementById('btn-shadows').click();
  else if (k === 'a') document.getElementById('btn-aspect').click();
  else if (k === 'm') toggleDock();
  else if (k === 'l' && window.toggleLegendsDrawer) window.toggleLegendsDrawer();
  else if (k === 'escape') {
    document.getElementById('bio-modal-backdrop').classList.remove('open');
  }
});

// Boot map & HUD
initUI();
reloadGeoJSON();
reloadLandmarks();
refreshHUD();

if (L.Control && L.Control.Measure) {
  new L.Control.Measure({
    position: 'bottomright', unit: 'metric', activeColor: '#d8ad5a', completedColor: '#f3cf84'
  }).addTo(map);
}
