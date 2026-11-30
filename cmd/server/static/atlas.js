// --- Grand World Atlas Drawer, Search, Story Trails, Family Tree Modal & Packs ---

const legendsDrawer = document.getElementById('legends-drawer');
const ldBody = document.getElementById('ld-body');
const ldSub = document.getElementById('ld-subfilters');
const ldSearch = document.getElementById('ld-search');
let legendsTab = 'stories';
let legendsSubFilter = 'all';
let storyCacheById = {};

window.legendsDrawerOpen = () => legendsDrawer.classList.contains('open');

function toggleLegendsDrawer(forceOpen) {
  const open = forceOpen === undefined ? !legendsDrawer.classList.contains('open') : forceOpen;
  legendsDrawer.classList.toggle('open', open);
  if (open) loadLegendsTab();
}
window.toggleLegendsDrawer = toggleLegendsDrawer;

document.getElementById('btn-legends').onclick = () => toggleLegendsDrawer();
document.getElementById('btn-close-legends').onclick = () => toggleLegendsDrawer(false);
document.getElementById('btn-refresh-legends').onclick = () => loadLegendsTab();

document.querySelectorAll('#ld-tabs .ld-tab').forEach(btn => {
  btn.onclick = () => {
    document.querySelectorAll('#ld-tabs .ld-tab').forEach(b => b.classList.remove('active'));
    btn.classList.add('active');
    legendsTab = btn.dataset.tab;
    legendsSubFilter = 'all';
    ldSearch.value = '';
    loadLegendsTab();
  };
});

// Live client-side search filtering over rendered cards inside the active tab!
ldSearch.addEventListener('input', () => {
  const q = ldSearch.value.trim().toLowerCase();
  ldBody.querySelectorAll('.ld-card').forEach(card => {
    if (!q) { card.style.display = ''; return; }
    card.style.display = card.textContent.toLowerCase().includes(q) ? '' : 'none';
  });
});

function renderSubFilters(pills) {
  ldSub.innerHTML = '';
  if (!pills || !pills.length) return;
  pills.forEach(p => {
    const b = document.createElement('button');
    b.className = 'ld-pill' + (legendsSubFilter === p.id ? ' active' : '');
    b.textContent = p.label;
    b.onclick = () => { legendsSubFilter = p.id; loadLegendsTab(); };
    ldSub.appendChild(b);
  });
}

// --- Character Biography & Visual Family Tree Modal ---
const bioBackdrop = document.getElementById('bio-modal-backdrop');
const bioTitle = document.getElementById('bio-modal-title');
const bioBody = document.getElementById('bio-modal-body');
document.getElementById('btn-close-bio').onclick = () => bioBackdrop.classList.remove('open');
bioBackdrop.onclick = (e) => { if (e.target === bioBackdrop) bioBackdrop.classList.remove('open'); };

async function openPersonBio(id) {
  if (!id) return;
  bioBackdrop.classList.add('open');
  bioTitle.textContent = 'Loading Biography...';
  bioBody.innerHTML = '<div class="ld-meta">Retrieving archived lineage and deeds...</div>';
  try {
    const b = await fetch(`api/people/${id}`).then(r => r.json());
    const p = b.person || {};
    bioTitle.textContent = `${p.title ? p.title + ' ' : ''}${p.full_name || 'Unknown'}${p.alive ? '' : ' †'}`;

    const treeNode = (rel, roleLbl) => rel
      ? `<div class="ft-node" onclick="openPersonBio(${rel.id})"><span style="color:var(--ink-muted);font-size:0.65rem;">${roleLbl}</span><br/>${escHtml(rel.full_name)}${rel.alive ? '' : ' †'}</div>`
      : `<div class="ft-node empty"><span style="font-size:0.65rem;">${roleLbl}</span><br/>Unknown</div>`;

    const kidsHtml = (b.children && b.children.length)
      ? `<div class="ft-connector"></div><div class="ft-row">${b.children.map(c => treeNode(c, 'Child')).join('')}</div>`
      : '';

    bioBody.innerHTML = `
      <div class="ld-card">
        <div style="margin-bottom:6px;">
          ${p.archetype ? `<span class="ld-badge epic">${escHtml(p.archetype)}</span>` : ''}
          ${p.education ? `<span class="ld-badge">${escHtml(p.education)}</span>` : ''}
          ${p.court_role ? `<span class="ld-badge">${escHtml(p.court_role)} · ${escHtml(p.court_entity||'')}</span>` : ''}
          ${p.arcane_school ? `<span class="ld-badge magic">${escHtml(p.arcane_school)}</span>` : ''}
        </div>
        <div class="ld-meta" style="color:var(--ink-body);">
          ${escHtml(p.culture_name || 'Unknown Culture')} · Born Yr ${p.birth_year} · Age ${p.age} · ${p.alive ? 'Living' : ('Died Yr ' + p.death_year + ' (' + escHtml(p.cause_of_death || 'natural causes') + ')')}
        </div>
        <div class="ld-meta" style="margin-top:3px;">Karma ${(p.karma||0).toFixed(2)} · Renown ${(p.popularity||0).toFixed(2)} · Stress ${Math.round(p.stress||0)}</div>
        ${(p.statuses && p.statuses.length) ? `<div style="margin-top:6px;">${p.statuses.map(st => `<span class="ld-badge magic" title="${escHtml(st.source || st.tag)} (Since Yr ${st.since_year})">${escHtml(st.label || st.tag)}</span>`).join('')}</div>` : ''}

        <div class="ld-section-lbl">Visual Family Lineage</div>
        <div class="family-tree">
          <div class="ft-row">
            ${treeNode(b.father, 'Father')}
            ${treeNode(b.mother, 'Mother')}
          </div>
          <div class="ft-connector"></div>
          <div class="ft-row">
            <div class="ft-node self">${escHtml(p.full_name)}</div>
            ${b.spouse ? `<span style="color:var(--gold);">♥</span>${treeNode(b.spouse, 'Spouse')}` : ''}
          </div>
          ${kidsHtml}
        </div>

        ${(p.upbringing_notes && p.upbringing_notes.length) ? `<div class="ld-section-lbl">Formative Upbringing</div><div class="ld-meta" style="color:var(--ink-body);">${p.upbringing_notes.map(n => '• ' + escHtml(n)).join('<br/>')}</div>` : ''}
        ${(p.grudges && p.grudges.length) ? `<div class="ld-section-lbl">Personal Grudges</div><div class="ld-meta" style="color:#fca5a5;">${p.grudges.map(g => `• Against <span class="ld-link" onclick="openPersonBio(${g.against_id})">${escHtml(g.against_name)}</span>: ${escHtml(g.reason)} (Yr ${g.year})`).join('<br/>')}</div>` : ''}
        ${(p.obsessions && p.obsessions.length) ? `<div class="ld-section-lbl">Passions &amp; Obsessions</div><div class="ld-meta" style="color:#f9a8d4;">${p.obsessions.map(o => `• ${o.kind==='Love'?'♥':(o.kind==='Hatred'?'⚔':'🔥')} <strong>${escHtml(o.kind)}</strong> toward <span class="ld-link" onclick="openPersonBio(${o.target_id})">${escHtml(o.target_name)}</span>: ${escHtml(o.reason)} (Yr ${o.year})`).join('<br/>')}</div>` : ''}
        ${(p.vows && p.vows.length) ? `<div class="ld-section-lbl">Sworn Vows</div><div class="ld-meta" style="color:var(--ink-body);">${p.vows.map(v => '• ' + escHtml(v.description)).join('<br/>')}</div>` : ''}
        ${(p.artifacts && p.artifacts.length) ? `<div class="ld-section-lbl">Heirlooms</div><div class="ld-meta" style="color:var(--gold-bright);">${escHtml(p.artifacts.join(', '))}</div>` : ''}
      </div>

      <div class="ld-section-lbl">Life Chronicle (${(b.events||[]).length} archived events)</div>
      ${(b.events || []).length ? (b.events || []).slice(-20).map(ev => `
        <div class="ld-card" style="padding:9px 11px;">
          <div class="ld-meta"><strong>Year ${ev.year}</strong> · <span class="ld-badge">${escHtml(ev.type)}</span></div>
          <div class="ld-prose" style="margin:4px 0 0; font-size:0.86rem;">${escHtml(ev.message)}</div>
        </div>`).join('') : '<div class="ld-meta">No individual events archived.</div>'}
    `;
  } catch (err) {
    bioBody.innerHTML = `<div class="ld-card">Could not load biography: ${escHtml(err.message)}</div>`;
  }
}
window.openPersonBio = openPersonBio;

