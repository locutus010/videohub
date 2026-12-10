<script lang="ts">
  import { onMount } from 'svelte';
  import { getAuth, onUnauthorized } from './lib/api';
  import Setup from './components/Setup.svelte';
  import Login from './components/Login.svelte';
  import Layout from './components/Layout.svelte';

  type Phase = 'loading' | 'setup' | 'login' | 'app' | 'error';
  let phase = $state<Phase>('loading');

  async function check() {
    try {
      const a = await getAuth();
      phase = a.setupRequired ? 'setup' : a.authenticated ? 'app' : 'login';
    } catch {
      phase = 'error';
    }
  }

  onMount(() => {
    check();
    return onUnauthorized(() => (phase = 'login'));
  });
</script>

{#if phase === 'setup'}
  <Setup ondone={() => (phase = 'app')} />
{:else if phase === 'login'}
  <Login ondone={() => (phase = 'app')} />
{:else if phase === 'app'}
  <Layout onloggedout={() => (phase = 'login')} />
{:else if phase === 'error'}
  <main class="boot">
    <p>Der Server ist nicht erreichbar.</p>
    <button onclick={() => { phase = 'loading'; check(); }}>Erneut versuchen</button>
  </main>
{/if}

<style>
  .boot { height: 100%; display: grid; place-content: center; gap: 12px; justify-items: center; color: var(--text-dim); }
  .boot button { background: var(--surface-hi); border: 1px solid var(--line); border-radius: var(--radius); padding: 6px 14px; }
</style>
