<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { fetchSwitchStatus, fetchTunnels, switchTunnel } from '../lib/api';
  import { countryFlag, formatAge } from '../lib/format';
  import type { SwitchStatus, Tunnel } from '../lib/types';

  interface Props {
    onSwitched: () => void;
  }

  let { onSwitched }: Props = $props();

  let tunnels = $state<Tunnel[]>([]);
  let status = $state<SwitchStatus | null>(null);
  let pending = $state<string | null>(null);
  let error = $state('');
  let timer: ReturnType<typeof setInterval> | undefined;

  const busy = $derived(status?.state === 'running');

  async function load() {
    try {
      const r = await fetchTunnels();
      tunnels = r.tunnels;
      status = r.switch;
      error = '';
      if (r.switch.state === 'running') startPolling();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load tunnels';
    }
  }

  function startPolling() {
    if (timer) return;
    timer = setInterval(async () => {
      try {
        const s = await fetchSwitchStatus();
        status = s;
        if (s.state !== 'running') {
          stopPolling();
          await load();
          onSwitched();
        }
      } catch {
        // UI may be briefly unreachable while the switch runs; keep polling
      }
    }, 1500);
  }

  function stopPolling() {
    if (timer) clearInterval(timer);
    timer = undefined;
  }

  async function confirmSwitch() {
    if (!pending) return;
    const target = pending;
    pending = null;
    error = '';
    try {
      status = await switchTunnel(target);
      startPolling();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Switch failed';
    }
  }

  function choose(t: Tunnel) {
    if (busy || t.active || !t.enabled || !t.up) return;
    pending = pending === t.iface ? null : t.iface;
  }

  onMount(load);
  onDestroy(stopPolling);

  const pendingTunnel = $derived(tunnels.find((t) => t.iface === pending));
</script>

<div class="section">
  <h4>Torrent VPN tunnel</h4>

  {#if tunnels.length === 0}
    <div class="muted">{error || 'No WireGuard client tunnels configured.'}</div>
  {/if}

  <div class="list">
    {#each tunnels as t (t.iface)}
      <button
        type="button"
        class="row"
        class:active={t.active}
        class:chosen={pending === t.iface}
        disabled={busy || (!t.active && (!t.enabled || !t.up))}
        onclick={() => choose(t)}
      >
        <span class="flag">{countryFlag(t.endpointCountry?.iso)}</span>
        <span class="info">
          <strong>{t.label}</strong>
          <span class="meta mono">
            {t.iface}{t.endpoint ? ` · ${t.endpoint}` : ''}{t.handshakeAgeSec >= 0 && t.up ? ` · ${formatAge(t.handshakeAgeSec)}` : ''}
          </span>
        </span>
        {#if t.active}
          <span class="badge ok">In use</span>
        {:else if !t.enabled}
          <span class="badge muted">Disabled</span>
        {:else if !t.up}
          <span class="badge warn">Down</span>
        {:else}
          <span class="badge accent">Available</span>
        {/if}
      </button>
    {/each}
  </div>

  {#if pendingTunnel && !busy}
    <div class="confirm">
      <div>
        Switch torrent traffic to <strong>{pendingTunnel.label}</strong> ({pendingTunnel.iface})?
        Transmission restarts and traffic stays blocked until the new tunnel passes all checks.
        If it fails, the previous tunnel is restored.
      </div>
      <div class="confirm-actions">
        <button type="button" onclick={() => (pending = null)}>Cancel</button>
        <button type="button" class="primary" onclick={confirmSwitch}>Switch tunnel</button>
      </div>
    </div>
  {/if}

  {#if busy}
    <div class="progress">Switching to {status?.target}… torrent traffic is blocked meanwhile.</div>
  {/if}
  {#if status && status.state !== 'idle' && status.lines.length > 0}
    <pre class="log mono">{status.lines.join('\n')}</pre>
  {/if}
  {#if status?.state === 'done'}
    <div class="good">Switched to {status.target}.</div>
  {:else if status?.state === 'failed'}
    <div class="bad">Switch to {status.target} failed: {status.error}</div>
  {/if}
  {#if error && tunnels.length > 0}
    <div class="bad">{error}</div>
  {/if}
</div>

<style>
  .section {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  h4 {
    margin: 0 0 2px 0;
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  .list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    text-align: left;
    padding: 8px 10px;
    background: var(--surface);
  }

  .row.active {
    border-color: rgba(34, 197, 94, 0.5);
  }

  .row.chosen {
    border-color: var(--accent);
    background: rgba(59, 130, 246, 0.12);
  }

  .flag {
    font-size: 20px;
  }

  .info {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .meta {
    font-size: 11px;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .confirm {
    border: 1px solid var(--accent);
    border-radius: 6px;
    padding: 10px;
    font-size: 12.5px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .progress {
    color: #fbbf24;
    font-size: 12.5px;
  }

  .log {
    margin: 0;
    max-height: 140px;
    overflow: auto;
    font-size: 11px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 6px 8px;
    white-space: pre-wrap;
  }

  .good { color: #4ade80; font-weight: 600; }
  .bad { color: #f87171; font-weight: 600; }
</style>
