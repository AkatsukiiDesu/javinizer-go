<script lang="ts">
	import * as m from '$lib/paraglide/messages';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import SettingsSubsection from '$lib/components/settings/SettingsSubsection.svelte';
	import FormTextInput from '$lib/components/settings/FormTextInput.svelte';
	import FormToggle from '$lib/components/settings/FormToggle.svelte';
	import { FolderOutput, FolderOpen, FileText, FileEdit } from 'lucide-svelte';
	import { commaListEqual, formatCommaList, parseCommaList } from '$lib/utils/comma-list';
	import type { Snippet } from 'svelte';
	import type { LinkMode, OperationMode, SettingsConfig } from '$lib/api/types';

	interface Props {
		config: SettingsConfig;
		badgeText?: string;
		headerActions?: Snippet;
		selectClass?: string;
		// Profiles cannot override link mode or replace tags, so hide them there.
		profileMode?: boolean;
	}

	let { config, badgeText, headerActions, selectClass = '', profileMode = false }: Props = $props();

	// An unset/legacy value behaves as "auto" on the backend (the default).
	let linkMode: LinkMode = $derived((config?.output?.link_mode || 'auto') as LinkMode);

	const DEFAULT_SUBTITLE_EXTENSIONS = ['.srt', '.ass', '.ssa', '.sub', '.vtt'];
	let lastConfigRef: SettingsConfig | null = null;
	let subtitleExtensionsDraft = $state('');
	let replaceTagsDraft = $state('');

	$effect(() => {
		const cfg = config;
		const configChanged = cfg !== lastConfigRef;
		const external = cfg.output?.subtitle_extensions ?? DEFAULT_SUBTITLE_EXTENSIONS;
		if (configChanged || !commaListEqual(parseCommaList(subtitleExtensionsDraft), external)) {
			subtitleExtensionsDraft = formatCommaList(external);
		}
		const tags = cfg.output?.replace_existing_tags ?? [];
		if (configChanged || !commaListEqual(parseCommaList(replaceTagsDraft), tags)) {
			replaceTagsDraft = formatCommaList(tags);
		}
		lastConfigRef = cfg;
	});

	let effectiveMode: OperationMode = $derived(
		(config?.output?.operation_mode || 'organize') as OperationMode
	);

	let noFolderFormat: boolean = $derived(
		!config?.output?.folder_format
	);

	function handleOperationModeChange(mode: OperationMode) {
		config.output.operation_mode = mode;
	}
</script>

