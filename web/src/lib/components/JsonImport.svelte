<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type IngestResult } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Card from '#lib/components/ui/Card.svelte';

  type Props = {
    title?: string;
    /** 上传框下方的一句说明（文件从哪来、令牌是什么） */
    hint?: string;
    onsuccess?: (r: IngestResult) => void | Promise<void>;
  };

  let { title = '导入 JSON', hint = '', onsuccess }: Props = $props();

  /** 与设置页的令牌同一存法：只留在本标签页，不落持久存储 */
  const TOKEN_KEY = 'zhichang.ingest-token';

  let token = $state('');
  let file = $state<File | null>(null);
  let busy = $state(false);
  let error = $state('');
  let result = $state<IngestResult | null>(null);
  let fileInput: HTMLInputElement | undefined = $state();

  onMount(() => {
    try {
      token = sessionStorage.getItem(TOKEN_KEY) ?? '';
    } catch {
      token = '';
    }
  });

  function pick(e: Event) {
    file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
    error = '';
    result = null;
  }

  function humanSize(n: number): string {
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / 1024 / 1024).toFixed(1)} MB`;
  }

  function summary(r: IngestResult): string {
    if (r.status === 'empty') return '这份 JSON 里没有可导入的数据';
    const parts = [`收到 ${r.received} 条`, `入库 ${r.inserted} 条`];
    if (r.duplicates) parts.push(`重复 ${r.duplicates}`);
    if (r.sleep) parts.push(`睡眠 ${r.sleep} 次`);
    if (r.workouts) parts.push(`运动 ${r.workouts} 次`);
    if (r.ecg) parts.push(`心电 ${r.ecg} 条`);
    if (r.skipped) parts.push(`丢弃 ${r.skipped} 条`);
    const from = r.affected?.from;
    const to = r.affected?.to;
    if (from) parts.push(`覆盖 ${from}${to && to !== from ? `–${to}` : ''}`);
    return parts.join(' · ');
  }

  async function upload() {
    const f = file;
    if (!f) return;
    // 启用了登录就用会话 cookie，不再要令牌；未启用时退回原来的接入令牌输入。
    const t = auth.required ? '' : token.trim();
    if (!auth.required) {
      if (!t) {
        error = '先填接入令牌：服务端环境变量 ZHICHANG_INGEST_TOKEN 的值';
        return;
      }
      // 浏览器常把单个密码框当成登录框自动填充；带非 ASCII 字符的令牌会让 fetch
      // 在发请求前就抛 Failed to fetch，先在这里说清楚。
      if (!/^[\x20-\x7e]+$/.test(t)) {
        error = '接入令牌只能是可见 ASCII 字符：检查是否被浏览器自动填成了密码';
        return;
      }
    }
    busy = true;
    error = '';
    result = null;
    try {
      const r = await api.ingest(f, t);
      if (t) {
        try {
          sessionStorage.setItem(TOKEN_KEY, t);
        } catch {
          /* 隐私模式下写不进会话存储，不影响本次导入 */
        }
      }
      result = r;
      file = null;
      if (fileInput) fileInput.value = '';
      await onsuccess?.(r);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
</script>

<Card>
  <div class="mb-2 text-[13px] font-medium">{title}</div>
  <div class="flex flex-wrap items-center gap-2">
    <label
      class="flex min-w-0 cursor-pointer items-center gap-1.5 rounded-md border border-[var(--color-line)] px-2.5 py-1 text-[11px] text-[var(--color-ink-700)] hover:bg-[var(--color-surface-3)]"
    >
      <span class="max-w-[220px] truncate">
        {file ? `${file.name} · ${humanSize(file.size)}` : '选择 JSON 文件'}
      </span>
      <input
        bind:this={fileInput}
        class="hidden"
        type="file"
        accept=".json,application/json"
        onchange={pick}
      />
    </label>
    {#if !auth.required}
      <label class="flex items-center gap-1.5 text-[11px] text-[var(--color-ink-500)]">
        接入令牌
        <input
          class="w-48 rounded-md border border-[var(--color-line)] px-2 py-1 text-[11px]"
          type="text"
          name="zhichang-ingest-token"
          placeholder="ZHICHANG_INGEST_TOKEN"
          autocomplete="off"
          spellcheck="false"
          bind:value={token}
        />
      </label>
    {/if}
    <button
      class="rounded-md border border-[var(--color-line)] px-2.5 py-1 text-[11px] text-[var(--color-brand)] disabled:opacity-40"
      disabled={busy || !file}
      onclick={upload}
    >
      {busy ? '导入中…' : '导入'}
    </button>
  </div>
  {#if hint}
    <div class="mt-1.5 text-[11px] leading-relaxed text-[var(--color-ink-500)]/80">{hint}</div>
  {/if}
  {#if !auth.required}
    <div class="mt-1 text-[11px] leading-relaxed text-[var(--color-ink-500)]/80">
      本服务未启用登录：导入需要填接入令牌（ZHICHANG_INGEST_TOKEN）。
    </div>
  {/if}
  {#if error}
    <div class="mt-2 text-[11px] text-[var(--color-danger)]">{error}</div>
  {:else if result}
    <div class="mt-2 text-[11px] text-[var(--color-ink-700)]">
      {summary(result)}{#if result.status === 'duplicate'}（这份 JSON 之前已导入过，以下是上次结果）{/if}
      {#if result.unknown_metrics?.length}
        <span class="text-[var(--color-ink-500)]">
          · 未登记指标 {result.unknown_metrics.join('、')}
        </span>
      {/if}
    </div>
    {#if result.sleep > 0 && result.inserted === 0}
      <div class="mt-1 text-[11px] leading-relaxed text-[var(--color-ink-500)]">
        这份 JSON 只有每晚合计（totalSleep/core/deep…），没有逐段分期；睡眠时间线与时间表需要带
        startDate/endDate/value 的分段记录。
      </div>
    {/if}
  {/if}
</Card>
