<script lang="ts">
  import { formatBytes } from '../lib/format';
  import { setFilePriority, setFileWanted } from '../lib/rpc';
  import type { Torrent } from '../lib/types';
  import PeersTab from './PeersTab.svelte';

  interface Props {
    torrent: Torrent;
    onClose: () => void;
    onUpdated: () => void;
  }

  let { torrent, onClose, onUpdated }: Props = $props();
  let tab = $state<'peers' | 'files' | 'trackers' | 'info'>('peers');

  async function toggleWanted(idx: number, current: boolean) {
    await setFileWanted(torrent.id, [idx], !current);
    onUpdated();
  }

  async function changePriority(idx: number, priority: -1 | 0 | 1) {
    await setFilePriority(torrent.id, [idx], priority);
    onUpdated();
  }
</script>

<section class="inspector">
  <div class="inspector-head">
    <div class="title-wrap">
      <h3>{torrent.name}</h3>
      <span class="mono muted">{torrent.hashString}</span>
    </div>
    <button onclick={onClose}>✕ Close</button>
  </div>

  <div class="tabs">
    <button class:active={tab === 'peers'} onclick={() => (tab = 'peers')}>
      Peers ({torrent.peers?.length ?? torrent.peersConnected})
    </button>
    <button class:active={tab === 'files'} onclick={() => (tab = 'files')}>
      Files ({torrent.files?.length ?? 0})
    </button>
    <button class:active={tab === 'trackers'} onclick={() => (tab = 'trackers')}>
      Trackers ({torrent.trackerStats?.length ?? 0})
    </button>
    <button class:active={tab === 'info'} onclick={() => (tab = 'info')}>
      Info
    </button>
  </div>

  <div class="tab-body">
    {#if tab === 'peers'}
      <PeersTab peers={torrent.peers ?? []} />
    {:else if tab === 'files'}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Want</th>
              <th>File</th>
              <th>Size</th>
              <th>Progress</th>
              <th>Priority</th>
            </tr>
          </thead>
          <tbody>
            {#each torrent.files ?? [] as f, i}
              {@const fs = torrent.fileStats?.[i]}
              {@const pct = f.length > 0 ? (f.bytesCompleted / f.length) * 100 : 100}
              <tr>
                <td>
                  <input
                    type="checkbox"
                    checked={fs?.wanted ?? true}
                    onchange={() => toggleWanted(i, fs?.wanted ?? true)}
                  />
                </td>
                <td class="fname">{f.name}</td>
                <td class="mono">{formatBytes(f.length)}</td>
                <td class="mono">{pct.toFixed(1)}%</td>
                <td>
                  <select
                    value={fs?.priority ?? 0}
                    onchange={(e) => changePriority(i, Number(e.currentTarget.value) as -1 | 0 | 1)}
                  >
                    <option value={-1}>Low</option>
                    <option value={0}>Normal</option>
                    <option value={1}>High</option>
                  </select>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else if tab === 'trackers'}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Tier</th>
              <th>Announce URL</th>
              <th>Status</th>
              <th>Seeders</th>
              <th>Leechers</th>
            </tr>
          </thead>
          <tbody>
            {#each torrent.trackerStats ?? [] as t}
              <tr>
                <td class="mono">{t.tier}</td>
                <td class="mono fname">{t.announce}</td>
                <td class={t.lastAnnounceSucceeded ? 'ok-text' : 'warn-text'}>
                  {t.lastAnnounceResult || (t.lastAnnounceSucceeded ? 'OK' : 'Pending')}
                </td>
                <td class="mono">{t.seederCount >= 0 ? t.seederCount : '—'}</td>
                <td class="mono">{t.leecherCount >= 0 ? t.leecherCount : '—'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <div class="info-grid">
        <div><span class="muted">Download Dir</span><span class="mono">{torrent.downloadDir}</span></div>
        <div><span class="muted">Total Size</span><span class="mono">{formatBytes(torrent.totalSize)}</span></div>
        <div><span class="muted">Downloaded</span><span class="mono">{formatBytes(torrent.downloadedEver)}</span></div>
        <div><span class="muted">Uploaded</span><span class="mono">{formatBytes(torrent.uploadedEver)}</span></div>
        <div><span class="muted">Ratio</span><span class="mono">{torrent.uploadRatio.toFixed(2)}</span></div>
        <div><span class="muted">Added</span><span class="mono">{new Date(torrent.addedDate * 1000).toLocaleString()}</span></div>
        {#if torrent.errorString}
          <div class="err-row"><span class="muted">Error</span><span>{torrent.errorString}</span></div>
        {/if}
      </div>
    {/if}
  </div>
</section>

<style>
  .inspector {
    background: var(--surface);
    border-top: 1px solid var(--border);
    padding: 12px 16px;
    max-height: 45vh;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .inspector-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
  }

  .title-wrap {
    min-width: 0;
  }

  .title-wrap h3 {
    margin: 0;
    font-size: 14px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .title-wrap span {
    font-size: 11px;
  }

  .tabs {
    display: flex;
    gap: 6px;
  }

  .tabs button.active {
    background: var(--accent);
    border-color: var(--accent);
    color: #fff;
  }

  .tab-body {
    overflow-y: auto;
    flex: 1;
  }

  .table-wrap {
    overflow-x: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
  }

  th, td {
    text-align: left;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
  }

  th {
    color: var(--muted);
  }

  .fname {
    word-break: break-all;
  }

  .ok-text { color: #4ade80; }
  .warn-text { color: #fbbf24; }

  .info-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: 8px 16px;
  }

  .info-grid > div {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    padding: 6px 0;
    border-bottom: 1px solid var(--border);
  }

  .err-row {
    color: #f87171;
  }
</style>
