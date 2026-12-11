<script lang="ts">
	import { page } from '$app/state';

	const tabs = [
		{ href: '/', label: 'Now' },
		{ href: '/day', label: 'Day' },
		{ href: '/month', label: 'Month' },
		{ href: '/year', label: 'Year' }
	];
	let path = $derived(page.url.pathname);
</script>

<nav aria-label="View" class="bg-muted order-last flex w-full rounded-full p-1 text-sm sm:order-none sm:inline-flex sm:w-auto">
	{#each tabs as t (t.href)}
		{@const active = t.href === '/' ? path === '/' : path.startsWith(t.href)}
		<a
			href={t.href}
			aria-current={active ? 'page' : undefined}
			class="focus-visible:ring-ring flex-1 rounded-full px-3.5 text-center sm:flex-none py-1.5 font-medium transition outline-none focus-visible:ring-2 sm:px-4
				{active ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'}"
		>
			{t.label}
		</a>
	{/each}
</nav>
