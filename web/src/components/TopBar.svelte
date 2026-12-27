<script lang="ts">
  import { countryFlag, formatBytes, formatSpeed } from '../lib/format';
  import type { DiskStats, SessionStats, VpnStatus } from '../lib/types';

  interface Props {
    vpn: VpnStatus | null;
    disk: DiskStats | null;
    stats: SessionStats | null;
    altSpeed: boolean;
    onOpenVpn: () => void;
    onToggleAltSpeed: () => void;
    onOpenSettings: () => void;
    onOpenAdd: () => void;
  }

  let { vpn, disk, stats, altSpeed, onOpenVpn, onToggleAltSpeed, onOpenSettings, onOpenAdd }: Props = $props();

  const vpnClass = $derived(
    !vpn ? 'muted' : vpn.verdict === 'SAFE' ? 'ok' : vpn.verdict === 'WARNING' ? 'warn' : 'danger'
  );

  const vpnLabel = $derived(
    !vpn ? 'Checking VPN...' : vpn.verdict === 'SAFE' ? 'VPN SAFE' : vpn.verdict === 'WARNING' ? 'VPN WARN' : 'LEAK RISK'
  );

  const diskTone = $derived.by(() => {
    if (!disk || disk.error) return 'muted';
    const gb = disk.freeBytes / (1024 * 1024 * 1024);
    if (gb < 10) return 'danger';
    if (gb < 50) return 'warn';
    return 'muted';
  });
</script>

<header class="topbar">
  <div class="left">
    <div class="brand">
      <span class="dot"></span>
      <strong>Transmission</strong>
      <span class="router-tag">GL-MT6000</span>
    </div>

    <button class="vpn-pill" onclick={onOpenVpn} title="Inspect Transmission VPN routing & killswitch">
      <span class="badge {vpnClass}">{vpnLabel}</span>
      {#if vpn}
        <span class="iface mono">{vpn.interface || 'no-wg'}</span>
        <span class="sep">·</span>
        {#if vpn.exposedIp}
          <span class="exposed mono">
            {countryFlag(vpn.exposedCountry?.iso)}
            {vpn.exposedIp}
            <span class="country-name">({vpn.exposedCountry?.name || 'Unknown'})</span>
          </span>
        {:else}
          <span class="muted">IP unknown</span>
        {/if}
      {/if}
    </button>
  </div>

  <div class="right">
    {#if disk && !disk.error}
      <div class="stat-pill badge {diskTone}" title="External drive: {disk.path} ({disk.usedPercent.toFixed(0)}% used)">
        <span>Drive:</span>
        <strong>{formatBytes(disk.freeBytes)} free</strong>
        <span class="muted">/ {formatBytes(disk.totalBytes)}</span>
      </div>
    {/if}

    {#if stats}
      <div class="speeds mono">
        <span class="dl">↓ {formatSpeed(stats.downloadSpeed)}</span>
        <span class="ul">↑ {formatSpeed(stats.uploadSpeed)}</span>
      </div>
    {/if}

    <button
      class:alt-active={altSpeed}
      onclick={onToggleAltSpeed}
      title="Toggle Alt-Speed (Turtle Mode)"
    >
      🐢 {altSpeed ? 'Alt On' : 'Alt'}
    </button>

    <button onclick={onOpenSettings} title="Global Transmission Settings">
      ⚙ Settings
    </button>

    <button class="primary" onclick={onOpenAdd}>+ Add Torrent</button>
  </div>
</header>

<style>
  .topbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 10px 16px;
    background: var(--surface);
    border-bottom: 1px solid var(--border);
  }

  .left, .right {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 14px;
  }

  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--accent);
  }

  .router-tag {
    font-size: 11px;
    color: var(--muted);
    background: var(--surface-2);
    border: 1px solid var(--border);
    padding: 1px 6px;
    border-radius: 4px;
  }

  .vpn-pill {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 4px 10px;
    background: var(--bg);
  }

  .iface {
    color: var(--text);
    font-size: 12px;
  }

  .sep {
    color: var(--muted);
  }

  .exposed {
    font-size: 12px;
  }

  .country-name {
    color: var(--muted);
  }

  .stat-pill {
    font-weight: 500;
  }

  .speeds {
    display: flex;
    gap: 10px;
    font-size: 12px;
    padding: 4px 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
  }

  .dl { color: #60a5fa; }
  .ul { color: #4ade80; }

  .alt-active {
    background: rgba(245, 158, 11, 0.18);
    border-color: rgba(245, 158, 11, 0.5);
    color: #fbbf24;
  }
</style>
