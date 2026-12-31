<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { identifier, validEndpoint } from './endpoint'
import { t, useMessage } from './i18n'
import { useDetail } from './useDetail'

interface Provider {
  mode: 'llm' | 'a2a' | 'corgi'
  endpoint: string
  model?: string
  project?: string
  alias?: string
  credentialRef?: string
  timeoutMs: number
}
interface Settings { version: number; settings: { provider?: Provider } }

const modes = { get llm() { return t('provider.mode.llm') }, a2a: 'A2A Agent', get corgi() { return t('provider.mode.corgi') } }
const empty = { mode: 'llm' as Provider['mode'], endpoint: '', model: '', project: '', alias: '', credentialRef: '', timeoutMs: 60000 }
const draft = reactive({ ...empty })
const dirty = shallowRef(false)
const validation = useMessage()

function restore(provider?: Provider) {
  Object.assign(draft, empty, provider)
  dirty.value = false
  validation.value = ''
}

const { data, busy, error, notice, savedMessage, reload, save } = useDetail(() => 'provider',
  signal => json<Settings>('/settings', { signal }), () => restore(), {
    get 400() { return t('provider.error.format') },
    get 422() { return t('provider.error.approval') },
  })
const current = computed(() => data.value?.settings.provider)
const rows = computed(() => {
  const p = current.value
  return p ? [
    [t('provider.kind'), modes[p.mode]], [t('provider.endpoint'), p.endpoint], [t('provider.model'), p.model], [t('provider.project'), p.project], [t('provider.agent'), p.alias],
    [t('provider.credential'), p.credentialRef || t('provider.unused')], [t('provider.timeout'), t('provider.ms', { n: p.timeoutMs })],
  ].filter(([, value]) => value) : []
})

// A reload after a conflict must not replace what the administrator typed.
watch(current, provider => {
  if (provider && !dirty.value) restore(provider)
})

function submit() {
  if (!data.value) return
  validation.value = () => validEndpoint(draft.endpoint) ? '' : t('provider.error.endpoint')
  if (validation.value) return
  const { mode, endpoint, model, project, alias, credentialRef, timeoutMs } = draft
  const provider: Provider = {
    mode, endpoint, timeoutMs, credentialRef: credentialRef || undefined,
    ...(mode === 'llm' && { model }), ...(mode === 'corgi' && { project, alias }),
  }
  void save('/settings', { provider }, data.value.version, () => { dirty.value = false }, 'PATCH')
}

function disable() {
  if (!data.value || !window.confirm(t('provider.disableConfirm'))) return
  void save('/settings', { provider: null }, data.value.version, () => {}, 'PATCH')
}
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">{{ t('nav.provider') }}</h1></div>
  <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
  <p v-if="validation || error" role="alert">{{ validation || error }}</p>
  <section class="ds-panel" aria-labelledby="provider-current">
    <div class="ds-panel-head">
      <h2 id="provider-current">{{ t('provider.current') }}</h2>
      <ElButton :disabled="busy" @click="reload()">{{ t('app.reload') }}</ElButton>
    </div>
    <template v-if="data">
      <p><strong>{{ current ? t('common.enabled') : t('common.disabled') }}</strong></p>
      <dl v-if="current" class="ds-facts">
        <template v-for="[name, value] in rows" :key="name"><dt>{{ name }}</dt><dd>{{ value }}</dd></template>
      </dl>
      <ElButton v-if="current" type="danger" plain :disabled="busy" @click="disable">{{ t('provider.disable') }}</ElButton>
    </template>
    <p v-else-if="busy" role="status">{{ t('provider.loading') }}</p>
    <ul>
      <li>{{ t('provider.note1') }}</li>
      <li>{{ t('provider.note2') }}</li>
    </ul>
  </section>
  <section class="ds-panel desk" aria-labelledby="provider-edit">
    <h2 id="provider-edit">{{ current ? t('provider.edit') : t('provider.setUp') }}</h2>
    <p>{{ t('provider.hint') }}</p>
    <form autocomplete="off" @submit.prevent="submit" @input="dirty = true">
      <fieldset :disabled="busy">
        <div class="grid">
          <label>{{ t('provider.type') }}
            <select v-model="draft.mode">
              <option v-for="(name, key) in modes" :key="key" :value="key">{{ name }}</option>
            </select>
          </label>
          <label>{{ t('provider.endpoint') }}<input v-model.trim="draft.endpoint" type="url" required placeholder="https://analysis.example.org" /></label>
          <label v-if="draft.mode === 'llm'">{{ t('provider.model') }}<input v-model.trim="draft.model" required /></label>
          <template v-if="draft.mode === 'corgi'">
            <label>{{ t('provider.project') }}<input v-model.trim="draft.project" :pattern="identifier" required :placeholder="t('provider.projectHint')" /></label>
            <label>{{ t('provider.agent') }}<input v-model.trim="draft.alias" :pattern="identifier" required /></label>
          </template>
          <label>{{ t('provider.credentialLabel', { optional: draft.mode === 'corgi' ? '' : t('common.optional') }) }}<input v-model.trim="draft.credentialRef" :pattern="identifier"
            :required="draft.mode === 'corgi'" :placeholder="t('provider.credentialHint')" /></label>
          <label>{{ t('provider.timeoutMs') }}<input v-model.number="draft.timeoutMs" type="number" min="1" max="600000" required /></label>
        </div>
        <div class="actions">
          <ElButton type="primary" native-type="submit" :disabled="!data" :loading="busy">{{ t('provider.save') }}</ElButton>
          <ElButton v-if="dirty" @click="restore(current)">{{ t('common.discard') }}</ElButton>
        </div>
      </fieldset>
    </form>
  </section>
</template>

<style scoped>
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr)); gap: 12px 20px; }
.grid label { margin: 0; min-width: 0; }
.actions { margin-top: 24px; }
.ds-facts { margin-bottom: 16px; }
ul { margin-bottom: 0; padding-left: 20px; color: var(--muted); }
</style>
