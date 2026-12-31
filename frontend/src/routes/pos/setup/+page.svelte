<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type {
		MenuCategory,
		MenuItem,
		MenuItemVariant,
		ModifierGroup,
		Outlet,
		PosTable
	} from '$lib/api/types';
	import { Badge, Button, Card, Input, Modal, PageHeader, Section, Select } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { formatPaise, parseRupeesToPaise } from '$lib/money';
	import { activeTenant } from '$lib/stores/session';

	let outlets = $state<Outlet[]>([]);
	let selectedOutletId = $state('');
	let categories = $state<MenuCategory[]>([]);
	let menuItems = $state<MenuItem[]>([]);
	let tables = $state<PosTable[]>([]);
	let statusMsg = $state<string | null>(null);
	let errorMsg = $state<string | null>(null);

	let outletName = $state('');
	let outletCode = $state('');
	let outletGstin = $state('');
	let outletStateCode = $state('27');
	let outletPrefix = $state('INV');

	let tblSection = $state('Main Hall');
	let tblCode = $state('');
	let tblCapacity = $state(4);
	let tblSort = $state(1);

	let catName = $state('');
	let catSort = $state(1);

	let itemCatId = $state('');
	let itemSku = $state('');
	let itemName = $state('');
	let itemPriceRupees = $state('250.00');
	let itemTaxBps = $state('500');
	let itemHsn = $state('996331');
	let itemIsVeg = $state(true);

	let editingItem = $state<MenuItem | null>(null);
	let editVariants = $state<Array<{ code: string; label: string; priceRupees: string }>>([]);
	let editModGroupName = $state('Add-ons');
	let editModMaxSelect = $state(3);
	let editModOptions = $state<Array<{ code: string; label: string; deltaRupees: string }>>([]);
	let savingEdit = $state(false);
	let modalOpen = $state(false);

	async function loadOutletMenu(outletId: string) {
		try {
			const [cats, items, tbls] = await Promise.all([
				api.listMenuCategories(outletId),
				api.listMenuItems(outletId),
				api.listTables(outletId).catch(() => [] as PosTable[])
			]);
			categories = cats;
			menuItems = items;
			tables = tbls;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function loadOutlets() {
		if (!$activeTenant) return;
		errorMsg = null;
		try {
			outlets = await api.listOutlets();
			if (!selectedOutletId && outlets.length > 0) {
				selectedOutletId = outlets[0].outlet_id;
			}
			if (selectedOutletId) {
				await loadOutletMenu(selectedOutletId);
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleCreateOutlet(e: Event) {
		e.preventDefault();
		errorMsg = null;
		statusMsg = null;
		try {
			const created = await api.createOutlet({
				name: outletName.trim(),
				code: outletCode.trim().toUpperCase(),
				gstin: outletGstin.trim() || null,
				state_code: outletStateCode.trim() || '27',
				invoice_prefix: outletPrefix.trim().toUpperCase() || 'INV'
			});
			outletName = '';
			outletCode = '';
			outletGstin = '';
			selectedOutletId = created.outlet_id;
			statusMsg = created.name;
			await loadOutlets();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleCreateCategory(e: Event) {
		e.preventDefault();
		if (!selectedOutletId) return;
		errorMsg = null;
		try {
			await api.createMenuCategory({
				outlet_id: selectedOutletId,
				name: catName.trim(),
				sort_order: Number(catSort) || 1
			});
			catName = '';
			await loadOutletMenu(selectedOutletId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleCreateItem(e: Event) {
		e.preventDefault();
		if (!selectedOutletId) return;
		errorMsg = null;
		try {
			await api.createMenuItem({
				outlet_id: selectedOutletId,
				category_id: itemCatId || null,
				sku: itemSku.trim().toUpperCase(),
				name: itemName.trim(),
				price_paise: parseRupeesToPaise(itemPriceRupees),
				tax_rate_bps: Number(itemTaxBps),
				hsn_sac_code: itemHsn.trim() || '996331',
				is_veg: itemIsVeg
			});
			itemSku = '';
			itemName = '';
			await loadOutletMenu(selectedOutletId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleCreateTable(e: Event) {
		e.preventDefault();
		if (!selectedOutletId) return;
		errorMsg = null;
		statusMsg = null;
		try {
			const created = await api.createTable({
				outlet_id: selectedOutletId,
				floor_section: tblSection || 'Main Hall',
				table_code: tblCode.trim().toUpperCase(),
				capacity: Number(tblCapacity) || 4,
				sort_order: Number(tblSort) || 1
			});
			tblCode = '';
			await loadOutletMenu(selectedOutletId);
			statusMsg = `${created.table_code} (${created.floor_section})`;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function toggleTableActive(tbl: PosTable) {
		errorMsg = null;
		try {
			if (tbl.is_active) {
				await api.deleteTable(tbl.table_id);
			} else {
				await api.updateTable(tbl.table_id, { is_active: true });
			}
			await loadOutletMenu(selectedOutletId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function openItemVariantEditor(it: MenuItem) {
		editingItem = it;
		editVariants = (it.variants ?? []).map((v) => ({
			code: v.code,
			label: v.label,
			priceRupees: (v.price_paise / 100).toFixed(2)
		}));
		const firstGrp = it.modifier_groups?.[0];
		editModGroupName = firstGrp?.name ?? 'Add-ons';
		editModMaxSelect = firstGrp?.max_select ?? 3;
		editModOptions = (firstGrp?.options ?? []).map((o) => ({
			code: o.code,
			label: o.label,
			deltaRupees: (o.price_delta_paise / 100).toFixed(2)
		}));
		modalOpen = true;
	}

	async function saveItemVariants(e: Event) {
		e.preventDefault();
		if (!editingItem) return;
		savingEdit = true;
		errorMsg = null;
		try {
			const variants: MenuItemVariant[] = editVariants
				.filter((v) => v.code.trim() && v.label.trim())
				.map((v) => ({
					code: v.code.trim().toUpperCase(),
					label: v.label.trim(),
					price_paise: parseRupeesToPaise(v.priceRupees || '0')
				}));

			const options = editModOptions
				.filter((o) => o.code.trim() && o.label.trim())
				.map((o) => ({
					code: o.code.trim().toUpperCase(),
					label: o.label.trim(),
					price_delta_paise: parseRupeesToPaise(o.deltaRupees || '0')
				}));

			const modifier_groups: ModifierGroup[] =
				options.length > 0
					? [{ name: editModGroupName.trim() || 'Add-ons', max_select: Number(editModMaxSelect) || 3, options }]
					: [];

			await api.updateMenuItem(editingItem.item_id, { variants, modifier_groups });
			modalOpen = false;
			editingItem = null;
			await loadOutletMenu(selectedOutletId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			savingEdit = false;
		}
	}

	onMount(() => {
		void loadOutlets();
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			selectedOutletId = '';
			void loadOutlets();
		}
	});
</script>

<div class="min-w-0 space-y-10">
	<PageHeader eyebrow={t('pos.setupEyebrow')} title={t('pos.setupTitle')} subtitle={t('pos.setupSubtitle')}>
		{#snippet actions()}
			<div class="w-44">
				<Select bind:value={selectedOutletId} onchange={() => loadOutletMenu(selectedOutletId)} options={outlets.map((o) => ({ value: o.outlet_id, label: o.name }))} />
			</div>
			<Button variant="ghost" size="sm" onclick={loadOutlets}>{t('common.refresh')}</Button>
		{/snippet}
	</PageHeader>

	{#if statusMsg}
		<Card padding="default" class="border-[#b6e2d3] bg-[var(--dls-ok-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-ok)]">{statusMsg}</p>
		</Card>
	{/if}
	{#if errorMsg}
		<Card padding="default" class="border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}

	<div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
		<!-- 1. Outlets -->
		<Card padding="spacious" class="space-y-4">
			<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('pos.outletsSection')}</h2>
			<form onsubmit={handleCreateOutlet} class="space-y-3">
				<Input required bind:value={outletName} placeholder={t('pos.outletNamePlaceholder')} />
				<Input required bind:value={outletCode} placeholder={t('pos.outletCodePlaceholder')} mono />
				<Input bind:value={outletGstin} placeholder={t('core.gstinOptionalLabel')} mono />
				<div class="grid grid-cols-2 gap-2.5">
					<Input bind:value={outletStateCode} placeholder={t('core.stateCodePlaceholder')} mono />
					<Input bind:value={outletPrefix} placeholder={t('pos.outletPrefixPlaceholder')} mono />
				</div>
				<Button type="submit" variant="primary" class="w-full">{t('pos.addOutletAction')}</Button>
			</form>
			<div class="divide-y divide-[var(--dls-border)] border-t border-[var(--dls-border)] pt-2">
				{#each outlets as o (o.outlet_id)}
					<div class="flex items-center justify-between gap-2 py-2.5">
						<span class="text-[13px] font-semibold text-[var(--dls-ink-primary)]">{o.name}</span>
						<Badge tone={selectedOutletId === o.outlet_id ? 'accent' : 'neutral'}>{o.code}</Badge>
					</div>
				{/each}
			</div>
		</Card>

		<!-- 2. Categories -->
		<Card padding="spacious" class="space-y-4">
			<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('pos.categoriesSection')}</h2>
			<form onsubmit={handleCreateCategory} class="space-y-3">
				<Input required bind:value={catName} placeholder={t('pos.categoryNamePlaceholder')} />
				<Input type="number" bind:value={catSort} placeholder={t('pos.sortOrderPlaceholder')} mono />
				<Button type="submit" variant="primary" class="w-full" disabled={!selectedOutletId}>
					{t('pos.addCategoryAction')}
				</Button>
			</form>
			<div class="divide-y divide-[var(--dls-border)] border-t border-[var(--dls-border)] pt-2">
				{#each categories as c (c.category_id)}
					<div class="flex items-center justify-between py-2.5 text-[13px]">
						<span class="font-medium text-[var(--dls-ink-primary)]">{c.name}</span>
						<span class="font-mono text-[11px] text-[var(--dls-ink-muted)]">#{c.sort_order}</span>
					</div>
				{/each}
			</div>
		</Card>

		<!-- 3. Menu Items -->
		<Card padding="spacious" class="space-y-4">
			<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('pos.itemsSection')}</h2>
			<form onsubmit={handleCreateItem} class="space-y-3">
				<Select bind:value={itemCatId} options={[{ value: '', label: t('pos.noCategory') }, ...categories.map((c) => ({ value: c.category_id, label: c.name }))]} />
				<div class="grid grid-cols-2 gap-2.5">
					<Input required bind:value={itemSku} placeholder={t('pos.skuPlaceholder')} mono />
					<Input required bind:value={itemName} placeholder={t('pos.itemNamePlaceholder')} />
				</div>
				<div class="grid grid-cols-2 gap-2.5">
					<Input required bind:value={itemPriceRupees} placeholder={t('pos.priceRupeesPlaceholder')} mono />
					<Select bind:value={itemTaxBps} options={[{ value: '0', label: t('pos.gst0') }, { value: '500', label: t('pos.gst5') }, { value: '1200', label: t('pos.gst12') }, { value: '1800', label: t('pos.gst18') }]} />
				</div>
				<div class="flex items-center justify-between gap-3">
					<div class="flex-1">
						<Input bind:value={itemHsn} placeholder={t('pos.hsnPlaceholder')} mono />
					</div>
					<label class="flex items-center gap-2 text-[12px] font-medium text-[var(--dls-ink-primary)]">
						<input type="checkbox" bind:checked={itemIsVeg} class="h-4 w-4 accent-[var(--dls-ok)]" />
						{t('pos.vegItemLabel')}
					</label>
				</div>
				<Button type="submit" variant="primary" class="w-full" disabled={!selectedOutletId}>
					{t('pos.addItemAction')}
				</Button>
			</form>

			<div class="max-h-72 divide-y divide-[var(--dls-border)] overflow-y-auto border-t border-[var(--dls-border)] pt-2">
				{#each menuItems as it (it.item_id)}
					<div class="flex items-center justify-between gap-2 py-2.5">
						<div class="min-w-0">
							<p class="truncate text-[13px] font-semibold text-[var(--dls-ink-primary)]">{it.name}</p>
							<p class="font-mono text-[11px] text-[var(--dls-ink-muted)]">
								{it.sku} · {(it.tax_rate_bps / 100).toFixed(0)}%
								{#if (it.variants?.length ?? 0) > 0} · {it.variants?.length}v{/if}
							</p>
						</div>
						<div class="flex shrink-0 items-center gap-2">
							<span class="font-mono text-[13px] font-bold tabular-nums">{formatPaise(it.price_paise)}</span>
							<Button variant="secondary" size="sm" onclick={() => openItemVariantEditor(it)}>
								{t('pos.variantsShort')}
							</Button>
						</div>
					</div>
				{/each}
			</div>
		</Card>
	</div>

	<!-- 4. Floor & Tables -->
	<Section title={t('pos.tablesSection')} subtitle={t('pos.floorTablesDesc')}>
		<Card padding="spacious" class="space-y-5">
			<form onsubmit={handleCreateTable} class="grid grid-cols-2 gap-3 sm:grid-cols-5">
				<Input required bind:value={tblSection} placeholder={t('pos.floorSectionPlaceholder')} />
				<Input required bind:value={tblCode} placeholder={t('pos.tableCodePlaceholder')} mono />
				<Input type="number" min="1" bind:value={tblCapacity} placeholder={t('pos.seatsPlaceholder')} mono />
				<Input type="number" min="0" bind:value={tblSort} placeholder={t('pos.sortOrderPlaceholder')} mono />
				<Button type="submit" variant="primary" disabled={!selectedOutletId}>{t('pos.addTableAction')}</Button>
			</form>

			<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
				{#each tables as tbl (tbl.table_id)}
					<Card padding="default" surface="subtle" class="flex items-center justify-between gap-2 {!tbl.is_active ? 'opacity-50' : ''}">
						<div>
							<p class="font-mono text-[14px] font-bold text-[var(--dls-ink-primary)]">
								{tbl.table_code}
								<span class="font-sans text-[12px] font-normal text-[var(--dls-ink-muted)]">
									({t('pos.seatsCount', { count: tbl.capacity })})
								</span>
							</p>
							<p class="text-[12px] text-[var(--dls-ink-secondary)]">{tbl.floor_section}</p>
						</div>
						<Button
							variant={tbl.is_active ? 'danger' : 'secondary'}
							size="sm"
							onclick={() => void toggleTableActive(tbl)}
						>
							{tbl.is_active ? t('pos.disableTableAction') : t('pos.enableTableAction')}
						</Button>
					</Card>
				{:else}
					<p class="col-span-full dls-body-sm py-4 text-center text-[var(--dls-ink-muted)]">
						{t('pos.noTablesYet')}
					</p>
				{/each}
			</div>
		</Card>
	</Section>
</div>

<Modal
	bind:open={modalOpen}
	title={editingItem ? t('pos.variantEditorTitle', { name: editingItem.name }) : ''}
	subtitle={t('pos.variantPriceHelp')}
	onclose={() => (editingItem = null)}
>
	{#if editingItem}
		<form onsubmit={saveItemVariants} class="space-y-5">
			<div class="space-y-2.5">
				<div class="flex items-center justify-between">
					<span class="dls-eyebrow">{t('pos.variantsLabel')}</span>
					<Button
						variant="ghost"
						size="sm"
						onclick={() => (editVariants = [...editVariants, { code: '', label: '', priceRupees: '' }])}
					>
						{t('pos.addVariantBtn')}
					</Button>
				</div>
				{#each editVariants as v, idx}
					<div class="grid grid-cols-12 items-center gap-2">
						<div class="col-span-3"><Input bind:value={v.code} placeholder="HALF" mono /></div>
						<div class="col-span-5"><Input bind:value={v.label} placeholder="Half" /></div>
						<div class="col-span-3"><Input bind:value={v.priceRupees} placeholder="180.00" mono /></div>
						<Button
							variant="ghost"
							size="sm"
							class="col-span-1"
							onclick={() => (editVariants = editVariants.filter((_, i) => i !== idx))}
						>
							×
						</Button>
					</div>
				{/each}
			</div>

			<div class="space-y-2.5 border-t border-[var(--dls-border)] pt-4">
				<div class="flex items-center justify-between">
					<span class="dls-eyebrow">{t('pos.modifiersLabel')}</span>
					<Button
						variant="ghost"
						size="sm"
						onclick={() => (editModOptions = [...editModOptions, { code: '', label: '', deltaRupees: '0.00' }])}
					>
						{t('pos.addModifierBtn')}
					</Button>
				</div>
				<div class="grid grid-cols-3 gap-2">
					<div class="col-span-2">
						<Input bind:value={editModGroupName} placeholder={t('pos.groupNamePlaceholder')} />
					</div>
					<Input type="number" min="0" bind:value={editModMaxSelect} placeholder={t('pos.maxSelectPlaceholder')} mono />
				</div>
				{#each editModOptions as o, idx}
					<div class="grid grid-cols-12 items-center gap-2">
						<div class="col-span-3"><Input bind:value={o.code} placeholder="JAIN" mono /></div>
						<div class="col-span-5"><Input bind:value={o.label} placeholder="Jain" /></div>
						<div class="col-span-3"><Input bind:value={o.deltaRupees} placeholder="40.00" mono /></div>
						<Button
							variant="ghost"
							size="sm"
							class="col-span-1"
							onclick={() => (editModOptions = editModOptions.filter((_, i) => i !== idx))}
						>
							×
						</Button>
					</div>
				{/each}
			</div>

			<Button type="submit" variant="primary" class="w-full" disabled={savingEdit}>
				{savingEdit ? t('common.saving') : t('pos.saveVariantsAction')}
			</Button>
		</form>
	{/if}
</Modal>
