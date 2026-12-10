<script lang="ts">
  import { login } from '../lib/api';
  let { ondone }: { ondone: () => void } = $props();
  let pw = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await login(pw);
      ondone();
    } catch (err) {
      error = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<main class="gate">
  <form onsubmit={submit}>
    <h1>Videohub</h1>
    <label>Passwort
      <input type="password" bind:value={pw} autocomplete="current-password" required />
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button type="submit" disabled={busy}>Anmelden</button>
  </form>
</main>
