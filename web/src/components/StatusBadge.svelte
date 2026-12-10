<script lang="ts">
  import { onMount } from 'svelte';
  import { getStatus, type Status } from '../lib/api';

  let { onstatus }: { onstatus?: (s: Status) => void } = $props();
  let status = $state<Status | null>(null);

  async function poll() {
    try {
      status = await getStatus();
      onstatus?.(status);
    } catch { /* nächster Versuch in 10 s */ }
  }

  onMount(() => {
    poll();
    const t = setInterval(poll, 10_000);
    return () => clearInterval(t);
  });
</script>

{#if status}
  <div class="badges">
    {#if status.scan.running}<span class="b">Scan läuft …</span>{/if}
    {#if status.previews.pending > 0}<span class="b">⏳ {status.previews.pending} Vorschauen offen</span>{/if}
    {#if !status.gpu}<span class="b warn">GPU nicht verfügbar – 4K-HEVC wird reduziert abgespielt</span>{/if}
  </div>
{/if}

<style>
  .badges { display: flex; gap: 8px; flex-wrap: wrap; justify-content: flex-end; }
  .b { font-size: 12px; color: var(--text-dim); background: var(--surface); border: 1px solid var(--line);
    border-radius: 999px; padding: 2px 10px; white-space: nowrap; }
  .warn { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 35%, var(--line)); }
</style>
