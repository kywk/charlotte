<script setup lang="ts">
import { computed, reactive } from 'vue'
import { ElButton } from 'element-plus'
import { identifier, validEndpoint } from './endpoint'
import { t, useMessage } from './i18n'
import { fieldNames, type SourceInput } from './useSources'

const { source, busy, error } = defineProps<{ source: SourceInput | null; busy: boolean; error: string }>()
const emit = defineEmits<{ save: [input: SourceInput]; cancel: [] }>()
const draft = reactive({
  name: source?.name ?? '',
  endpoint: source?.endpoint ?? '',
  environment: source?.environment ?? '',
  authMode: source?.authMode ?? 'none',
  credentialRef: source?.credentialRef ?? '',
  enabled: source?.enabled ?? true,
  entry: source?.entry ?? true,
  indices: source?.indices?.join(', ') ?? '',
  systemIds: source?.systemIds.join(', ') ?? '',
  services: source?.services?.join(', ') ?? '',
  timeZone: source?.timeZone ?? 'UTC',
  timeoutMs: source?.timeoutMs ?? 5000,
  maxHits: source?.maxHits ?? 100,
  fields: { ...source?.fields },
  traceScope: source?.traceScope ?? '',
  correlationFields: source?.correlationFields?.join(', ') ?? '',
})
const split = (text: string) => [...new Set(text.split(/[,，]/).map(item => item.trim()).filter(Boolean))]
const validation = useMessage()
const needsRef = computed(() => draft.authMode !== 'none')

function submit() {
  const indices = split(draft.indices)
  const systemIds = split(draft.systemIds)
  const fields = Object.fromEntries(fieldNames.filter(key => draft.fields[key]).map(key => [key, draft.fields[key]]))
  if (!validEndpoint(draft.endpoint)) {
    validation.value = () => t('provider.error.endpoint')
  } else if (!indices.length || !systemIds.length || systemIds.some(id => !new RegExp('^' + identifier + '$').test(id))) {
    validation.value = () => t('sources.error.scope')
  } else if (!fields.timestamp || !(fields.traceId || fields.errorCode)) {
    validation.value = () => t('sources.error.fields')
  } else {
    validation.value = ''
    emit('save', {
      ...draft, indices, systemIds, fields,
      services: split(draft.services),
      correlationFields: split(draft.correlationFields),
      traceScope: draft.traceScope || (source?.traceScope ? '' : undefined),
      credentialRef: needsRef.value ? draft.credentialRef : undefined,
    })
  }
}
</script>

<template>
  <section class="ds-panel desk">
    <h2>{{ source ? t('sources.edit') : t('sources.add') }}</h2>
    <p>{{ t('sources.hint') }}</p>
    <form autocomplete="off" @submit.prevent="submit">
      <fieldset :disabled="busy">
        <div class="grid">
          <label>{{ t('sources.name') }}<input v-model.trim="draft.name" required /></label>
          <label>{{ t('routing.environment') }}<input v-model.trim="draft.environment" :pattern="identifier" required /></label>
          <label>{{ t('provider.endpoint') }}<input v-model.trim="draft.endpoint" type="url" required placeholder="https://logs.example.org" /></label>
          <label>{{ t('sources.indices') }}<input v-model.trim="draft.indices" required /></label>
          <label>{{ t('sources.auth') }}
            <select v-model="draft.authMode">
              <option value="none">{{ t('sources.noAuth') }}</option>
              <option value="basic">Basic</option>
              <option value="bearer">Bearer</option>
              <option value="apiKey">API Key</option>
            </select>
          </label>
          <label v-if="needsRef">{{ t('provider.credential') }}<input v-model.trim="draft.credentialRef" :pattern="identifier"
            :placeholder="t('provider.credentialHint')" required /></label>
        </div>
        <h3>{{ t('sources.scope') }}</h3>
        <div class="grid">
          <label>{{ t('sources.systems') }}<input v-model.trim="draft.systemIds" required /></label>
          <label>{{ t('clue.service') }}<input v-model.trim="draft.services" /></label>
          <label>{{ t('clue.timeZone') }}<input v-model.trim="draft.timeZone" required /></label>
          <label>{{ t('provider.timeoutMs') }}<input v-model.number="draft.timeoutMs" type="number" min="1" max="20000" required /></label>
          <label>{{ t('sources.maxHits') }}<input v-model.number="draft.maxHits" type="number" min="1" max="1000" required /></label>
          <label>{{ t('sources.traceScope') }}<input v-model.trim="draft.traceScope" :pattern="identifier" /></label>
          <label>{{ t('sources.correlation') }}<input v-model.trim="draft.correlationFields" placeholder="requestId, messageId" /></label>
        </div>
        <div class="flags">
          <label><input v-model="draft.entry" type="checkbox" /> {{ t('sources.entry') }}</label>
          <label><input v-model="draft.enabled" type="checkbox" /> {{ t('sources.enable') }}</label>
        </div>
        <h3>{{ t('sources.fields') }}</h3>
        <p>{{ t('sources.fieldsHint') }}</p>
        <p>{{ t('sources.fieldsOutcome') }}</p>
        <p>{{ t('sources.fieldsVersion') }}</p>
        <div class="grid">
          <label v-for="key in fieldNames" :key="key">{{ key }}
            <input v-model.trim="draft.fields[key]" :required="key === 'timestamp'" />
          </label>
        </div>
        <p v-if="validation || error" role="alert">{{ validation || error }}</p>
        <div class="actions">
          <ElButton type="primary" native-type="submit" :loading="busy">{{ t('sources.save') }}</ElButton>
          <ElButton :disabled="busy" @click="emit('cancel')">{{ t('common.cancel') }}</ElButton>
        </div>
      </fieldset>
    </form>
  </section>
</template>

<style scoped>
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr)); gap: 12px 20px; }
.grid label { margin: 0; min-width: 0; }
.flags { display: flex; flex-wrap: wrap; gap: 20px; }
.actions { margin-top: 24px; }
p { overflow-wrap: anywhere; }
p:not([role]) { color: var(--muted); }
</style>
