<script lang="ts">
  let { value, onchange }: { value: boolean; onchange: (v: boolean) => void } = $props();
</script>

<button type="button" class="heart" class:on={value} aria-pressed={value}
  aria-label={value ? 'Aus Favoriten entfernen' : 'Zu Favoriten hinzufügen'}
  onclick={(e) => { e.stopPropagation(); onchange(!value); }}>
  <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true"><path d="M12 20.5S3.5 15 3.5 8.9A4.6 4.6 0 0 1 12 6.6a4.6 4.6 0 0 1 8.5 2.3C20.5 15 12 20.5 12 20.5z" /></svg>
</button>

<style>
  .heart { background: none; border: 0; padding: 2px; line-height: 0; color: var(--text-faint); }
  .heart:hover { color: var(--text-dim); }
  .heart svg { fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linejoin: round; }
  .heart.on { color: var(--danger); }
  .heart.on svg { fill: currentColor; }
</style>