// --- Main Tab Loader ---
async function loadLegendsTab() {
  ldBody.innerHTML = '<div class="ld-meta">Consulting the Grand Archives...</div>';
  try {
    if (legendsTab === 'stories') {
      renderSubFilters([
        {id:'all', label:'All Sagas'}, {id:'tragic', label:'Heartbreaking'},
        {id:'triumphant', label:'Triumphant'}, {id:'heartwarming', label:'Heartwarming'},
        {id:'epic', label:'Epic'}
      ]);
      const data = await fetch(`api/stories?tone=${encodeURIComponent(legendsSubFilter)}&limit=30`).then(r => r.json());
      const list = data.stories || [];
      storyCacheById = {};
      list.forEach(s => { storyCacheById[s.id] = s; });
      if (!list.length) {
        ldBody.innerHTML = '<div class="ld-card">No sagas recorded yet. Click <strong>+100y</strong> on the top bar to let history unfold!</div>';
        return;
      }
      ldBody.innerHTML = list.map(s => `
        <div class="ld-card">
          <div class="ld-card-head">
            <div>
              <span class="ld-badge ${escHtml(s.tone)}">${escHtml(s.tone)}</span>
              <span class="ld-badge">${escHtml(s.kind)}</span>
              <div class="ld-title" style="margin-top:4px;">${escHtml(s.title)}</div>
              <div class="ld-meta">Years ${s.start_year}–${s.end_year}${s.culture_name ? ' · ' + escHtml(s.culture_name) : ''}</div>
            </div>
            <div style="display:flex; gap:4px;">
              <button class="ld-fly" onclick="plotStoryTrailById('${escHtml(s.id)}')" title="Plot Story Beats on Map">Plot Trail</button>
              <button class="ld-fly subtle" onclick="flyToLocation(${s.lat}, ${s.lon}, '${escHtml(s.title)}')">Locate</button>
            </div>
          </div>
          <div class="ld-prose">${escHtml(s.prose)}</div>
          ${(s.protagonists && s.protagonists.length) ? `<div class="ld-meta"><strong>Cast:</strong> ${escHtml(s.protagonists.slice(0,5).join(', '))}</div>` : ''}
        </div>
      `).join('');

    } else if (legendsTab === 'houses') {
      renderSubFilters([{id:'all', label:'Dynastic Houses'}, {id:'feuds', label:'Blood Feuds'}]);
      const data = await fetch('api/houses').then(r => r.json());
      if (legendsSubFilter === 'feuds') {
        const feuds = data.feuds || [];
        ldBody.innerHTML = feuds.length ? feuds.map(f => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(f.name)} <span class="ld-badge ${f.active ? 'tragic' : 'heartwarming'}">${f.active ? 'Raging' : 'Reconciled'}</span></div>
            <div class="ld-meta">Years ${f.start_year}–${f.end_year || 'present'} · ${f.casualties} fallen</div>
            <div class="ld-prose" style="margin:5px 0 2px;">${escHtml(f.cause)}</div>
            ${f.resolution ? `<div class="ld-meta" style="color:var(--emerald);"><strong>Resolution:</strong> ${escHtml(f.resolution)}</div>` : ''}
          </div>`).join('') : '<div class="ld-meta">No dynastic blood feuds sparked yet.</div>';
      } else {
        const houses = data.houses || [];
        ldBody.innerHTML = houses.length ? houses.map(h => `
          <div class="ld-card">
            <div class="ld-card-head">
              <div>
                <div class="ld-title">${escHtml(h.name)} <span class="ld-badge epic">Renown ${Math.round(h.renown||0)}</span></div>
                <div class="ld-meta">${escHtml(h.culture_name)}${h.seat_city_name ? ' · Seat: ' + escHtml(h.seat_city_name) : ''} · Founded Yr ${h.founded_year}</div>
              </div>
              <button class="ld-fly" onclick="flyToLocation(${h.lat}, ${h.lon}, '${escHtml(h.name)}')">Locate</button>
            </div>
            <div class="ld-crest-row">
              <img src="api/houses/${h.id}/crest.svg" alt="${escHtml(h.name)} Coat of Arms" />
              <div>
                <div style="font-family:'Newsreader',serif; font-style:italic; font-size:0.95rem; color:var(--gold-bright); margin-bottom:4px;">“${escHtml(h.motto)}”</div>
                <div class="ld-meta">Founder: <span class="ld-link" onclick="openPersonBio(${h.founder_id})">${escHtml(h.founder_name)}</span></div>
                <div class="ld-meta">Lineage: ${h.living_count} living / ${h.total_members} across history · Charge: ${escHtml((h.heraldry||{}).charge_label||'')}</div>
                ${(h.heirlooms && h.heirlooms.length) ? `<div class="ld-meta" style="color:var(--ink-body);"><strong>Heirlooms:</strong> ${escHtml(h.heirlooms.join(', '))}</div>` : ''}
              </div>
            </div>
          </div>`).join('') : '<div class="ld-meta">No dynastic houses established yet. Tick a century to see great lineages emerge!</div>';
      }

    } else if (legendsTab === 'folklore') {
      renderSubFilters([
        {id:'all', label:'Creation Myths'}, {id:'ballads', label:'Folk Ballads'}, {id:'prophecies', label:'Prophecies'}
      ]);
      const data = await fetch('api/folklore').then(r => r.json());
      if (legendsSubFilter === 'ballads') {
        const list = (data.ballads || []).slice().reverse();
        ldBody.innerHTML = list.length ? list.map(b => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(b.title)} <span class="ld-badge ${escHtml(b.tone)}">${escHtml(b.tone)}</span></div>
            <div class="ld-meta">Year ${b.year} · ${escHtml(b.bard_name)} · Sung over ${escHtml(b.sung_over)}</div>
            <div class="ld-verse">${(b.verses||[]).map(v => escHtml(v)).join('<br/>')}</div>
          </div>`).join('') : '<div class="ld-meta">No folk ballads composed yet.</div>';
      } else if (legendsSubFilter === 'prophecies') {
        const list = (data.prophecies || []).slice().reverse();
        ldBody.innerHTML = list.length ? list.map(p => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(p.title)} <span class="ld-badge ${p.fulfilled ? 'triumphant' : 'epic'}">${p.fulfilled ? 'Fulfilled Yr ' + p.fulfilled_year : 'Standing'}</span></div>
            <div class="ld-meta">Spoken Year ${p.spoken_year} by <span class="ld-link" onclick="openPersonBio(${p.prophet_id})">${escHtml(p.prophet_name)}</span> (${escHtml(p.culture_name)})</div>
            <div class="ld-verse">“${escHtml(p.text)}”</div>
            ${p.fulfillment_text ? `<div class="ld-meta" style="color:var(--emerald);"><strong>Fulfillment:</strong> ${escHtml(p.fulfillment_text)}</div>` : ''}
          </div>`).join('') : '<div class="ld-meta">No prophecies uttered yet.</div>';
      } else {
        const list = data.creation_myths || [];
        ldBody.innerHTML = list.length ? list.map(cm => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(cm.title)} <span class="ld-badge">${escHtml(cm.culture_name)}</span><span class="ld-badge epic">${escHtml(cm.origin_element)}</span></div>
            <div class="ld-meta">Totem: ${escHtml(cm.totem_creature)}</div>
            <div class="ld-prose">${escHtml(cm.text)}</div>
          </div>`).join('') : '<div class="ld-meta">No creation myths recorded yet.</div>';
      }

    } else if (legendsTab === 'world') {
      renderSubFilters([
        {id:'all', label:'Ancient Ruins'}, {id:'expeditions', label:'Expeditions'},
        {id:'plagues', label:'Plagues & Cures'}, {id:'festivals', label:'Festivals'}
      ]);
      const data = await fetch('api/world_events').then(r => r.json());
      if (legendsSubFilter === 'expeditions') {
        const list = (data.expeditions || []).slice().reverse();
        ldBody.innerHTML = list.length ? list.map(ex => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(ex.name)} <span class="ld-badge ${ex.outcome==='Cursed Awakening'?'tragic':'triumphant'}">${escHtml(ex.outcome)}</span></div>
            <div class="ld-meta">Year ${ex.start_year} · Led by <span class="ld-link" onclick="openPersonBio(${ex.leader_id})">${escHtml(ex.leader_name)}</span> of ${escHtml(ex.sponsor_city)}</div>
            <div class="ld-prose">${escHtml(ex.summary)}</div>
          </div>`).join('') : '<div class="ld-meta">No ruin expeditions launched yet.</div>';
      } else if (legendsSubFilter === 'plagues') {
        const list = (data.plagues || []).slice().reverse();
        ldBody.innerHTML = list.length ? list.map(pl => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(pl.name)} <span class="ld-badge ${pl.active?'tragic':(pl.cured?'triumphant':'epic')}">${pl.active ? 'Active' : (pl.cured ? 'Cured Yr ' + pl.end_year : 'Subsided Yr ' + pl.end_year)}</span></div>
            <div class="ld-meta">${escHtml(pl.strain)} · Origin: ${escHtml(pl.origin_city_name)} (Yr ${pl.start_year}) · ${pl.total_deaths} fallen · Reached ${(pl.infected_city_names||[]).join(', ')}</div>
            ${pl.cured ? `<div class="ld-meta" style="color:var(--emerald); margin-top:4px;"><strong>Cure:</strong> <span class="ld-link" onclick="openPersonBio(${pl.cured_by_id})">${escHtml(pl.cured_by_name)}</span> brewed ${escHtml(pl.remedy_used)}.</div>` : ''}
            ${(pl.notables_lost && pl.notables_lost.length) ? `<div class="ld-meta" style="color:#fca5a5;"><strong>Notables Lost:</strong> ${escHtml(pl.notables_lost.join(', '))}</div>` : ''}
          </div>`).join('') : '<div class="ld-meta">No epidemics recorded yet.</div>';
      } else if (legendsSubFilter === 'festivals') {
        const list = (data.festivals || []).slice().reverse();
        ldBody.innerHTML = list.length ? list.map(fe => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(fe.name)} <span class="ld-badge heartwarming">${escHtml(fe.kind)}</span></div>
            <div class="ld-meta">Year ${fe.year} · ${escHtml(fe.host_city_name)} (${escHtml(fe.culture_name)}) · Honoree: <span class="ld-link" onclick="openPersonBio(${fe.champion_id})">${escHtml(fe.champion_name)}</span></div>
            <div class="ld-prose">${escHtml(fe.highlight)}</div>
            <div class="ld-meta"><strong>Banquet Menu:</strong> ${escHtml(fe.featured_dish)} &amp; ${escHtml(fe.featured_drink)}</div>
          </div>`).join('') : '<div class="ld-meta">No grand festivals hosted yet.</div>';
      } else {
        const list = data.ruins || [];
        ldBody.innerHTML = list.length ? list.map(ru => `
          <div class="ld-card">
            <div class="ld-card-head">
              <div>
                <div class="ld-title">${escHtml(ru.name)} <span class="ld-badge ${ru.explored?'triumphant':'epic'}">${ru.explored ? 'Explored Yr ' + ru.explored_year : 'Unexplored'}</span><span class="ld-badge">${escHtml(ru.age_kind)}</span></div>
                <div class="ld-meta">${escHtml(ru.arch_style)}</div>
              </div>
              <button class="ld-fly" onclick="flyToLocation(${ru.lat}, ${ru.lon}, '${escHtml(ru.name)}')">Locate</button>
            </div>
            <div class="ld-prose">${escHtml(ru.lore)}</div>
            ${ru.discovery_summary ? `<div class="ld-meta" style="color:var(--emerald);"><strong>Discovery:</strong> ${escHtml(ru.discovery_summary)}</div>` : ''}
          </div>`).join('') : '<div class="ld-meta">No ruins charted yet.</div>';
      }

    } else if (legendsTab === 'cultures') {
      renderSubFilters([]);
      const list = await fetch('api/cultures').then(r => r.json());
      ldBody.innerHTML = (list || []).map(c => {
        const arch = c.architecture || {};
        const att = c.attire || {};
        const cui = c.cuisine || {};
        const dyes = [att.primary_dye, att.accent_dye, att.noble_dye].filter(d => d && d.name);
        const dishes = (cui.dishes || []).slice(0, 4);
        const drinks = (cui.signature_drinks || []).slice(0, 2);
        return `
        <div class="ld-card">
          <div class="ld-card-head">
            <div>
              <div class="ld-title">${escHtml(c.name)} <span class="ld-badge epic">${escHtml(arch.climate || c.type)}</span>${c.arcane_school ? `<span class="ld-badge magic">${escHtml(c.arcane_school)}</span>` : ''}</div>
              <div class="ld-meta">Prestige ${Math.round(c.prestige || 0)}${c.golden_age_years > 0 ? ' · ★ Golden Age!' : ''} · ${(c.skills||[]).slice(0,5).join(', ')}</div>
            </div>
            <button class="ld-fly" onclick="flyToLocation(${c.origin_lat}, ${c.origin_lon}, '${escHtml(c.name)}')">Locate</button>
          </div>
          <div class="ld-arch-row">
            <img src="api/cultures/${c.id}/arch.svg" alt="${escHtml(c.name)} vernacular facade" />
            <div class="ld-meta" style="color:var(--ink-body);">${escHtml(c.arch_description || '')}</div>
          </div>
          ${(c.ethos && c.ethos.length) ? `<div class="ld-section-lbl">Traditions</div><div>${c.ethos.map(e => `<span class="ld-badge">${escHtml(e.name)}</span>`).join('')}</div>` : ''}
          ${att.everyday_dress ? `
            <div class="ld-section-lbl">Clothing &amp; Natural Dyes</div>
            <div class="ld-meta" style="color:var(--ink-body);"><strong>Everyday:</strong> ${escHtml(att.everyday_dress)}</div>
            <div class="ld-meta" style="color:var(--ink-body);"><strong>Nobility:</strong> ${escHtml(att.noble_regalia)}</div>
            <div style="margin-top:4px;">${dyes.map(d => `<span class="ld-swatch"><span class="ld-dot" style="background:${escHtml(d.hex)}"></span>${escHtml(d.name)}${d.source_species ? ' ('+escHtml(d.source_species)+')' : ''}</span>`).join('')}</div>
          ` : ''}
          ${dishes.length ? `
            <div class="ld-section-lbl">Cuisine &amp; Beverages</div>
            <div class="ld-meta" style="color:var(--ink-body);">${dishes.map(d => `• <strong>${escHtml(d.name)}</strong> (${escHtml(d.role)})`).join('<br/>')}</div>
            ${drinks.length ? `<div class="ld-meta" style="margin-top:4px;"><strong>Drinks:</strong> ${drinks.map(d => escHtml(d.name)).join(', ')}</div>` : ''}
          ` : ''}
          ${(c.specialties && c.specialties.length) ? `<div class="ld-section-lbl">Appellation Exports</div><div class="ld-meta">${c.specialties.map(s => escHtml(s.name)).join(' · ')}</div>` : ''}
        </div>`;
      }).join('');

    } else if (legendsTab === 'ecology') {
      renderSubFilters([
        {id:'all', label:'All Life'}, {id:'flora', label:'Plants'},
        {id:'fauna', label:'Animals'}, {id:'funga', label:'Mushrooms & Fungi'}
      ]);
      const list = await fetch(`api/ecology?kingdom=${encodeURIComponent(legendsSubFilter)}`).then(r => r.json());
      ldBody.innerHTML = (list || []).slice(0, 80).map(sp => `
        <div class="ld-card">
          <div class="ld-card-head">
            <div>
              <div class="ld-title">${escHtml(sp.name)} <span class="ld-badge epic">${escHtml(sp.kingdom)}</span><span class="ld-badge">${escHtml(sp.family)}</span></div>
              <div class="ld-meta">${escHtml(sp.ecosphere)} · ${sp.habitat_count} regions${sp.domesticable ? ' · Domesticable' : ''}${sp.flavor_profile ? ' · Taste: ' + escHtml(sp.flavor_profile) : ''}</div>
            </div>
            <button class="ld-fly" onclick="flyToLocation(${sp.origin_lat}, ${sp.origin_lon}, '${escHtml(sp.name)}')">Habitat</button>
          </div>
          <div>${(sp.traits || []).map(t => `<span class="ld-badge">${escHtml(t)}</span>`).join('')}
          ${sp.dye_color ? `<span class="ld-swatch"><span class="ld-dot" style="background:${escHtml(sp.dye_hex)}"></span>${escHtml(sp.dye_color)}</span>` : ''}</div>
          ${sp.material_name ? `<div class="ld-meta" style="margin-top:4px;"><strong>Material:</strong> ${escHtml(sp.material_name)}</div>` : ''}
        </div>
      `).join('');

    } else if (legendsTab === 'people') {
      renderSubFilters([]);
      const bundle = await fetch('api/chronicle').then(r => r.json());
      const renderPerson = (p, roleClass) => `
        <div class="ld-card">
          <div class="ld-card-head">
            <div>
              <span class="ld-badge ${roleClass}">${escHtml(p.archetype || (roleClass === 'triumphant' ? 'Hero' : 'Villain'))}</span>
              ${p.education ? `<span class="ld-badge">${escHtml(p.education)}</span>` : ''}
              ${p.court_role ? `<span class="ld-badge">${escHtml(p.court_role)} · ${escHtml(p.court_entity||'')}</span>` : ''}
              ${p.arcane_school ? `<span class="ld-badge magic">${escHtml(p.arcane_school)}</span>` : ''}
              <div class="ld-title" style="margin-top:4px;"><span class="ld-link" onclick="openPersonBio(${p.id})">${escHtml(p.title ? p.title + ' ' : '')}${escHtml(p.full_name)}</span> ${p.alive ? '' : '†'}</div>
              <div class="ld-meta">${escHtml(p.culture_name || '')} · Age ${p.age} · Karma ${(p.karma||0).toFixed(2)} · Renown ${(p.popularity||0).toFixed(2)} · Stress ${Math.round(p.stress||0)}</div>
            </div>
            <button class="ld-fly subtle" onclick="openPersonBio(${p.id})">Lineage</button>
          </div>
          ${p.cause_of_death ? `<div class="ld-meta"><strong>Fate:</strong> ${escHtml(p.cause_of_death)} (Year ${p.death_year})</div>` : ''}
          ${(p.statuses && p.statuses.length) ? `<div style="margin-top:5px;">${p.statuses.map(st => `<span class="ld-badge magic" title="${escHtml(st.source || st.tag)}">${escHtml(st.label || st.tag)}</span>`).join('')}</div>` : ''}
          ${(p.upbringing_notes && p.upbringing_notes.length) ? `<div class="ld-meta" style="color:var(--ink-body);"><strong>Upbringing:</strong> ${escHtml(p.upbringing_notes.join('; '))}</div>` : ''}
          ${(p.vows && p.vows.length) ? `<div class="ld-meta"><strong>Vows:</strong> ${p.vows.map(v => escHtml(v.description)).join('; ')}</div>` : ''}
          ${(p.artifacts && p.artifacts.length) ? `<div class="ld-meta" style="color:var(--gold-bright);"><strong>Heirlooms:</strong> ${escHtml(p.artifacts.join(', '))}</div>` : ''}
        </div>`;
      const heroes = (bundle.heroes || []).map(p => renderPerson(p, 'triumphant')).join('');
      const villains = (bundle.villains || []).map(p => renderPerson(p, 'tragic')).join('');
      ldBody.innerHTML = `<div class="ld-section-lbl">Celebrated Heroes</div>${heroes || '<div class="ld-meta">No celebrated heroes yet.</div>'}
        <div class="ld-section-lbl">Infamous Villains &amp; Fallen</div>${villains || '<div class="ld-meta">No infamous villains yet.</div>'}`;

    } else if (legendsTab === 'intrigue') {
      renderSubFilters([
        {id:'all', label:'Courts & Councils'}, {id:'plans', label:'Plan Graphs (GOAP)'},
        {id:'schemes', label:'Conspiracies'}, {id:'secrets', label:'Secrets & Hooks'}, {id:'rumors', label:'Rumors'}
      ]);
      const data = await fetch('api/intrigue').then(r => r.json());
      if (legendsSubFilter === 'all') {
        const courts = data.courts || [];
        ldBody.innerHTML = courts.length ? courts.map(ct => `
          <div class="ld-card">
            <div class="ld-card-head">
              <div>
                <div class="ld-title">${escHtml(ct.entity_name)} <span class="ld-badge epic">${escHtml(ct.kind)}</span></div>
                <div class="ld-meta">Ruler: <strong>${escHtml(ct.ruler_name || 'Vacant')}</strong></div>
              </div>
              <button class="ld-fly" onclick="flyToLocation(${ct.lat}, ${ct.lon}, '${escHtml(ct.entity_name)}')">Locate</button>
            </div>
            ${(ct.members || []).map(cm => `
              <div class="ld-meta" style="color:var(--ink-body); margin-top:4px;">• <strong>${escHtml(cm.title)}</strong>: <span class="ld-link" onclick="openPersonBio(${cm.person_id})">${escHtml(cm.person_name)}</span> <span class="ld-badge ${cm.agenda==='Benevolent'?'triumphant':(cm.agenda==='Conspiring'||cm.agenda==='Corrupting'?'tragic':'')}">${escHtml(cm.agenda)}</span></div>
            `).join('')}
          </div>`).join('') : '<div class="ld-meta">No royal courts or tribal councils active yet.</div>';
      } else if (legendsSubFilter === 'plans') {
        const arcs = (data.goap_arcs || []).slice().reverse();
        const badgeFor = st => st==='Succeeded' ? 'triumphant' : (st==='Disrupted'||st==='Failed' ? 'tragic' : (st==='Active' ? 'magic' : 'epic'));
        const stepIcon = st => st==='succeeded' ? '✓' : (st==='messy' ? '⚠' : (st==='failed' ? '✗' : (st==='disrupted' ? '⚡' : '⏳')));
        const stepCls = st => st==='succeeded' ? 'triumphant' : (st==='messy' ? 'epic' : (st==='failed'||st==='disrupted' ? 'tragic' : 'magic'));
        ldBody.innerHTML = arcs.length ? arcs.map(a => {
          const pastPills = (a.steps || []).map(s => `<span class="ld-badge ${stepCls(s.status)}" title="${escHtml(s.message||'')}">${stepIcon(s.status)} ${escHtml(s.title)}</span>`);
          const nextPills = (a.planned_titles || []).map(t => `<span class="ld-badge" style="opacity:0.75;">⏳ ${escHtml(t)}</span>`);
          const chainHtml = pastPills.concat(nextPills).join(' <span style="color:var(--ink-muted);">→</span> ');
          return `
          <div class="ld-card">
            <div class="ld-title">${escHtml(a.goal_title)} <span class="ld-badge ${badgeFor(a.status)}">${escHtml(a.status)}</span>${a.replans > 0 ? `<span class="ld-badge epic">Replanned ×${a.replans}</span>` : ''}${a.publicly_exposed ? `<span class="ld-badge tragic">Exposed!</span>` : ''}</div>
            <div class="ld-meta">
              <span class="ld-link" onclick="openPersonBio(${a.actor_id})">${escHtml(a.actor_name)}</span>${a.target_id ? ` → <span class="ld-link" onclick="openPersonBio(${a.target_id})">${escHtml(a.target_name)}</span>` : ''}
              ${a.city_name ? ' · ' + escHtml(a.city_name) : ''} · Years ${a.start_year}–${a.end_year || 'ongoing'}
            </div>
            <div class="ld-meta" style="color:var(--ink-body); margin-top:3px;"><strong>Motive:</strong> ${escHtml(a.motive)}</div>
            ${(a.co_conspirator_names && a.co_conspirator_names.length) ? `<div class="ld-meta"><strong>Accomplices:</strong> ${escHtml(a.co_conspirator_names.join(', '))}</div>` : ''}
            ${a.exposure_note ? `<div class="ld-meta" style="color:#fca5a5; margin-top:4px;"><strong>Fallout:</strong> ${escHtml(a.exposure_note)}</div>` : ''}
            ${chainHtml ? `<div style="margin-top:8px; line-height:1.8;">${chainHtml}</div>` : ''}
            ${(a.steps && a.steps.length) ? `<div style="margin-top:6px; border-top:1px solid rgba(255,255,255,0.06); padding-top:6px;">${a.steps.slice(-4).map(s => `<div class="ld-meta" style="color:var(--ink-body); margin-top:3px;"><strong>Yr ${s.year}:</strong> ${escHtml(s.message)}</div>`).join('')}</div>` : ''}
          </div>`;
        }).join('') : '<div class="ld-meta">No dynamic GOAP plan graphs spun yet. Tick a few years to watch characters scheme and adapt!</div>';
      } else if (legendsSubFilter === 'schemes') {
        const list = data.schemes || [];
        ldBody.innerHTML = list.length ? list.map(sc => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(sc.kind)}: ${escHtml(sc.leader_name)} → ${escHtml(sc.target_name)} <span class="ld-badge ${sc.status==='Foiled'?'triumphant':(sc.status==='Succeeded'?'tragic':'epic')}">${escHtml(sc.status)}</span></div>
            <div class="ld-meta">Motive: ${escHtml(sc.motive)} · Years ${sc.start_year}–${sc.end_year || 'ongoing'} · Progress ${Math.round(sc.progress||0)}%</div>
            ${(sc.co_names && sc.co_names.length) ? `<div class="ld-meta"><strong>Co-conspirators:</strong> ${escHtml(sc.co_names.join(', '))}</div>` : ''}
            ${sc.outcome ? `<div class="ld-prose" style="margin:4px 0 0;">${escHtml(sc.outcome)}</div>` : ''}
          </div>`).join('') : '<div class="ld-meta">No conspiracies plotted yet.</div>';
      } else if (legendsSubFilter === 'secrets') {
        const secs = data.secrets || [];
        const hooks = data.hooks || [];
        ldBody.innerHTML = `<div class="ld-section-lbl">Secrets</div>` + (secs.length ? secs.map(s => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(s.subject_name)} <span class="ld-badge ${s.exposed?'tragic':'epic'}">${s.exposed ? 'Exposed Yr ' + s.exposed_year : 'Hidden'}</span><span class="ld-badge">${escHtml(s.kind)}</span></div>
            <div class="ld-prose" style="margin:4px 0 0;">${escHtml(s.summary)}</div>
          </div>`).join('') : '<div class="ld-meta">No secrets recorded yet.</div>') +
          `<div class="ld-section-lbl">Blackmail Hooks</div>` + (hooks.length ? hooks.map(h => `
          <div class="ld-card"><div class="ld-meta" style="color:var(--ink-body);"><strong>${escHtml(h.holder_name)}</strong> held leverage over <strong>${escHtml(h.target_name)}</strong> (Year ${h.year}) — ${escHtml(h.outcome || 'Active')}</div></div>`).join('') : '<div class="ld-meta">No hooks used yet.</div>');
      } else if (legendsSubFilter === 'rumors') {
        const rums = data.rumors || [];
        ldBody.innerHTML = rums.length ? rums.map(r => `
          <div class="ld-card">
            <div class="ld-title">${escHtml(r.target_name)} <span class="ld-badge ${r.is_true?'epic':'tragic'}">${r.is_true ? 'True Leak' : 'Fabricated Slander'}</span></div>
            <div class="ld-prose" style="margin:4px 0;">${escHtml(r.text)}</div>
            <div class="ld-meta">Year ${r.year} · Reached ${(r.reached_city_ids||[]).length} cities${r.outcome ? ' · ' + escHtml(r.outcome) : ''}</div>
          </div>`).join('') : '<div class="ld-meta">No rumors circulating yet.</div>';
      }

    } else if (legendsTab === 'wars') {
      renderSubFilters([]);
      const [wars, arts] = await Promise.all([
        fetch('api/wars').then(r => r.json()),
        fetch('api/artifacts').then(r => r.json())
      ]);
      const warsHtml = (wars || []).map(w => `
        <div class="ld-card">
          <div class="ld-title">${escHtml(w.name)} <span class="ld-badge ${w.active ? 'tragic' : 'epic'}">${w.active ? 'Ongoing' : 'Concluded'}</span></div>
          <div class="ld-meta">${escHtml(w.attacker_name)} vs. ${escHtml(w.defender_name)} · Casus Belli: ${escHtml(w.casus_belli)} · Years ${w.start_year}–${w.end_year || 'present'} · ${w.total_casualties} fallen</div>
          ${(w.battles || []).slice(0,3).map(b => `<div class="ld-meta" style="color:var(--ink-body); margin-top:4px;">⚔ <strong>${escHtml(b.name)}</strong> (Yr ${b.year}): ${escHtml(b.highlight || (b.winner_name + ' prevailed'))}</div>`).join('')}
          ${w.treaty_name ? `<div class="ld-meta" style="margin-top:4px; color:var(--gold-bright);"><strong>Treaty:</strong> ${escHtml(w.treaty_name)} (${escHtml(w.outcome)})</div>` : ''}
        </div>`).join('');
      const artsHtml = (arts || []).map(a => `
        <div class="ld-card">
          <div class="ld-title">${escHtml(a.name)} <span class="ld-badge">${escHtml(a.kind || 'Relic')}</span>${a.curse_level > 0 ? '<span class="ld-badge tragic">Cursed</span>' : ''}</div>
          <div class="ld-meta">Crafted in Year ${a.year_created} by ${escHtml(a.creator_name || 'Unknown')} (${escHtml(a.material || '')})</div>
          ${a.engraving_text ? `<div class="ld-prose" style="margin:4px 0; font-size:0.86rem;"><em>Engraving:</em> ${escHtml(a.engraving_text)}</div>` : ''}
          ${(a.owner_history && a.owner_history.length) ? `<div class="ld-meta" style="margin-top:4px;"><strong>Provenance:</strong> ${a.owner_history.map(o => `${escHtml(o.owner_name)} (${escHtml(o.how)}, Yr ${o.year})`).join(' → ')}</div>` : ''}
        </div>`).join('');
      ldBody.innerHTML = `<div class="ld-section-lbl">Named Wars</div>${warsHtml || '<div class="ld-meta">No major wars recorded yet.</div>'}
        <div class="ld-section-lbl">Legendary Heirlooms &amp; Masterworks</div>${artsHtml || '<div class="ld-meta">No masterworks forged yet.</div>'}`;

    } else if (legendsTab === 'ages') {
      renderSubFilters([]);
      const [eras, mag] = await Promise.all([
        fetch('api/eras').then(r => r.json()),
        fetch('api/magic').then(r => r.json())
      ]);
      const erasHtml = (eras || []).map(e => `
        <div class="ld-card">
          <div class="ld-title">${escHtml(e.name)} <span class="ld-badge epic">Years ${e.start_year}–${e.end_year}</span></div>
          <div class="ld-prose" style="margin:4px 0 0;">${escHtml(e.summary)} <span class="ld-meta">(${e.event_count} events)</span></div>
        </div>`).join('');
      const wondersHtml = (mag.wonders || []).map(w => `
        <div class="ld-card"><div class="ld-title">★ ${escHtml(w.name)}</div><div class="ld-meta">${escHtml(w.city_name)} · ${escHtml(w.style_name)} (Year ${w.built_year})</div><div class="ld-prose" style="margin:4px 0 0;">${escHtml(w.description)}</div></div>`).join('');
      const leaguesHtml = (mag.trade_leagues || []).map(l => `
        <div class="ld-card"><div class="ld-title">${escHtml(l.name)}</div><div class="ld-meta">Members: ${escHtml((l.member_names||[]).join(', '))} · Specialty: ${escHtml(l.specialty)}</div></div>`).join('');
      const ordersHtml = (mag.arcane_orders || []).map(o => `
        <div class="ld-card"><div class="ld-title">${escHtml(o.name)} <span class="ld-badge magic">${escHtml(o.school)}</span></div><div class="ld-meta">Founded Year ${o.founded_year} · Ley ${(o.ley_strength||0).toFixed(2)}</div></div>`).join('');
      const beastsHtml = (mag.mythic_beasts || []).map(b => `
        <div class="ld-card"><div class="ld-title">🐉 ${escHtml(b.name)} (${escHtml(b.kind)}) <span class="ld-badge ${b.active ? 'tragic' : 'triumphant'}">${b.active ? 'Raging' : 'Slain'}</span></div><div class="ld-meta">Awakened Year ${b.awakened_year} · ${b.victims} victims${b.slayer_name ? ' · Slain by ' + escHtml(b.slayer_name) + ' (Year ' + b.slain_year + ')' : ''}</div></div>`).join('');
      ldBody.innerHTML = `<div class="ld-section-lbl">World Ages (Magic: ${escHtml(mag.magic_level || 'Subtle')})</div>${erasHtml}
        <div class="ld-section-lbl">Wonders of the World</div>${wondersHtml || '<div class="ld-meta">No wonders completed yet.</div>'}
        <div class="ld-section-lbl">Merchant Trade Leagues</div>${leaguesHtml || '<div class="ld-meta">No trade leagues chartered yet.</div>'}
        <div class="ld-section-lbl">Arcane Orders</div>${ordersHtml || '<div class="ld-meta">No arcane orders founded.</div>'}
        <div class="ld-section-lbl">Mythic Calamities</div>${beastsHtml || '<div class="ld-meta">No mythic beasts awakened.</div>'}`;

    } else if (legendsTab === 'packs') {
      renderSubFilters([]);
      const data = await fetch('api/packs').then(r => r.json());
      const packs = data.packs || [];
      const issues = data.lint_issues || [];
      const keys = data.phrase_keys || [];
      const recent = (data.recent_storylets || []).slice().reverse();
      const packsHtml = packs.map(pk => `
        <div class="ld-card">
          <div class="ld-card-head">
            <div>
              <div class="ld-title">${escHtml(pk.name)} <span class="ld-badge">${escHtml(pk.id)} v${escHtml(pk.version||'1.0')}</span>${pk.embedded ? '<span class="ld-badge epic">Built-In</span>' : '<span class="ld-badge triumphant">Drop-In</span>'}</div>
              <div class="ld-meta">${escHtml(pk.description || '')}</div>
              <div class="ld-meta" style="margin-top:4px;">Phrases: ${pk.phrase_keys} · Storylets: ${pk.storylet_count} · Goals: ${pk.goal_count||0} · Actions: ${pk.action_count||0} · Ruins: ${pk.ruin_count} · Plagues: ${pk.plague_count} · Ballads: ${pk.ballad_count}${pk.magic_min ? ' · Magic ≥ ' + escHtml(pk.magic_min) : ''}</div>
              ${(pk.error_count > 0 || pk.warning_count > 0) ? `<div class="ld-meta" style="color:#fca5a5;">Lint: ${pk.error_count} errors, ${pk.warning_count} warnings</div>` : ''}
            </div>
            <button class="ld-fly ${pk.enabled ? '' : 'subtle'}" onclick="toggleContentPack('${escHtml(pk.id)}', ${!pk.enabled})">${pk.enabled ? 'Enabled ✓' : 'Disabled'}</button>
          </div>
        </div>`).join('');
      const keyOpts = keys.map(k => `<option value="${escHtml(k)}">${escHtml(k)}</option>`).join('');
      const lintHtml = issues.length ? `<div class="ld-section-lbl">Pack Linter Issues (${issues.length})</div>` + issues.map(li => `
        <div class="ld-card" style="padding:8px 10px;"><span class="ld-badge ${li.severity==='error'?'tragic':'epic'}">${escHtml(li.severity)}</span> <strong>${escHtml(li.pack_id)}</strong> (${escHtml(li.file)}): ${escHtml(li.message)}</div>`).join('') : '';
      const recentHtml = recent.length ? recent.slice(0, 12).map(ev => `
        <div class="ld-card">
          <div class="ld-title">${escHtml(ev.title)} <span class="ld-badge">${escHtml(ev.pack_id)}</span><span class="ld-badge epic">Yr ${ev.year}</span></div>
          <div class="ld-prose">${escHtml(ev.message)}</div>
        </div>`).join('') : '<div class="ld-meta">No pack storylets have fired yet — tick history to watch them unfold!</div>';
      ldBody.innerHTML = `
        <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
          <div class="ld-section-lbl" style="margin:0;">Installed Content &amp; Event Packs (${packs.length})</div>
          <button class="ld-fly" onclick="reloadContentPacks()">↻ Reload Packs from Disk</button>
        </div>
        ${packsHtml}
        ${lintHtml}
        <div class="ld-section-lbl">Live Phrase &amp; Grammar Tester</div>
        <div class="ld-card">
          <div style="display:flex; gap:6px; align-items:center;">
            <select id="pack-phrase-select" class="styled-select" style="flex:1; font-size:0.78rem; padding:5px 8px;">${keyOpts}</select>
            <button class="ld-fly" onclick="previewPackPhrase()">Roll 3</button>
          </div>
          <div id="pack-phrase-out" class="ld-meta" style="margin-top:8px; color:var(--ink-body);">Pick a phrase key and click Roll 3 to preview live grammar expansions.</div>
        </div>
        <div class="ld-section-lbl">Recent Pack Storylets (${recent.length})</div>
        ${recentHtml}`;
    }
  } catch (err) {
    ldBody.innerHTML = `<div class="ld-card">Error loading atlas: ${escHtml(err.message)}</div>`;
  }
}
window.loadLegendsTab = loadLegendsTab;

function plotStoryTrailById(id) {
  const s = storyCacheById[id];
  if (s) plotStoryTrail(s);
}
window.plotStoryTrailById = plotStoryTrailById;

async function toggleContentPack(id, enabled) {
  await fetch(`api/packs/toggle?id=${encodeURIComponent(id)}&enabled=${enabled}`);
  loadLegendsTab();
  refreshHUD();
}
window.toggleContentPack = toggleContentPack;

async function reloadContentPacks() {
  await fetch('api/packs/reload');
  loadLegendsTab();
  refreshHUD();
}
window.reloadContentPacks = reloadContentPacks;

async function previewPackPhrase() {
  const sel = document.getElementById('pack-phrase-select');
  const out = document.getElementById('pack-phrase-out');
  if (!sel || !out) return;
  const data = await fetch(`api/packs/preview?key=${encodeURIComponent(sel.value)}`).then(r => r.json());
  out.innerHTML = (data.samples || []).map(s => `<div class="ld-prose" style="margin:4px 0; font-size:0.86rem;">• ${escHtml(s)}</div>`).join('') || 'No matching entries.';
}
window.previewPackPhrase = previewPackPhrase;
