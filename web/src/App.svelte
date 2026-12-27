<script lang="ts">
  import { onMount } from 'svelte';
  import AddTorrentModal from './components/AddTorrentModal.svelte';
  import SettingsModal from './components/SettingsModal.svelte';
  import TopBar from './components/TopBar.svelte';
  import TorrentInspector from './components/TorrentInspector.svelte';
  import VpnDrawer from './components/VpnDrawer.svelte';
  import { fetchSystemStats, fetchVpnStatus } from './lib/api';
  import { formatBytes, formatEta, formatSpeed, formatStatus } from './lib/format';
  import {
    fetchSessionInfo,
    fetchSessionStats,
    fetchTorrentDetail,
    fetchTorrents,
    queueMove,
    removeTorrents,
    setAltSpeed,
    setQueuePosition,
    torrentAction
  } from './lib/rpc';
  import type { DiskStats, SessionInfo, SessionStats, Torrent, VpnStatus } from './lib/types';

  type FilterKind = 'all' | 'downloading' | 'seeding' | 'paused' | 'active' | 'error';

  let torrents = $state<Torrent[]>([]);
  let stats = $state<SessionStats | null>(null);
  let sessionInfo = $state<SessionInfo | null>(null);
  let vpn = $state<VpnStatus | null>(null);
  let disk = $state<DiskStats | null>(null);
  let altSpeed = $state(false);
  let defaultDir = $state('/tmp/mountd/disk1_part1/Download');

  let filter = $state<FilterKind>('all');
  let search = $state('');
  let sortBy = $state<'queuePosition' | 'addedDate' | 'name' | 'percentDone' | 'rateDownload' | 'totalSize'>('queuePosition');

  let selectedIds = $state<Set<number>>(new Set());
  let inspectedId = $state<number | null>(null);
  let inspectedTorrent = $state<Torrent | null>(null);

  let draggedTorrent = $state<Torrent | null>(null);
  let dragOverId = $state<number | null>(null);

  let showVpnDrawer = $state(false);
  let vpnRefreshing = $state(false);
  let showAddModal = $state(false);
  let showSettingsModal = $state(false);
  let removePromptIds = $state<number[] | null>(null);
  let rpcError = $state('');

  async function refreshTorrents() {
    try {
      const [list, sStats] = await Promise.all([fetchTorrents(), fetchSessionStats()]);
      torrents = list;
      stats = sStats;
      rpcError = '';

      // Enforce auto-pause after full download when seedRatioLimited && seedRatioLimit <= 0
      if (sessionInfo?.seedRatioLimited && sessionInfo.seedRatioLimit <= 0) {
        const toPause = list
          .filter((t) => t.status === 5 || t.status === 6 || (t.percentDone >= 1 && t.status !== 0))
          .map((t) => t.id);
        if (toPause.length > 0) {
          await torrentAction('torrent-stop', toPause);
          const refreshed = await fetchTorrents();
          torrents = refreshed;
        }
      }

      if (inspectedId !== null) {
        const detail = await fetchTorrentDetail(inspectedId);
        inspectedTorrent = detail;
        if (!detail) inspectedId = null;
      }
    } catch (err) {
      rpcError = err instanceof Error ? err.message : 'RPC connection failed';
    }
  }

  async function refreshRouterInfo(forceVpn = false) {
    if (forceVpn) vpnRefreshing = true;
    try {
      const [v, d] = await Promise.all([fetchVpnStatus(forceVpn), fetchSystemStats()]);
      vpn = v;
      disk = d;
    } finally {
      vpnRefreshing = false;
    }
  }

  onMount(() => {
    fetchSessionInfo().then((info) => {
      sessionInfo = info;
      altSpeed = info['alt-speed-enabled'];
      if (info['download-dir']) defaultDir = info['download-dir'];
    }).catch(() => {});

    refreshTorrents();
    refreshRouterInfo();

    const t1 = setInterval(refreshTorrents, 2500);
    const t2 = setInterval(() => refreshRouterInfo(false), 30000);
    return () => {
      clearInterval(t1);
      clearInterval(t2);
    };
  });

  const filteredTorrents = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return torrents
      .filter((t) => {
        if (q && !t.name.toLowerCase().includes(q)) return false;
        switch (filter) {
          case 'downloading': return t.status === 4 || t.status === 3;
          case 'seeding': return t.status === 6 || t.status === 5;
          case 'paused': return t.status === 0;
          case 'active': return t.rateDownload > 0 || t.rateUpload > 0;
          case 'error': return t.error > 0;
          default: return true;
        }
      })
      .sort((a, b) => {
        if (sortBy === 'queuePosition') return a.queuePosition - b.queuePosition;
        if (sortBy === 'name') return a.name.localeCompare(b.name);
        return b[sortBy] - a[sortBy];
      });
  });

  function toggleSelect(id: number, e: Event) {
    e.stopPropagation();
    const next = new Set(selectedIds);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    selectedIds = next;
  }

  function selectAllVisible() {
    if (selectedIds.size === filteredTorrents.length && filteredTorrents.length > 0) {
      selectedIds = new Set();
    } else {
      selectedIds = new Set(filteredTorrents.map((t) => t.id));
    }
  }

  async function inspect(id: number) {
    inspectedId = inspectedId === id ? null : id;
    if (inspectedId !== null) {
      inspectedTorrent = await fetchTorrentDetail(inspectedId);
    } else {
      inspectedTorrent = null;
    }
  }

  async function runBulk(action: 'torrent-start' | 'torrent-stop' | 'torrent-verify' | 'torrent-reannounce') {
    const ids = [...selectedIds];
    if (ids.length === 0) return;
    await torrentAction(action, ids);
    await refreshTorrents();
  }

  async function handleDragStart(t: Torrent, e: DragEvent) {
    draggedTorrent = t;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', String(t.id));
    }
  }

  function handleDragOver(t: Torrent, e: DragEvent) {
    e.preventDefault();
    if (draggedTorrent && draggedTorrent.id !== t.id) {
      dragOverId = t.id;
    }
  }

  async function handleDrop(target: Torrent, e: DragEvent) {
    e.preventDefault();
    const src = draggedTorrent;
    draggedTorrent = null;
    dragOverId = null;
    if (!src || src.id === target.id) return;
    await setQueuePosition(src.id, target.queuePosition);
    await refreshTorrents();
  }

  function handleDragEnd() {
    draggedTorrent = null;
    dragOverId = null;
  }

  async function moveQueueStep(id: number, dir: 'queue-move-up' | 'queue-move-down', e: Event) {
    e.stopPropagation();
    await queueMove(dir, [id]);
    await refreshTorrents();
  }

  async function confirmRemove(deleteData: boolean) {
    if (!removePromptIds) return;
    await removeTorrents(removePromptIds, deleteData);
    selectedIds = new Set();
    if (inspectedId !== null && removePromptIds.includes(inspectedId)) {
      inspectedId = null;
      inspectedTorrent = null;
    }
    removePromptIds = null;
    await refreshTorrents();
  }

  async function handleToggleAltSpeed() {
    await setAltSpeed(!altSpeed);
    altSpeed = !altSpeed;
  }
