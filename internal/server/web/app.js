(() => {
  const PRESETS = [
    {
      label: 'SAM + Suspected Cholera',
      query: 'Rehydration protocol for a severely malnourished child with suspected cholera'
    },
    {
      label: '1st-Trimester Severe Malaria',
      query: 'Treatment and monitoring for severe malaria in first-trimester pregnancy'
    },
    {
      label: 'Pregnant HIV/TB Co-Infection',
      query: 'Dolutegravir dosing adjustment for pregnant patient starting rifampicin TB therapy'
    }
  ];

  const state = {
    query: PRESETS[0].query,
    mode: 'graph',
    summarize: false,
    devTab: 'cli',
    aboutOpen: false,
    lastResponse: null,
    aboutInfo: null
  };

  const el = (id) => document.getElementById(id);

  function esc(str) {
    return String(str ?? '')
      .replaceAll('&', '&amp;')
      .replaceAll('<', '&lt;')
      .replaceAll('>', '&gt;')
      .replaceAll('"', '&quot;');
  }

  function toggleAbout(open) {
    state.aboutOpen = open;
    el('aboutBackdrop').classList.toggle('hidden', !open);
    el('aboutDrawer').classList.toggle('hidden', !open);
    if (open) loadAbout();
  }

  function renderChips() {
    const wrap = el('scenarioChips');
    wrap.innerHTML = '';
    PRESETS.forEach((p) => {
      const active = state.query.trim().toLowerCase() === p.query.toLowerCase();
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.textContent = p.label;
      btn.className = active
        ? 'px-2.5 py-1 rounded-full text-xs font-medium bg-brand text-white cursor-pointer'
        : 'px-2.5 py-1 rounded-full text-xs font-medium bg-subtle text-ink border border-line hover-brand cursor-pointer';
      btn.addEventListener('click', () => {
        state.query = p.query;
        el('queryInput').value = p.query;
        runSearch();
      });
      wrap.appendChild(btn);
    });
  }

  async function loadAbout() {
    try {
      const resp = await fetch('/api/about');
      if (!resp.ok) return;
      const info = await resp.json();
      state.aboutInfo = info;

      el('aboutStorage').textContent = info.storage || 'SQLite + vec0 + FTS5';
      el('aboutCorpus').textContent = `${info.document_count} docs · ${info.chunk_count} chunks · ${info.entity_count} entities`;
      el('aboutNamespace').textContent = `namespace: ${info.namespace}`;
      el('aboutDbPath').textContent = `DB: ${info.database_path}`;

      const ol = el('aboutOllama');
      if (info.ollama && info.ollama.reachable) {
        ol.textContent = `Online (${info.chat_model})`;
        ol.className = 'font-mono font-semibold mt-0.5 text-ok';
      } else {
        ol.textContent = 'Not detected (excerpts mode)';
        ol.className = 'font-mono font-semibold mt-0.5 text-muted';
      }

      const mList = el('manualsList');
      if (Array.isArray(info.manuals) && info.manuals.length > 0) {
        mList.innerHTML = info.manuals.map((m) => `
          <li class="flex items-center justify-between gap-2">
            <span class="truncate">${esc(m.name)}</span>
            <span class="text-muted shrink-0 font-mono">${m.document_count} docs</span>
          </li>
        `).join('');
      } else {
        mList.innerHTML = '<li class="text-muted">No manuals indexed yet.</li>';
      }
    } catch (_) {
      // Ignore probe error
    }
  }

  async function runSearch() {
    const q = el('queryInput').value.trim();
    if (!q) return;
    state.query = q;
    renderChips();

    el('errorBanner').classList.add('hidden');
    el('protocolHeading').textContent = 'Searching local guidelines...';

    try {
      const resp = await fetch('/api/search', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          query: q,
          mode: state.mode,
          max_hops: 2,
          top_k: 3,
          summarize: state.summarize
        })
      });
      if (!resp.ok) {
        const msg = await resp.text();
        throw new Error(msg || `HTTP ${resp.status}`);
      }
      const data = await resp.json();
      state.lastResponse = data;
      renderResults(data);
    } catch (err) {
      el('errorBanner').textContent = `Search error: ${err.message}`;
      el('errorBanner').classList.remove('hidden');
      el('protocolHeading').textContent = 'Search failed';
    }
  }

  function renderResults(data) {
    const passages = data.passages || [];
    const uniqueManuals = [...new Set(passages.map((p) => p.manual).filter(Boolean))];

    // Telemetry inside About drawer
    el('aboutLatency').textContent = `${data.duration_ms.toFixed(1)} ms (0 LLM)`;

    if (passages.length === 0) {
      el('cautionBox').classList.add('hidden');
      el('quickFactsGrid').classList.add('hidden');
      el('ollamaSummaryBox').classList.add('hidden');
      el('protocolHeading').textContent = 'No matching guidelines found';
      el('protocolSubtitle').textContent = 'Try broader clinical terms or ingest additional MSF manuals.';
      el('manualBadge').textContent = '0 Matches';
      el('primaryPassages').innerHTML = '<p class="text-sm text-muted">No passages matched this query in the local SQLite database.</p>';
      el('sourceCards').innerHTML = '<p class="text-xs text-muted">No referenced sections.</p>';
      renderDrawerDetails(data);
      return;
    }

    const top = passages[0];
    const meta = top.metadata || {};

    // Caution banner if any retrieved passage carries protocol override metadata
    const cautionPassage = passages.find((p) => p.metadata && p.metadata.caution_title);
    if (cautionPassage) {
      el('cautionBox').classList.remove('hidden');
      el('cautionTitle').textContent = cautionPassage.metadata.caution_title;
      el('cautionTag').textContent = cautionPassage.metadata.caution_tag || cautionPassage.manual;
      el('cautionText').textContent = cautionPassage.content;
    } else {
      el('cautionBox').classList.add('hidden');
    }

    // Protocol header
    el('protocolHeading').textContent = top.title || data.query;
    el('protocolSubtitle').textContent = uniqueManuals.length > 1
      ? `Cross-referenced across ${uniqueManuals.join(', ')}`
      : `Source manual: ${top.manual}`;
    el('manualBadge').textContent = uniqueManuals.length === 1
      ? '1 Manual'
      : `${uniqueManuals.length} Manuals Linked`;

    // Quick facts grid if metadata provides quick clinical facts
    const factPassage = passages.find((p) => p.metadata && p.metadata.quick_choice);
    if (factPassage) {
      const fm = factPassage.metadata;
      const items = [
        { label: 'Primary Choice', value: fm.quick_choice },
        { label: 'Dosing / Composition', value: fm.quick_dosing },
        { label: 'Monitoring Focus', value: fm.quick_watch }
      ].filter((x) => x.value);
      el('quickFactsGrid').classList.remove('hidden');
      el('quickFactsGrid').innerHTML = items.map((f) => `
        <div class="bg-subtle border border-soft rounded-lg p-3">
          <div class="text-xs text-muted">${esc(f.label)}</div>
          <div class="text-xs font-semibold mt-0.5 text-ink">${esc(f.value)}</div>
        </div>
      `).join('');
    } else {
      el('quickFactsGrid').classList.add('hidden');
    }

    // Local Ollama summary (optional)
    if (data.summary) {
      el('ollamaSummaryBox').classList.remove('hidden');
      el('ollamaSummaryModel').textContent = data.summary_model || 'ollama';
      el('ollamaSummaryText').textContent = data.summary;
    } else {
      el('ollamaSummaryBox').classList.add('hidden');
    }

    // Primary guidance cards (top 3 passages)
    el('primaryPassages').innerHTML = passages.slice(0, 3).map((p) => `
      <div class="bg-subtle border border-soft rounded-lg p-3.5 space-y-1.5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-xs font-semibold text-brand">${esc(p.manual)} · ${esc(p.section)}</span>
        </div>
        <p class="text-sm leading-relaxed text-ink">${esc(p.content)}</p>
      </div>
    `).join('');

    // Source excerpts sidebar
    el('sourceCards').innerHTML = passages.map((p) => `
      <div class="bg-subtle border border-soft rounded-lg p-3 space-y-1">
        <div class="text-xs font-semibold text-ink">${esc(p.manual)}</div>
        <div class="text-xs text-brand font-medium">${esc(p.section)}</div>
        <p class="text-xs text-muted leading-relaxed">${esc(p.content.length > 170 ? p.content.slice(0, 170) + '…' : p.content)}</p>
      </div>
    `).join('');

    renderDrawerDetails(data);
  }

  function renderDrawerDetails(data) {
    const isGraph = data.mode === 'graph';
    el('modeNote').textContent = isGraph
      ? 'Graph mode runs zero-LLM bipartite Personalized PageRank over up to 2 entity relationship hops.'
      : `Currently running ${data.mode} mode. Switch to graph mode to traverse linked cross-manual relationships.`;

    const gc = data.graph_context;
    if (isGraph && gc && Array.isArray(gc.relationships) && gc.relationships.length > 0) {
      el('drawerGraphStats').textContent = `${(gc.entities || []).length} entities · ${gc.relationships.length} links`;
      el('drawerEdges').innerHTML = gc.relationships.map((r) => `
        <div class="bg-subtle border border-soft rounded-lg px-2.5 py-2 flex flex-wrap items-center justify-between gap-1">
          <span><strong>${esc(r.source)}</strong> <span class="font-mono text-brand">${esc(r.relation_type)}</span> <strong>${esc(r.target)}</strong></span>
          <span class="font-mono text-muted">score ${Number(r.score || 0).toFixed(2)}</span>
        </div>
      `).join('');
    } else if (isGraph) {
      el('drawerGraphStats').textContent = '0 linked triples';
      el('drawerEdges').innerHTML = '<div class="text-muted bg-subtle border border-soft rounded-lg p-2.5">No graph relationships triggered for this query.</div>';
    } else {
      el('drawerGraphStats').textContent = 'inactive';
      el('drawerEdges').innerHTML = '<div class="text-muted bg-subtle border border-soft rounded-lg p-2.5">Switch Search Mode to graph to inspect linked entities.</div>';
    }

    document.querySelectorAll('.devtab-btn').forEach((btn) => {
      const active = btn.dataset.devtab === state.devTab;
      btn.className = active
        ? 'devtab-btn px-2.5 py-1 rounded-md font-mono bg-brand text-white cursor-pointer'
        : 'devtab-btn px-2.5 py-1 rounded-md font-mono text-muted cursor-pointer';
    });

    const out = el('devOutput');
    if (state.devTab === 'cli') {
      const extra = isGraph ? ' --graph-context --max-hops 2' : '';
      out.textContent =
`cortex knowledge search \\
  "${data.query}" \\
  --namespace msf-field \\
  --mode ${data.mode}${extra}`;
    } else {
      out.textContent = JSON.stringify({
        mode: data.mode,
        duration_ms: Number(data.duration_ms.toFixed(2)),
        retrieval_llm_calls: data.retrieval_llm_calls,
        total_found: data.total_found,
        graph_context: data.graph_context || undefined
      }, null, 2);
    }
  }

  // Event wiring
  el('searchForm').addEventListener('submit', (e) => {
    e.preventDefault();
    runSearch();
  });
  el('openAboutBtn').addEventListener('click', () => toggleAbout(true));
  el('footerAboutBtn').addEventListener('click', () => toggleAbout(true));
  el('closeAboutBtn').addEventListener('click', () => toggleAbout(false));
  el('aboutBackdrop').addEventListener('click', () => toggleAbout(false));
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && state.aboutOpen) toggleAbout(false);
  });

  el('modeSelect').addEventListener('change', (e) => {
    state.mode = e.target.value;
    runSearch();
  });
  el('summarizeCheck').addEventListener('change', (e) => {
    state.summarize = e.target.checked;
    runSearch();
  });
  document.querySelectorAll('.devtab-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.devTab = btn.dataset.devtab;
      if (state.lastResponse) renderDrawerDetails(state.lastResponse);
    });
  });

  // Initial load
  el('queryInput').value = state.query;
  renderChips();
  loadAbout();
  runSearch();
})();
