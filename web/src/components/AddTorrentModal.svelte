<script lang="ts">
  import { onMount } from 'svelte';
  import { createSubfolder, fetchDirectories } from '../lib/api';
  import { addTorrentFile, addTorrentMagnet } from '../lib/rpc';
  import type { DirNode } from '../lib/types';

  interface Props {
    defaultDir: string;
    onClose: () => void;
    onAdded: () => void;
  }

  let { defaultDir, onClose, onAdded }: Props = $props();

  let magnet = $state('');
  let downloadDir = $state('');
  let startNow = $state(true);
  let selectedFile = $state<File | null>(null);
  let submitting = $state(false);
  let error = $state('');

  let dirTree = $state<DirNode | null>(null);
  let loadingDirs = $state(true);
  let expandedPaths = $state<Record<string, boolean>>({});
  let showNewFolder = $state(false);
  let newFolderName = $state('');
  let creatingFolder = $state(false);

  $effect(() => {
    if (!downloadDir && defaultDir) {
      downloadDir = defaultDir;
    }
  });

  onMount(async () => {
    try {
      const root = await fetchDirectories();
      dirTree = root;
      expandedPaths[root.path] = true;
      if (!downloadDir) {
        downloadDir = root.path;
      }
    } catch {
      // Fallback to manual text input if directory tree cannot be loaded
    } finally {
      loadingDirs = false;
    }
  });

  function toggleExpand(path: string, e: MouseEvent) {
    e.stopPropagation();
    expandedPaths[path] = !expandedPaths[path];
  }

  function selectNode(node: DirNode) {
    downloadDir = node.path;
    if (node.children && node.children.length > 0 && expandedPaths[node.path] === undefined) {
      expandedPaths[node.path] = true;
    }
  }

  async function handleCreateSubfolder() {
    const trimmed = newFolderName.trim();
    if (!trimmed) return;
    const parentPath = downloadDir.trim() || dirTree?.path || defaultDir;
    if (!parentPath) return;

    creatingFolder = true;
    error = '';
    try {
      const res = await createSubfolder(parentPath, trimmed);
      dirTree = res.root;
      expandedPaths[res.root.path] = true;
      expandedPaths[parentPath] = true;
      downloadDir = res.createdPath;
      newFolderName = '';
      showNewFolder = false;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create subfolder';
    } finally {
      creatingFolder = false;
    }
  }

  function readFileBase64(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => {
        const res = String(reader.result || '');
        const idx = res.indexOf(',');
        resolve(idx >= 0 ? res.slice(idx + 1) : res);
      };
      reader.onerror = () => reject(new Error('Failed to read file'));
      reader.readAsDataURL(file);
    });
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    if (!magnet.trim() && !selectedFile) {
      error = 'Provide a magnet link / URL or choose a .torrent file.';
      return;
    }
    submitting = true;
    try {
      if (selectedFile) {
        const b64 = await readFileBase64(selectedFile);
        await addTorrentFile(b64, downloadDir.trim() || undefined, !startNow);
      } else {
        await addTorrentMagnet(magnet.trim(), downloadDir.trim() || undefined, !startNow);
      }
      onAdded();
      onClose();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to add torrent';
    } finally {
      submitting = false;
    }
  }
</script>

