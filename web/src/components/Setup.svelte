<script lang="ts">
  import { setup, login } from '../lib/api';
  let { ondone }: { ondone: () => void } = $props();
  let pw = $state('');
  let pw2 = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    if (pw !== pw2) { error = 'Die Passwörter stimmen nicht überein.'; return; }
    busy = true;
    try {
      await setup(pw);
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
    <p class="hint">Lege das Passwort für deine Bibliothek fest. Es gilt für alle, die sie öffnen.</p>
    <label>Passwort
      <input type="password" bind:value={pw} autocomplete="new-password" required />
    </label>
    <label>Passwort wiederholen
      <input type="password" bind:value={pw2} autocomplete="new-password" required />
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button type="submit" disabled={busy}>Passwort festlegen</button>
  </form>
</main>
