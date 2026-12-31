<script setup lang="ts">
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import RoutingAdmin from "./RoutingAdmin.vue"
import { json, roles } from './api'
import { priorities } from './desk'
import { categories, channels, type Category } from './ops'
import { changedKeys, days, moveName, movesOf, nameOf, problems, shortened, toForm, toPatch, type Form, type PolicyView } from './policy'
import { useDetail } from './useDetail'
import { useI18n } from './i18n'
import TabList from './TabList.vue'
import TabPanel from './TabPanel.vue'
import { panelId } from './tabs'

const { t } = useI18n()
const form = shallowRef<Form>()
const base = shallowRef<Form>({})
const conflicts = shallowRef<string[]>([])
const checked = shallowRef(false)
const dialog = useTemplateRef('dialog')
let saved = false

const { data, busy, error, notice, savedMessage, reload, save } = useDetail(() => 'settings',
  signal => json<PolicyView>('/settings', { signal }), () => { form.value = undefined }, {
    get 400() { return t('settings.error.invalid') },
    get invalid_calendar() { return t('settings.error.calendar') },
    get destination_not_authorized() { return t('settings.error.destination') },
    get knowledge_not_authorized() { return t('settings.error.knowledge') },
    get retention_not_authorized() { return t('settings.error.retention') },
  })

// Untouched inputs follow the server. Touched ones keep what was typed.
watch(data, view => {
  if (!view) return
  const next = toForm(view)
  const typed = !saved && form.value ? changedKeys(form.value, base.value) : []
  conflicts.value = typed.filter(key => next[key] !== base.value[key] && next[key] !== form.value![key])
  form.value = { ...next, ...Object.fromEntries(typed.map(key => [key, form.value![key]!])) }
  base.value = next
  saved = false
})

const approved = computed(() => data.value?.approved)
const dirty = computed(() => form.value ? changedKeys(form.value, base.value) : [])
const invalid = computed(() => checked.value && form.value ? problems(form.value) : {})
const deleted = computed(() => form.value ? shortened(form.value, base.value) : [])
const destinations = computed(() => Object.keys(form.value ?? {}).filter(key => key.startsWith('destination.')).map(key => {
  const id = key.slice(12), site = approved.value?.destinations.find(item => item.id === id)
  return { key, id, kind: site && channels[site.kind as 'email' | 'webhook'] }
}))
const moves = computed(() => movesOf(form.value ?? {}))
const nobody = (move: string) => !Object.keys(roles).some(role => form.value?.['role.' + move + '.' + role])
const models = computed(() => approved.value?.embeddings.map(site => site.id) ?? [])
const grant = (key: string) => approved.value?.retention.find(item => item.category === key)

function shown(value: Form[string] | undefined) {
  return value === '' || value === undefined ? t('common.unset') : value === true ? t('settings.on') : value === false ? t('settings.off') : String(value).replaceAll('\n', t('list.separator'))
}
function set(key: string, event: Event) {
  const input = event.target as HTMLInputElement
  const value = input.type === 'checkbox' ? input.checked
    : input.type === 'number' && input.value !== '' ? input.valueAsNumber : input.value
  form.value = { ...form.value, [key]: value }
}
function discard() {
  form.value = base.value
  conflicts.value = []
  checked.value = false
}

const formElement = useTemplateRef('formElement')
const routing = shallowRef(false)
const tab = shallowRef('calendar')
const tabs = computed(() => [
  ...['calendar', 'targets', 'transitions', 'limits'] as const,
  ...approved.value ? ['outbound', 'retention'] as const : [],
  ...routing.value ? ['routing'] as const : [],
].map(key => ({ key, label: t(`settings.tab.${key}`) })))
watch(tabs, items => { if (!items.some(item => item.key === tab.value)) tab.value = 'calendar' })