{#snippet renderTreeNode(node: DirNode, depth: number)}
  {@const hasChildren = Boolean(node.children && node.children.length > 0)}
  {@const isExpanded = Boolean(expandedPaths[node.path])}
  {@const isSelected = downloadDir === node.path}
  <div class="tree-node-wrap">
    <div
      class="tree-row"
      class:selected={isSelected}
      style="padding-left: {depth * 16 + 8}px"
      onclick={() => selectNode(node)}
      role="button"
      tabindex="0"
      onkeydown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          selectNode(node);
        }
      }}
    >
      {#if hasChildren}
        <button
          type="button"
          class="CaretBtn"
          onclick={(e) => toggleExpand(node.path, e)}
          aria-label={isExpanded ? 'Collapse folder' : 'Expand folder'}
        >
          {isExpanded ? '▾' : '▸'}
        </button>
      {:else}
        <span class="caret-spacer"></span>
      {/if}
      <span class="folder-icon">{isSelected ? '📂' : '📁'}</span>
      <span class="folder-name">{node.name || '/'}</span>
      {#if depth === 0}
        <span class="root-tag">root</span>
      {:else if hasChildren}
        <span class="child-count">{node.children?.length}</span>
      {/if}
    </div>

    {#if hasChildren && isExpanded && node.children}
      <div class="tree-children">
        {#each node.children as child (child.path)}
          {@render renderTreeNode(child, depth + 1)}
        {/each}
      </div>
    {/if}
  </div>
{/snippet}

<!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
<div class="backdrop" onclick={onClose}>
  <form class="modal" onclick={(e) => e.stopPropagation()} onsubmit={submit}>
    <div class="modal-head">
      <h3>Add Torrent</h3>
      <button type="button" onclick={onClose}>✕</button>
    </div>

    <label>
      <span>Magnet URI or Torrent URL</span>
      <textarea
        rows="3"
        bind:value={magnet}
        placeholder="magnet:?xt=urn:btih:..."
      ></textarea>
    </label>

    <label>
      <span>Or upload .torrent file</span>
      <input
        type="file"
        accept=".torrent"
        onchange={(e) => {
          selectedFile = e.currentTarget.files?.[0] ?? null;
        }}
      />
    </label>

    <div class="dir-section">
      <div class="dir-header">
        <span class="dir-label">Download Location</span>
        <button
          type="button"
          class="new-folder-toggle"
          onclick={() => {
            showNewFolder = !showNewFolder;
          }}
        >
          {showNewFolder ? 'Cancel' : '+ New subfolder'}
        </button>
      </div>

      {#if loadingDirs}
        <div class="tree-box tree-empty">Loading folders…</div>
      {:else if dirTree}
        <div class="tree-box">
          {@render renderTreeNode(dirTree, 0)}
        </div>
      {/if}

      {#if showNewFolder}
        <div class="new-folder-row">
          <input
            type="text"
            bind:value={newFolderName}
            placeholder="New subfolder name inside selected folder…"
            onkeydown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                handleCreateSubfolder();
              }
            }}
          />
          <button
            type="button"
            class="primary"
            disabled={creatingFolder || !newFolderName.trim()}
            onclick={handleCreateSubfolder}
          >
            {creatingFolder ? 'Creating…' : 'Create'}
          </button>
        </div>
      {/if}

      <div class="selected-path-row">
        <span class="selected-path-label">Target path:</span>
        <input type="text" class="mono path-input" bind:value={downloadDir} />
      </div>
    </div>

    <label class="checkbox-row">
      <input type="checkbox" bind:checked={startNow} />
      <span>Start immediately</span>
    </label>

    {#if error}
      <div class="err">{error}</div>
    {/if}

    <div class="actions">
      <button type="button" onclick={onClose}>Cancel</button>
      <button type="submit" class="primary" disabled={submitting}>
        {submitting ? 'Adding...' : 'Add Torrent'}
      </button>
    </div>
  </form>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.6);
    display: grid;
    place-items: center;
    z-index: 60;
    padding: 16px;
  }

  .modal {
    width: min(520px, 100%);
    max-height: 92vh;
    overflow-y: auto;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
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

  label {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  label > span,
  .dir-label {
    font-size: 12px;
    color: var(--muted);
  }

  .dir-section {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .dir-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .new-folder-toggle {
    font-size: 11.5px;
    padding: 2px 8px;
    color: #60a5fa;
    border-color: rgba(59, 130, 246, 0.35);
    background: rgba(59, 130, 246, 0.1);
  }

  .new-folder-toggle:hover:not(:disabled) {
    background: rgba(59, 130, 246, 0.2);
  }

  .tree-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    max-height: 190px;
    overflow-y: auto;
    padding: 4px;
    user-select: none;
  }

  .tree-empty {
    padding: 10px;
    color: var(--muted);
    font-size: 12px;
  }

  .tree-row {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    border-radius: 5px;
    cursor: pointer;
    font-size: 12.5px;
    color: var(--text);
    transition: background 0.12s;
  }

  .tree-row:hover {
    background: var(--surface-2);
  }

  .tree-row.selected {
    background: rgba(59, 130, 246, 0.18);
    color: #93c5fd;
    font-weight: 500;
  }

  .CaretBtn {
    border: none;
    background: transparent;
    padding: 0;
    width: 16px;
    height: 16px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--muted);
    font-size: 11px;
  }

  .CaretBtn:hover:not(:disabled) {
    background: rgba(255, 255, 255, 0.08);
    color: var(--text);
  }

  .caret-spacer {
    width: 16px;
    display: inline-block;
  }

  .folder-icon {
    font-size: 13px;
    line-height: 1;
  }

  .folder-name {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .root-tag,
  .child-count {
    font-size: 10.5px;
    padding: 1px 5px;
    border-radius: 999px;
    background: rgba(139, 148, 158, 0.14);
    color: var(--muted);
  }

  .new-folder-row {
    display: flex;
    gap: 6px;
  }

  .new-folder-row input {
    flex: 1;
    font-size: 12.5px;
  }

  .selected-path-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .selected-path-label {
    font-size: 11.5px;
    color: var(--muted);
    white-space: nowrap;
  }

  .path-input {
    flex: 1;
    font-size: 12px;
    padding: 5px 8px;
  }

  .checkbox-row {
    flex-direction: row;
    align-items: center;
    gap: 8px;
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
