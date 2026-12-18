<script lang="ts">
  import '../app.css';
  import { onMount } from 'svelte';
  import NavBar from '#lib/components/NavBar.svelte';
  import Login from '#lib/components/Login.svelte';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { initTheme } from '#lib/theme.svelte';

  let { children } = $props();

  initTheme();

  onMount(() => {
    // 探测失败按「没设门禁」处理：宁可让页面出来报请求错误，也不是永远卡在登录页。
    void api.me().catch(() => {
      auth.checked = true;
      auth.required = false;
      auth.authenticated = false;
    });
  });
</script>

{#if !auth.checked}
  <div
    class="flex min-h-screen items-center justify-center text-[12px] text-[var(--color-ink-500)]"
  >
    正在检查登录状态…
  </div>
{:else if auth.required && !auth.authenticated}
  <Login />
{:else}
  <div class="min-h-screen bg-[var(--color-bg)]">
    <NavBar />
    <main class="mx-auto max-w-6xl px-5 py-5">
      {@render children()}
    </main>
  </div>
{/if}
