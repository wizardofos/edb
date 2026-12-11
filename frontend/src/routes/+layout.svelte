<script lang="ts">
	import './layout.css';
	import { ModeWatcher } from 'mode-watcher';
	import Zap from '@lucide/svelte/icons/zap';
	import ThemeToggle from '#lib/components/ThemeToggle.svelte';
	import ViewTabs from '#lib/components/ViewTabs.svelte';

	let { children } = $props();
</script>

<ModeWatcher />

<div class="mx-auto flex min-h-dvh max-w-6xl flex-col px-4 sm:px-6">
	<header class="flex flex-wrap items-center justify-between gap-3 py-5">
		<a href="/" class="flex items-center gap-2 text-lg font-semibold tracking-tight">
			<span class="grid size-8 place-items-center rounded-lg bg-slate-900 text-yellow-400 dark:bg-slate-100 dark:text-yellow-500">
				<Zap class="size-4" fill="currentColor" />
			</span>
			<span class="hidden sm:inline">Energy</span>
		</a>
		<ViewTabs />
		<ThemeToggle />
	</header>

	<main class="flex-1 pb-10">
		{@render children()}
	</main>
</div>
