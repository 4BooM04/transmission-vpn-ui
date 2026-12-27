<script lang="ts">
  import { fetchSessionInfo, rpcCall, updateSessionSettings } from '../lib/rpc';
  import type { SessionInfo } from '../lib/types';
  import { onMount } from 'svelte';

  interface Props {
    onClose: () => void;
    onSaved: (info: SessionInfo) => void;
  }

  let { onClose, onSaved }: Props = $props();

  let loading = $state(true);
  let saving = $state(false);
  let error = $state('');

  // Speed limits
  let speedDownEnabled = $state(false);
  let speedDown = $state(1000);
  let speedUpEnabled = $state(true);
  let speedUp = $state(0);
  let altEnabled = $state(false);
  let altDown = $state(50);
  let altUp = $state(50);

  // Queue & parallel downloads
  let dlQueueEnabled = $state(true);
  let dlQueueSize = $state(4);
  let stalledEnabled = $state(true);
  let stalledMinutes = $state(30);

  // Auto-pause / Seeding
  let autoPauseAfterDownload = $state(false);
  let zeroUploadWhileDownloading = $state(true);
  let seedRatioLimited = $state(false);
  let seedRatioLimit = $state(2.0);
  let idleSeedEnabled = $state(false);
  let idleSeedMinutes = $state(30);

  // Peers & Dir
  let peerLimitTorrent = $state(128);
  let peerLimitGlobal = $state(240);
  let downloadDir = $state('/tmp/mountd/disk1_part1/Download');
  let startAdded = $state(true);

  onMount(async () => {
    try {
      const info = await fetchSessionInfo();
      speedDownEnabled = info['speed-limit-down-enabled'];
      speedDown = info['speed-limit-down'];
      speedUpEnabled = info['speed-limit-up-enabled'];
      speedUp = info['speed-limit-up'];
      altEnabled = info['alt-speed-enabled'];
      altDown = info['alt-speed-down'];
      altUp = info['alt-speed-up'];

      dlQueueEnabled = info['download-queue-enabled'];
      dlQueueSize = info['download-queue-size'];
      stalledEnabled = info['queue-stalled-enabled'];
      stalledMinutes = info['queue-stalled-minutes'];

      seedRatioLimited = info.seedRatioLimited;
      seedRatioLimit = info.seedRatioLimit;
      autoPauseAfterDownload = info.seedRatioLimited && info.seedRatioLimit <= 0;
      zeroUploadWhileDownloading = info['speed-limit-up-enabled'] && info['speed-limit-up'] === 0;

      idleSeedEnabled = info['idle-seeding-limit-enabled'];
      idleSeedMinutes = info['idle-seeding-limit'];

      peerLimitTorrent = info['peer-limit-per-torrent'];
      peerLimitGlobal = info['peer-limit-global'];
      downloadDir = info['download-dir'];
      startAdded = info['start-added-torrents'];
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load settings';
    } finally {
      loading = false;
    }
  });

  function toggleAutoPause(checked: boolean) {
    autoPauseAfterDownload = checked;
    if (checked) {
      seedRatioLimited = true;
      seedRatioLimit = 0;
      if (zeroUploadWhileDownloading) {
        speedUpEnabled = true;
        speedUp = 0;
      }
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    saving = true;
    error = '';
    try {
      const finalRatioLimited = autoPauseAfterDownload ? true : seedRatioLimited;
      const finalRatioLimit = autoPauseAfterDownload ? 0 : Number(seedRatioLimit);
      const finalUpEnabled = autoPauseAfterDownload && zeroUploadWhileDownloading ? true : speedUpEnabled;
      const finalUp = autoPauseAfterDownload && zeroUploadWhileDownloading ? 0 : Number(speedUp);

      const payload: Partial<SessionInfo> = {
        'speed-limit-down-enabled': speedDownEnabled,
        'speed-limit-down': Number(speedDown),
        'speed-limit-up-enabled': finalUpEnabled,
        'speed-limit-up': finalUp,
        'alt-speed-enabled': altEnabled,
        'alt-speed-down': Number(altDown),
        'alt-speed-up': Number(altUp),
        'download-queue-enabled': dlQueueEnabled,
        'download-queue-size': Math.max(1, Number(dlQueueSize)),
        'queue-stalled-enabled': stalledEnabled,
        'queue-stalled-minutes': Math.max(1, Number(stalledMinutes)),
        seedRatioLimited: finalRatioLimited,
        seedRatioLimit: finalRatioLimit,
        'idle-seeding-limit-enabled': idleSeedEnabled,
        'idle-seeding-limit': Math.max(1, Number(idleSeedMinutes)),
        'peer-limit-per-torrent': Math.max(1, Number(peerLimitTorrent)),
        'peer-limit-global': Math.max(1, Number(peerLimitGlobal)),
        'download-dir': downloadDir.trim(),
        'start-added-torrents': startAdded
      };

      await updateSessionSettings(payload);
      // Also apply peer-limit to all active/existing torrents
      await rpcCall('torrent-set', {
        'peer-limit': Math.max(1, Number(peerLimitTorrent))
      }).catch(() => {});

      const updated = await fetchSessionInfo();
      onSaved(updated);
      onClose();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save settings';
    } finally {
      saving = false;
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
<div class="backdrop" onclick={onClose}>
  <form class="modal" onclick={(e) => e.stopPropagation()} onsubmit={save}>
    <div class="modal-head">
      <h3>Global Transmission Settings</h3>
      <button type="button" onclick={onClose}>✕</button>
    </div>

    {#if loading}
      <p class="muted">Loading current settings...</p>
    {:else}
      <div class="sections">
        <div class="section">
          <h4>Auto-Pause &amp; Zero Upload</h4>
          <label class="chk-row highlight">
            <input
              type="checkbox"
              checked={autoPauseAfterDownload}
              onchange={(e) => toggleAutoPause(e.currentTarget.checked)}
            />
            <div>
              <strong>Auto-pause torrents immediately after full download</strong>
              <div class="sub">Sets seed ratio limit to 0.0 and stops torrents as soon as download hits 100%.</div>
            </div>
          </label>

          {#if autoPauseAfterDownload}
            <label class="chk-row">
              <input
                type="checkbox"
                bind:checked={zeroUploadWhileDownloading}
                onchange={(e) => {
                  if (e.currentTarget.checked) {
                    speedUpEnabled = true;
                    speedUp = 0;
                  }
                }}
              />
              <span>Also block uploading while downloading (Upload limit = 0 KB/s)</span>
            </label>
          {:else}
            <div class="row-2">
              <label class="chk-row">
                <input type="checkbox" bind:checked={seedRatioLimited} />
                <span>Stop seeding at ratio</span>
              </label>
              <input type="number" step="0.1" min="0" bind:value={seedRatioLimit} disabled={!seedRatioLimited} />
            </div>
          {/if}

          <div class="row-2">
            <label class="chk-row">
              <input type="checkbox" bind:checked={idleSeedEnabled} />
              <span>Stop seeding if idle for (min)</span>
            </label>
            <input type="number" min="1" bind:value={idleSeedMinutes} disabled={!idleSeedEnabled} />
          </div>
        </div>

        <div class="section">
          <h4>Download Queue &amp; Parallel Torrents</h4>
          <div class="row-2">
            <label class="chk-row">
              <input type="checkbox" bind:checked={dlQueueEnabled} />
              <span>Max parallel downloads</span>
            </label>
            <input type="number" min="1" max="50" bind:value={dlQueueSize} disabled={!dlQueueEnabled} />
          </div>
          <div class="row-2">
            <label class="chk-row">
              <input type="checkbox" bind:checked={stalledEnabled} />
              <span>Ignore stalled torrents after (min)</span>
            </label>
            <input type="number" min="1" bind:value={stalledMinutes} disabled={!stalledEnabled} />
          </div>
          <div class="sub">Tip: Drag torrents up/down by their ⋮⋮ queue handle in the main list to reorder queue position.</div>
        </div>

        <div class="section">
          <h4>Speed Limits (KB/s)</h4>
          <div class="row-2">
            <label class="chk-row">
              <input type="checkbox" bind:checked={speedDownEnabled} />
              <span>Limit download speed (KB/s)</span>
            </label>
            <input type="number" min="0" bind:value={speedDown} disabled={!speedDownEnabled} />
          </div>
          <div class="row-2">
            <label class="chk-row">
              <input type="checkbox" bind:checked={speedUpEnabled} />
              <span>Limit upload speed (KB/s, 0 = none)</span>
            </label>
            <input type="number" min="0" bind:value={speedUp} disabled={!speedUpEnabled} />
          </div>
          <div class="row-3">
            <label class="chk-row">
              <input type="checkbox" bind:checked={altEnabled} />
              <span>🐢 Alt-Speed (Down / Up KB/s)</span>
            </label>
            <input type="number" min="0" bind:value={altDown} title="Alt Down KB/s" />
            <input type="number" min="0" bind:value={altUp} title="Alt Up KB/s" />
          </div>
        </div>

        <div class="section">
          <h4>Peer Limits &amp; Storage</h4>
          <div class="row-2">
            <span>Max peers per torrent</span>
            <input type="number" min="1" max="1000" bind:value={peerLimitTorrent} />
          </div>
          <div class="row-2">
            <span>Max global peers</span>
            <input type="number" min="1" max="2000" bind:value={peerLimitGlobal} />
          </div>
          <label class="col">
            <span>Default Download Directory</span>
            <input type="text" bind:value={downloadDir} />
          </label>
          <label class="chk-row">
            <input type="checkbox" bind:checked={startAdded} />
            <span>Start added torrents automatically</span>
          </label>
        </div>
      </div>
    {/if}

    {#if error}
      <div class="err">{error}</div>
    {/if}

    <div class="actions">
      <button type="button" onclick={onClose}>Cancel</button>
      <button type="submit" class="primary" disabled={saving || loading}>
        {saving ? 'Saving...' : 'Save Settings'}
      </button>
    </div>
  </form>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.65);
    display: grid;
    place-items: center;
    z-index: 65;
    padding: 16px;
  }

  .modal {
    width: min(560px, 100%);
    max-height: 90vh;
    overflow-y: auto;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .modal-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .modal-head h3 {
    margin: 0;
    font-size: 16px;
  }

  .sections {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .section {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .section h4 {
    margin: 0;
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  .chk-row {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    cursor: pointer;
  }

  .chk-row input[type="checkbox"] {
    margin-top: 2px;
  }

  .highlight {
    background: rgba(59, 130, 246, 0.08);
    border: 1px solid rgba(59, 130, 246, 0.28);
    padding: 8px 10px;
    border-radius: 6px;
  }

  .sub {
    font-size: 11.5px;
    color: var(--muted);
    margin-top: 2px;
  }

  .row-2 {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
  }

  .row-2 input[type="number"] {
    width: 110px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 5px 8px;
  }

  .row-3 {
    display: grid;
    grid-template-columns: 1fr 90px 90px;
    align-items: center;
    gap: 8px;
  }

  .row-3 input[type="number"] {
    width: 100%;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 5px 8px;
  }

  .col {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .col > span {
    font-size: 12px;
    color: var(--muted);
  }

  .err {
    color: #f87171;
    font-size: 12.5px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