</script>

<div class="layout">
  <TopBar
    {vpn}
    {disk}
    {stats}
    {altSpeed}
    onOpenVpn={() => (showVpnDrawer = true)}
    onToggleAltSpeed={handleToggleAltSpeed}
    onOpenSettings={() => (showSettingsModal = true)}
    onOpenAdd={() => (showAddModal = true)}
  />

  {#if vpn && vpn.verdict === 'LEAK_RISK'}
    <div class="leak-banner">
      <strong>VPN LEAK RISK:</strong> {vpn.reasons.join(' · ')}
      <button onclick={() => (showVpnDrawer = true)}>Inspect Routing</button>
    </div>
  {/if}

  {#if rpcError}
    <div class="leak-banner">Transmission RPC error: {rpcError}</div>
  {/if}

  <div class="toolbar">
    <div class="filters">
      {#each [
        ['all', `All (${torrents.length})`],
        ['downloading', 'Downloading'],
        ['seeding', 'Seeding'],
        ['active', 'Active'],
        ['paused', 'Paused'],
        ['error', 'Error']
      ] as [key, label]}
        <button
          class:active={filter === key}
          onclick={() => (filter = key as FilterKind)}
        >
          {label}
        </button>
      {/each}
    </div>

    <div class="controls">
      <input type="search" placeholder="Filter torrents..." bind:value={search} />
      <select bind:value={sortBy}>
        <option value="queuePosition">Sort: Queue (#)</option>
        <option value="addedDate">Sort: Added</option>
        <option value="name">Sort: Name</option>
        <option value="percentDone">Sort: Progress</option>
        <option value="rateDownload">Sort: Down Speed</option>
        <option value="totalSize">Sort: Size</option>
      </select>

      {#if selectedIds.size > 0}
        <div class="bulk">
          <button onclick={() => runBulk('torrent-start')}>Start ({selectedIds.size})</button>
          <button onclick={() => runBulk('torrent-stop')}>Pause</button>
          <button onclick={() => runBulk('torrent-verify')}>Verify</button>
          <button class="danger" onclick={() => (removePromptIds = [...selectedIds])}>Remove</button>
        </div>
      {/if}
    </div>
  </div>

  <main class="list-wrap">
    {#if filteredTorrents.length === 0}
      <div class="empty">No torrents match this view.</div>
    {:else}
      <table>
        <thead>
          <tr>
            <th class="chk">
              <input
                type="checkbox"
                checked={selectedIds.size === filteredTorrents.length && filteredTorrents.length > 0}
                onchange={selectAllVisible}
              />
            </th>
            <th title="Drag rows to reorder download queue">#</th>
            <th>Name</th>
            <th>Status</th>
            <th>Progress</th>
            <th>Size</th>
            <th>Down</th>
            <th>Up</th>
            <th>ETA</th>
            <th>Peers</th>
            <th>Ratio</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {#each filteredTorrents as t (t.id)}
            {@const st = formatStatus(t.status)}
            {@const pct = (t.percentDone * 100).toFixed(1)}
            <tr
              draggable="true"
              class:selected={inspectedId === t.id}
              class:drag-over={dragOverId === t.id}
              ondragstart={(e) => handleDragStart(t, e)}
              ondragover={(e) => handleDragOver(t, e)}
              ondrop={(e) => handleDrop(t, e)}
              ondragend={handleDragEnd}
              onclick={() => inspect(t.id)}
            >
              <td class="chk" onclick={(e) => e.stopPropagation()}>
                <input
                  type="checkbox"
                  checked={selectedIds.has(t.id)}
                  onchange={(e) => toggleSelect(t.id, e)}
                />
              </td>
              <td class="queue-cell mono" onclick={(e) => e.stopPropagation()}>
                <div class="queue-inner">
                  <span class="drag-handle" title="Drag to reorder queue">⋮⋮</span>
                  <span class="q-num">{t.queuePosition + 1}</span>
                  <span class="q-btns">
                    <button class="q-btn" onclick={(e) => moveQueueStep(t.id, 'queue-move-up', e)} title="Move up in queue">↑</button>
                    <button class="q-btn" onclick={(e) => moveQueueStep(t.id, 'queue-move-down', e)} title="Move down in queue">↓</button>
                  </span>
                </div>
              </td>
              <td class="name-cell">
                <div class="t-name">{t.name}</div>
                {#if t.errorString}
                  <div class="t-err">{t.errorString}</div>
                {/if}
              </td>
              <td><span class="badge {st.tone}">{st.label}</span></td>
              <td class="prog-cell">
                <div class="prog-inner">
                  <div class="bar"><div class="fill" style="width: {pct}%"></div></div>
                  <span class="mono pct-text">{pct}%</span>
                </div>
              </td>
              <td class="mono">{formatBytes(t.totalSize)}</td>
              <td class="mono dl">{formatSpeed(t.rateDownload)}</td>
              <td class="mono ul">{formatSpeed(t.rateUpload)}</td>
              <td class="mono">{t.percentDone >= 1 ? 'Done' : formatEta(t.eta)}</td>
              <td class="mono">{t.peersConnected}</td>
              <td class="mono">{t.uploadRatio >= 0 ? t.uploadRatio.toFixed(2) : '—'}</td>
              <td class="row-actions" onclick={(e) => e.stopPropagation()}>
                <div class="actions-inner">
                  {#if t.status === 0}
                    <button onclick={() => torrentAction('torrent-start', [t.id]).then(refreshTorrents)} title="Start">▶</button>
                  {:else}
                    <button onclick={() => torrentAction('torrent-stop', [t.id]).then(refreshTorrents)} title="Pause">⏸</button>
                  {/if}
                  <button class="danger" onclick={() => (removePromptIds = [t.id])} title="Remove">✕</button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </main>

  {#if inspectedTorrent}
    <TorrentInspector
      torrent={inspectedTorrent}
      onClose={() => {
        inspectedId = null;
        inspectedTorrent = null;
      }}
      onUpdated={refreshTorrents}
    />
  {/if}
</div>

{#if showVpnDrawer}
  <VpnDrawer
    {vpn}
    refreshing={vpnRefreshing}
    onRefresh={() => refreshRouterInfo(true)}
    onClose={() => (showVpnDrawer = false)}
  />
{/if}

{#if showSettingsModal}
  <SettingsModal
    onClose={() => (showSettingsModal = false)}
    onSaved={(info) => {
      sessionInfo = info;
      altSpeed = info['alt-speed-enabled'];
      if (info['download-dir']) defaultDir = info['download-dir'];
      refreshTorrents();
    }}
  />
{/if}

{#if showAddModal}
  <AddTorrentModal
    {defaultDir}
    onClose={() => (showAddModal = false)}
    onAdded={refreshTorrents}
  />
{/if}

{#if removePromptIds}
  <!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
  <div class="backdrop" onclick={() => (removePromptIds = null)}>
    <div class="confirm-box" onclick={(e) => e.stopPropagation()}>
      <h3>Remove {removePromptIds.length} torrent(s)?</h3>
      <p class="muted">Choose whether to keep downloaded files on the external drive or delete them.</p>
      <div class="confirm-actions">
        <button onclick={() => (removePromptIds = null)}>Cancel</button>
        <button onclick={() => confirmRemove(false)}>Remove (Keep Files)</button>
        <button class="danger" onclick={() => confirmRemove(true)}>Remove + Delete Data</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .layout {
    min-height: 100vh;
    display: flex;
    flex-direction: column;
  }

  .leak-banner {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 16px;
    background: rgba(239, 68, 68, 0.18);
    border-bottom: 1px solid rgba(239, 68, 68, 0.45);
    color: #fca5a5;
  }

  .toolbar {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    padding: 10px 16px;
    border-bottom: 1px solid var(--border);
    background: var(--bg);
  }

  .filters, .controls, .bulk {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .filters button.active {
    background: var(--accent);
    border-color: var(--accent);
    color: #fff;
  }

  .list-wrap {
    flex: 1;
    overflow-x: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
  }

  th, td {
    text-align: left;
    padding: 10px 12px;
    border-bottom: 1px solid var(--border);
    white-space: nowrap;
    vertical-align: middle;
  }

  th {
    font-size: 12px;
    color: var(--muted);
    background: var(--surface);
    position: sticky;
    top: 0;
    z-index: 2;
  }

  tbody tr {
    cursor: pointer;
  }

  tbody tr:hover {
    background: var(--surface);
  }

  tbody tr.selected {
    background: rgba(59, 130, 246, 0.12);
  }

  tbody tr.drag-over td {
    border-top: 2px solid var(--accent);
  }

  .chk {
    width: 36px;
    text-align: center;
  }

  .queue-cell {
    width: 96px;
    color: var(--muted);
  }

  .queue-inner {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .q-num {
    min-width: 16px;
    text-align: right;
  }

  .drag-handle {
    cursor: grab;
    user-select: none;
    color: var(--muted);
    font-weight: 700;
  }

  .q-btns {
    display: inline-flex;
    gap: 2px;
  }

  .q-btn {
    padding: 2px 5px;
    font-size: 11px;
    line-height: 1;
  }

  .name-cell {
    width: 100%;
    min-width: 240px;
    max-width: 520px;
    white-space: normal;
  }

  .t-name {
    font-weight: 500;
    word-break: break-word;
    line-height: 1.35;
  }

  .t-err {
    font-size: 11.5px;
    color: #f87171;
    margin-top: 2px;
  }

  .prog-cell {
    width: 150px;
    min-width: 150px;
  }

  .prog-inner {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .pct-text {
    min-width: 44px;
    text-align: right;
  }

  .bar {
    flex: 1;
    height: 6px;
    background: var(--surface-2);
    border-radius: 999px;
    overflow: hidden;
  }

  .fill {
    height: 100%;
    background: var(--accent);
  }

  .dl { color: #60a5fa; }
  .ul { color: #4ade80; }

  .row-actions {
    width: 72px;
    text-align: right;
  }

  .actions-inner {
    display: inline-flex;
    align-items: center;
    justify-content: flex-end;
    gap: 4px;
  }

  .empty {
    padding: 40px;
    text-align: center;
    color: var(--muted);
  }

  .backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.6);
    display: grid;
    place-items: center;
    z-index: 70;
    padding: 16px;
  }

  .confirm-box {
    width: min(440px, 100%);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 16px;
  }

  .confirm-box h3 { margin: 0 0 8px 0; }
  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 14px;
  }
</style>
