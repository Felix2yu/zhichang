<script lang="ts">
  import { api } from '#lib/api';

  type Props = {
    onsuccess?: () => void;
  };

  let { onsuccess }: Props = $props();

  let token = $state('');
  let busy = $state(false);
  let error = $state('');

  async function submit() {
    const t = token.trim();
    if (!t) {
      error = '请输入访问令牌';
      return;
    }
    busy = true;
    error = '';
    try {
      await api.login(t);
      onsuccess?.();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
</script>

<div class="flex min-h-screen items-center justify-center px-5">
  <div class="card w-full max-w-sm p-6">
    <div class="text-[17px] font-medium tracking-wide">知常</div>
    <div class="mt-0.5 text-[12px] text-[var(--color-ink-500)]">复命曰常，知常曰明</div>

    <label class="mt-6 block text-[12px] text-[var(--color-ink-500)]">
      访问令牌
      <input
        class="mt-1 w-full rounded-md border border-[var(--color-line)] px-2.5 py-1.5 text-[13px]"
        type="text"
        name="zhichang-access-token"
        autocomplete="off"
        spellcheck="false"
        bind:value={token}
        onkeydown={(e) => e.key === 'Enter' && !busy && submit()}
      />
    </label>
    <button
      class="mt-3 w-full rounded-md border border-[var(--color-line)] px-2.5 py-1.5 text-[13px] text-[var(--color-brand)] disabled:opacity-40"
      disabled={busy || !token.trim()}
      onclick={submit}
    >
      {busy ? '验证中…' : '进入'}
    </button>
    {#if error}
      <div class="mt-2 text-[11px] text-[var(--color-danger)]">{error}</div>
    {/if}
    <div class="mt-4 text-[11px] leading-relaxed text-[var(--color-ink-500)]/80">
      令牌取服务端的 ZHICHANG_TOKEN；没配它时沿用 ZHICHANG_SETTINGS_TOKEN。 登录后这台浏览器记住 30
      天，导入和设置都不用再填令牌。
    </div>
  </div>
</div>