function show(field?: Element | null) {
  const panel = field?.closest('[role=tabpanel]')
  const owner = tabs.value.find(item => panelId('settings', item.key) === panel?.id)
  if (owner) tab.value = owner.key
}
/** The browser cannot point at a field in a closed tab, so that tab opens and the browser checks again. */
async function reveal(event: Event) {
  const field = event.target as HTMLElement
  if (!field.closest('[role=tabpanel][hidden]')) return
  event.preventDefault()
  // One submit reports every field. Only the first one decides which tab opens.
  if (revealing) return
  revealing = true
  show(field)
  await nextTick()
  revealing = false
  formElement.value?.reportValidity()
}
let revealing = false

async function submit() {
  checked.value = true
  if (!form.value || !dirty.value.length) return
  if (Object.keys(problems(form.value)).length) {
    await nextTick()
    const field = formElement.value?.querySelector<HTMLElement>('[aria-invalid=true]')
    show(field)
    await nextTick()
    field?.focus()
    return
  }
  if (deleted.value.length) dialog.value?.showModal()
  else store()
}
function closed() {
  const choice = dialog.value!.returnValue
  dialog.value!.returnValue = ''
  if (choice === 'save') store()
}
function store() {
  if (!data.value || !form.value) return
  void save('/settings', toPatch(form.value, base.value), data.value.version, () => { saved = true; checked.value = false }, 'PATCH')
}

const limits = [
  { key: 'maxCalls', get name() { return t('policy.maxCalls') }, max: 128 },
  { key: 'maxRounds', get name() { return t('policy.maxRounds') }, max: 10 },
  { key: 'totalSeconds', get name() { return t('settings.totalSeconds') }, max: 20 },
]
</script>

