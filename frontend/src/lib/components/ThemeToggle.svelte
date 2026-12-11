<script lang="ts">
	import { setMode, userPrefersMode } from 'mode-watcher';
	import Monitor from '@lucide/svelte/icons/monitor';
	import Moon from '@lucide/svelte/icons/moon';
	import Sun from '@lucide/svelte/icons/sun';

	const options = [
		{ value: 'light', label: 'Light', icon: Sun },
		{ value: 'dark', label: 'Dark', icon: Moon },
		{ value: 'system', label: 'System', icon: Monitor }
	] as const;
</script>

<div role="radiogroup" aria-label="Colour theme" class="bg-muted inline-flex rounded-full p-1">
	{#each options as o (o.value)}
		{@const active = userPrefersMode.current === o.value}
		<button
			type="button"
			role="radio"
			aria-checked={active}
			title={o.label}
			onclick={() => setMode(o.value)}
			class="text-muted-foreground hover:text-foreground focus-visible:ring-ring rounded-full p-1.5 transition outline-none focus-visible:ring-2
				{active ? 'bg-card text-foreground shadow-sm' : ''}"
		>
			<o.icon class="size-4" />
			<span class="sr-only">{o.label}</span>
		</button>
	{/each}
</div>