<SettingsSection title={m.settings_file_ops_title()} description={m.settings_file_ops_desc()} defaultExpanded={false} {badgeText} {headerActions}>
	<div class="space-y-3">
		<h4 class="text-sm font-medium">{m.settings_file_ops_mode_heading()}</h4>
		<p class="text-xs text-muted-foreground">{m.settings_file_ops_mode_desc()}</p>
		<div class="grid grid-cols-2 lg:grid-cols-4 gap-2">
			<button
				onclick={() => handleOperationModeChange('organize')}
				class="flex flex-col items-start gap-1 p-3 rounded-lg border-2 text-sm transition-all {effectiveMode === 'organize' ? 'border-primary bg-primary/5 font-medium' : 'border-border hover:border-primary/50'}"
			>
				<div class="font-medium"><FolderOutput size={16} class="inline mr-1" />{m.settings_file_ops_mode_organize()}</div>
				<div class="text-xs text-muted-foreground">{m.settings_file_ops_mode_organize_desc()}</div>
			</button>

			<button
				onclick={() => handleOperationModeChange('in-place')}
				class="flex flex-col items-start gap-1 p-3 rounded-lg border-2 text-sm transition-all {effectiveMode === 'in-place' ? 'border-primary bg-primary/5 font-medium' : 'border-border hover:border-primary/50'}"
			>
				<div class="font-medium"><FolderOpen size={16} class="inline mr-1" />{m.settings_file_ops_mode_in_place()}</div>
				<div class="text-xs text-muted-foreground">{m.settings_file_ops_mode_in_place_desc()}</div>
			</button>

			<button
				onclick={() => handleOperationModeChange('in-place-norenamefolder')}
				class="flex flex-col items-start gap-1 p-3 rounded-lg border-2 text-sm transition-all {effectiveMode === 'in-place-norenamefolder' ? 'border-primary bg-primary/5 font-medium' : 'border-border hover:border-primary/50'}"
			>
				<div class="font-medium"><FileEdit size={16} class="inline mr-1" />{m.settings_file_ops_mode_rename()}</div>
				<div class="text-xs text-muted-foreground">{m.settings_file_ops_mode_rename_desc()}</div>
			</button>

			<button
				onclick={() => handleOperationModeChange('metadata-artwork')}
				class="flex flex-col items-start gap-1 p-3 rounded-lg border-2 text-sm transition-all {effectiveMode === 'metadata-artwork' ? 'border-primary bg-primary/5 font-medium' : 'border-border hover:border-primary/50'}"
			>
				<div class="font-medium"><FileText size={16} class="inline mr-1" />{m.settings_file_ops_mode_metadata()}</div>
				<div class="text-xs text-muted-foreground">{m.settings_file_ops_mode_metadata_desc()}</div>
			</button>
		</div>
		{#if effectiveMode === 'organize' && noFolderFormat}
			<p class="text-xs text-muted-foreground">
				{m.settings_file_ops_no_folder_format()}
			</p>
		{/if}
	</div>

	<FormToggle
		label={m.settings_file_ops_rename_file_label()}
		description={m.settings_file_ops_rename_file_desc()}
		checked={config.output.rename_file ?? true}
		onchange={(val) => {
			config.output.rename_file = val;
		}}
	/>

	{#if !profileMode}
		<div>
			<label class="block text-sm font-medium mb-2" for="file-ops-link-mode">{m.settings_file_ops_link_mode_label()}</label>
			<select
				id="file-ops-link-mode"
				class={selectClass}
				value={linkMode}
				onchange={(e) => {
					config.output.link_mode = e.currentTarget.value as LinkMode;
				}}
			>
				<option value="auto">{m.settings_file_ops_link_mode_auto()}</option>
				<option value="hard">{m.settings_file_ops_link_mode_hard()}</option>
				<option value="soft">{m.settings_file_ops_link_mode_soft()}</option>
				<option value="none">{m.settings_file_ops_link_mode_copy()}</option>
			</select>
			<p class="text-xs text-muted-foreground mt-1">{m.settings_file_ops_link_mode_desc()}</p>
		</div>
	{/if}

	{#if !profileMode}
		<FormTextInput
			label={m.settings_file_ops_replace_tags_label()}
			description={m.settings_file_ops_replace_tags_desc()}
			value={replaceTagsDraft}
			placeholder="LTX"
			onchange={(val) => {
				replaceTagsDraft = val;
				config.output.replace_existing_tags = parseCommaList(val);
			}}
			onblur={(val) => {
				const parsed = parseCommaList(val);
				config.output.replace_existing_tags = parsed;
				replaceTagsDraft = formatCommaList(parsed);
			}}
		/>
	{/if}

	<SettingsSubsection title={m.settings_file_ops_revert_subsection()}>
		<FormToggle
			label={m.settings_file_ops_allow_revert_label()}
			description={m.settings_file_ops_allow_revert_desc()}
			checked={config.output.allow_revert ?? false}
			onchange={(val) => {
				config.output.allow_revert = val;
			}}
		/>
	</SettingsSubsection>

	<SettingsSubsection title={m.settings_file_ops_subtitle_subsection()}>
		<FormToggle
			label={m.settings_file_ops_move_subtitles_label()}
			description={m.settings_file_ops_move_subtitles_desc()}
			checked={config.output.move_subtitles ?? false}
			onchange={(val) => {
				config.output.move_subtitles = val;
			}}
		/>

		<FormTextInput
			label={m.settings_file_ops_subtitle_ext_label()}
			description={m.settings_file_ops_subtitle_ext_desc()}
			value={subtitleExtensionsDraft}
			placeholder=".srt, .ass, .ssa, .sub, .vtt"
			onchange={(val) => {
				subtitleExtensionsDraft = val;
				config.output.subtitle_extensions = parseCommaList(val);
			}}
			onblur={(val) => {
				const parsed = parseCommaList(val);
				config.output.subtitle_extensions = parsed;
				subtitleExtensionsDraft = formatCommaList(parsed);
			}}
		/>
	</SettingsSubsection>
</SettingsSection>