<script lang="ts">
  let { value, onchange }: { value: number; onchange: (n: number) => void } = $props();
  let preview = $state(0);
</script>

<span class="stars" role="group" aria-label="Bewertung" onmouseleave={() => (preview = 0)}>
  {#each [1, 2, 3, 4, 5] as n (n)}
    <button type="button" class="s" class:on={n <= (preview || value)}
      aria-label={n === value ? 'Bewertung entfernen' : `${n} ${n === 1 ? 'Stern' : 'Sterne'}`}
      aria-pressed={n <= value}
      onmouseenter={() => (preview = n)}
      onclick={(e) => { e.stopPropagation(); onchange(n === value ? 0 : n); }}>
      <svg viewBox="0 0 24 24" width="14" height="14" aria-hidden="true"><path d="M12 2.8l2.9 6 6.5.8-4.8 4.5 1.2 6.4L12 17.3 6.2 20.5l1.2-6.4L2.6 9.6l6.5-.8z" /></svg>
    </button>
  {/each}
</span>

<style>
  .stars { display: inline-flex; }
  .s { background: none; border: 0; padding: 2px 1px; line-height: 0; color: var(--text-faint); }
  .s svg { fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linejoin: round; }
  .s.on { color: var(--warn); }
  .s.on svg { fill: currentColor; }
</style>