<template>
  <div class="ds-head">
    <h1 class="ds-title">{{ t('nav.settings') }}</h1>
    <div class="ds-actions"><ElButton :disabled="busy" @click="reload()">{{ t('app.reload') }}</ElButton></div>
  </div>
  <TabList v-if="form" id="settings" v-model="tab" :label="t('settings.tabs')" :tabs="tabs" />
  <p v-if="error && !form" role="alert">{{ error }}</p>
  <p v-if="busy && !form" role="status">{{ t('provider.loading') }}</p>
  <form v-if="form" v-show="tab !== 'routing' || dirty.length || busy" ref="formElement" class="desk" autocomplete="off" @submit.prevent="submit" @invalid.capture="reveal">
    <fieldset :disabled="busy">
      <TabPanel id="settings" v-model="tab" name="calendar"><section class="ds-panel" aria-labelledby="calendar">
        <h2 id="calendar">{{ t('settings.tab.calendar') }}</h2>
        <p class="hint">{{ t('settings.calendarHint') }}</p>
        <div class="grid">
          <label>{{ t('clue.timeZone') }}<input :value="form.timeZone" required placeholder="Asia/Taipei" :aria-invalid="!!invalid.timeZone"
            aria-describedby="timeZone-error" @input="set('timeZone', $event)"></label>
        </div>
        <p id="timeZone-error" class="problem">{{ invalid.timeZone }}</p>
        <h3>{{ t('settings.weekly') }}</h3>
        <p id="slot-hint" class="hint">{{ t('settings.weeklyHint') }}</p>
        <div class="grid">
          <div v-for="(name, day) in days" :key="day">
            <label>{{ name }}<input :value="form['slot.' + day]" :placeholder="t('settings.dayOff')" :aria-invalid="!!invalid['slot.' + day]"
              :aria-describedby="'slot-hint slot-error-' + day" @input="set('slot.' + day, $event)"></label>
            <p :id="'slot-error-' + day" class="problem">{{ invalid['slot.' + day] }}</p>
          </div>
        </div>
        <label>{{ t('settings.holidays') }}<textarea :value="String(form.holidays)" rows="4" placeholder="2027-01-01" :aria-invalid="!!invalid.holidays"
          aria-describedby="holidays-error" @input="set('holidays', $event)" /></label>
        <p id="holidays-error" class="problem">{{ invalid.holidays }}</p>
        <label class="check"><input type="checkbox" :checked="!!form.pause" @change="set('pause', $event)"> {{ t('settings.pause') }}</label>
      </section></TabPanel>

      <TabPanel id="settings" v-model="tab" name="targets"><section class="ds-panel" aria-labelledby="targets">
        <h2 id="targets">{{ t('settings.targets') }}</h2>
        <div class="targets">
          <fieldset v-for="p in priorities" :key="p">
            <legend>{{ p }}</legend>
            <label>{{ t('settings.first') }}<input type="number" min="0" step="1" required :value="form['first.' + p]" @input="set('first.' + p, $event)"></label>
            <label>{{ t('settings.resolve') }}<input type="number" min="0" step="1" required :value="form['resolve.' + p]" @input="set('resolve.' + p, $event)"></label>
          </fieldset>
        </div>
        <div class="grid">
          <label>{{ t('settings.remind') }}<input type="number" min="1" max="1440" step="1" required :value="form.remindMinutes" @input="set('remindMinutes', $event)"></label>
        </div>
      </section></TabPanel>

      <TabPanel id="settings" v-model="tab" name="transitions"><section class="ds-panel" aria-labelledby="transitions">
        <h2 id="transitions">{{ t('settings.transitions') }}</h2>
        <p class="hint">{{ t('settings.transitionsHint') }}</p>
        <div class="scroll" tabindex="0" role="region" aria-labelledby="transitions">
          <table>
            <thead><tr><th scope="col">{{ t('settings.transition') }}</th><th v-for="(name, role) in roles" :key="role" scope="col">{{ name }}</th><th scope="col">{{ t('settings.reason') }}</th></tr></thead>
            <tbody>
              <tr v-for="move in moves" :key="move">
                <th scope="row">{{ moveName(move) }}<span v-if="nobody(move)" class="problem">{{ t('settings.noRole') }}</span></th>
                <td v-for="(name, role) in roles" :key="role"><label class="check"><input type="checkbox" :checked="!!form['role.' + move + '.' + role]"
                  :aria-label="t('settings.moveRole', { move: moveName(move), role: name })" @change="set('role.' + move + '.' + role, $event)"><span aria-hidden="true">{{ name }}</span></label></td>
                <td><label class="check"><input type="checkbox" :checked="!!form['reason.' + move]" :aria-label="t('settings.moveReason', { move: moveName(move) })"
                  @change="set('reason.' + move, $event)"><span aria-hidden="true">{{ t('settings.reason') }}</span></label></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section></TabPanel>

      <TabPanel id="settings" v-model="tab" name="limits"><section class="ds-panel" aria-labelledby="limits">
        <h2 id="limits">{{ t('settings.limits') }}</h2>
        <div class="grid">
          <div>
            <label>{{ t('settings.windows') }}<input :value="form.windowsMinutes" placeholder="5, 15, 30" :aria-invalid="!!invalid.windowsMinutes"
              aria-describedby="windows-hint windows-error" @input="set('windowsMinutes', $event)"></label>
            <p id="windows-hint" class="hint">{{ t('settings.windowsHint') }}</p>
            <p id="windows-error" class="problem">{{ invalid.windowsMinutes }}</p>
          </div>
          <label v-for="item in limits" :key="item.key">{{ item.name }}<input type="number" min="1" :max="item.max" step="1" required
            :value="form[item.key]" @input="set(item.key, $event)"></label>
        </div>
      </section></TabPanel>

      <template v-if="approved">
        <TabPanel id="settings" v-model="tab" name="outbound"><section class="ds-panel" aria-labelledby="outbound">
          <h2 id="outbound">{{ t('settings.tab.outbound') }}</h2>
          <p class="hint">{{ t('settings.outboundBefore') }}<RouterLink to="/analysis-provider">{{ t('nav.provider') }}</RouterLink>{{ t('settings.outboundAfter') }}</p>
          <fieldset>
            <legend>{{ t('settings.destinations') }}</legend>
            <p class="hint">{{ t('settings.destinationsHint') }}</p>
            <p v-if="!destinations.length">{{ t('settings.noDestinations') }}</p>
            <label v-for="item in destinations" :key="item.key" class="check">
              <input type="checkbox" :checked="!!form[item.key]" @change="set(item.key, $event)">
              {{ t('settings.destination', { id: item.id, kind: item.kind ?? t('settings.withdrawn') }) }}
            </label>
          </fieldset>
          <fieldset>
            <legend>{{ t('policy.recognition') }}</legend>
            <p v-if="!approved.recognition.length">{{ t('settings.noRecognition') }}</p>
            <p v-else class="hint">{{ t('settings.services') }}<template v-for="(site, i) in approved.recognition" :key="site.id">{{ t('settings.service', { separator: i ? t('list.separator') : '', id: site.id, kind: site.external ? t('settings.externalService') : t('settings.internalService') }) }}</template></p>
            <label v-if="approved.recognition.length || base.recognitionEnabled" class="check">
              <input type="checkbox" :checked="!!form.recognitionEnabled" @change="set('recognitionEnabled', $event)"> {{ t('settings.allowRecognition') }}</label>
          </fieldset>
          <div class="grid">
            <label>{{ t('settings.embedding') }}<select :value="form.knowledgeRef" @change="set('knowledgeRef', $event)">
              <option value="">{{ t('settings.noEmbedding') }}</option>
              <option v-for="id in models" :key="id">{{ id }}</option>
              <option v-if="base.knowledgeRef && !models.includes(String(base.knowledgeRef))" :value="base.knowledgeRef">{{ t('settings.embeddingWithdrawn', { id: String(base.knowledgeRef) }) }}</option>
            </select></label>
          </div>
        </section></TabPanel>

        <TabPanel id="settings" v-model="tab" name="retention"><section class="ds-panel" aria-labelledby="retention">
          <h2 id="retention">{{ t('settings.retention') }}</h2>
          <p class="hint">{{ t('settings.retentionHint') }}</p>
          <div class="grid">
            <div v-for="(item, key) in categories" :key="key">
              <label>{{ item.name }}<input type="number" step="1" :min="grant(key)?.minDays" :max="grant(key)?.maxDays" :placeholder="t('settings.toSet')"
                :disabled="!grant(key) && base['retention.' + key] === ''" :value="form['retention.' + key]" :aria-describedby="'retention-' + key"
                @input="set('retention.' + key, $event)"></label>
              <p :id="'retention-' + key" class="hint">
                <template v-if="form['retention.' + key] === ''">{{ t('settings.toSetNote') }}</template>
                <template v-else>{{ t('settings.countedFrom', { event: item.from }) }}</template>
                <template v-if="grant(key)">{{ t('settings.range', { min: grant(key)!.minDays, max: grant(key)!.maxDays }) }}</template>
                <template v-else-if="base['retention.' + key] === ''">{{ t('settings.notApproved') }}</template>
                <template v-else>{{ t('settings.retentionWithdrawn') }}</template>
              </p>
            </div>
          </div>
        </section></TabPanel>
      </template>

      <div class="actions">
        <div v-if="notice || error || conflicts.length" class="messages">
          <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
          <p v-if="error" role="alert">{{ error }}</p>
          <div v-if="conflicts.length" role="alert">
            <p>{{ t('settings.conflict') }}</p>
            <ul><li v-for="key in conflicts" :key="key">{{ t('settings.conflictItem', { name: nameOf(key), value: shown(base[key]) }) }}</li></ul>
          </div>
        </div>
        <ElButton type="primary" native-type="submit" :disabled="!data || !dirty.length" :loading="busy">{{ t('settings.save') }}</ElButton>
        <ElButton v-if="dirty.length" @click="discard">{{ t('common.discard') }}</ElButton>
        <span>{{ dirty.length ? t('settings.dirty', { count: dirty.length }) : t('settings.clean') }}</span>
      </div>
    </fieldset>
  </form>
  <TabPanel id="settings" v-model="tab" name="routing"><RoutingAdmin @available="routing = true" /></TabPanel>

  <dialog ref="dialog" aria-labelledby="shorten-title" @close="closed">
    <h1 id="shorten-title">{{ t('settings.deleteTitle') }}</h1>
    <p>{{ t('settings.deleteNote') }}</p>
    <ul><li v-for="item in deleted" :key="item.key">{{ t('settings.deleteItem', { name: categories[item.key as Category].name, from: item.from, to: item.to }) }}</li></ul>
    <form method="dialog">
      <button class="el-button" value="cancel" autofocus>{{ t('common.cancel') }}</button>
      <button class="el-button el-button--danger" value="save">{{ t('settings.confirm') }}</button>
    </form>
  </dialog>
