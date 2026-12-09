<script lang="ts">
    let { laravelVersion }: { laravelVersion: string } = $props();
</script>

<div class="flex min-h-screen flex-col items-center justify-center gap-4 bg-white text-[#706f6c]">
    <p class="text-sm">Laravel for Go v{laravelVersion}, drawn by @alfakit/svelte.</p>
    <a href="/admin" class="text-sm font-medium underline underline-offset-4">Open the admin panel</a>
</div>