</template>

<style scoped>
h3, legend { margin: 20px 0 4px; padding: 0; font-size: 15px; font-weight: 700; }
.grid, .targets { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(230px, 100%), 1fr)); gap: 12px 20px; align-items: start; }
.targets { grid-template-columns: repeat(auto-fit, minmax(min(160px, 100%), 1fr)); margin-bottom: 12px; }
.targets legend { margin-top: 0; }
.grid label, .targets label { margin: 0 0 8px; }
.hint { margin: 4px 0; color: var(--muted); font-size: 14px; }
.problem { margin: 0; color: var(--danger); font-size: 14px; }
.desk .check { display: flex; align-items: center; gap: 8px; margin: 10px 0; font-weight: 400; }
.check input { flex: none; width: 18px; height: 18px; }
.desk [aria-invalid=true] { border-color: var(--danger); }
/* Keep the focused matrix between the workbench header and the save bar. */
.scroll { overflow: auto; }
@media (min-width: 761px) {
  .scroll { max-height: 50dvh; scroll-margin-block: 12px; }
  thead th { position: sticky; top: 0; background: var(--soft); z-index: 1; }
}
table { width: 100%; border-collapse: collapse; font-size: 14px; }
th, td { padding: 6px 8px; border-bottom: 1px solid var(--line); text-align: center; }
th:first-child { text-align: left; white-space: nowrap; }
th .problem { display: block; font-weight: 400; }
td .check { justify-content: center; margin: 0; }
td .check span { display: none; }
@media (max-width: 760px) {
  table, tbody { display: block; }
  thead { position: absolute; clip-path: inset(50%); height: 1px; overflow: hidden; }
  tr { display: grid; grid-template-columns: 1fr 1fr; border-bottom: 1px solid var(--line); padding: 10px 0; }
  tr th { grid-column: 1 / -1; border: 0; }
  tr td { border: 0; padding: 4px 8px; }
  td .check { justify-content: flex-start; text-align: left; }
  td .check span { display: inline; }
}
.actions { position: sticky; bottom: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-top: 16px; padding: 12px 20px; border: 1px solid var(--line); border-radius: 12px; background: var(--panel); }
.actions .el-button { margin: 0; }
/* The pinned save bar must not cover the field that receives focus. */
:global(html:has(form .actions)) { scroll-padding-bottom: 10em; }
.messages { width: 100%; max-height: 30vh; overflow: auto; }
.messages p { margin: 0; }
.messages ul { margin: 4px 0; padding-left: 20px; }
:is(input, select, textarea) { scroll-margin-bottom: 120px; }
dialog { max-width: min(520px, calc(100vw - 32px)); padding: 24px; border: 1px solid var(--line); border-radius: var(--radius-lg); background: var(--panel); color: inherit; }
dialog:modal { overscroll-behavior: contain; }
dialog::backdrop { overflow: hidden; overscroll-behavior: contain; background: light-dark(#0b1722a6, #000a); }
dialog h1 { font-size: 20px; margin-bottom: 12px; }
dialog .el-button--danger { border-color: var(--danger); background: var(--danger); color: var(--panel); }
dialog form { display: flex; justify-content: flex-end; gap: 10px; }
</style>
