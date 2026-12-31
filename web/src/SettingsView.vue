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
    400: '有欄位不符合規則，輸入內容已保留。請核對後再儲存。',
    invalid_calendar: '工作日曆或期限目標不符合規則，輸入內容已保留。單一目標不可超過 52 週的工作時間。',
    destination_not_authorized: '有通知目的地尚未獲部署端核准，輸入內容已保留。請取消該目的地後再儲存。',
    knowledge_not_authorized: '這個向量模型尚未獲部署端核准，輸入內容已保留。',
    retention_not_authorized: '有保存天數不在部署端核准的範圍內，輸入內容已保留。請依各欄位的範圍修正。',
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
  return value === '' || value === undefined ? '未設定' : value === true ? '開啟' : value === false ? '關閉' : String(value).replaceAll('\n', '、')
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
  { key: 'maxCalls', name: '查詢次數上限', max: 128 },
  { key: 'maxRounds', name: '補查輪數上限', max: 10 },
  { key: 'totalSeconds', name: '查詢總時限（秒）', max: 20 },
]
</script>

<template>
  <div class="ds-head">
    <h1 class="ds-title">站點設定</h1>
    <div class="ds-actions"><ElButton :disabled="busy" @click="reload()">重新載入</ElButton></div>
  </div>
  <TabList v-if="form" id="settings" v-model="tab" :label="t('settings.tabs')" :tabs="tabs" />
  <p v-if="error && !form" role="alert">{{ error }}</p>
  <p v-if="busy && !form" role="status">正在載入設定…</p>
  <form v-if="form" v-show="tab !== 'routing' || dirty.length || busy" ref="formElement" class="desk" autocomplete="off" @submit.prevent="submit" @invalid.capture="reveal">
    <fieldset :disabled="busy">
      <TabPanel id="settings" v-model="tab" name="calendar"><section class="ds-panel" aria-labelledby="calendar">
        <h2 id="calendar">工作日曆</h2>
        <p class="hint">期限只計算工作時間。變更只套用到之後受理或重開的案件。</p>
        <div class="grid">
          <label>時區<input :value="form.timeZone" required placeholder="Asia/Taipei" :aria-invalid="!!invalid.timeZone"
            aria-describedby="timeZone-error" @input="set('timeZone', $event)"></label>
        </div>
        <p id="timeZone-error" class="problem">{{ invalid.timeZone }}</p>
        <h3>每週工作時段</h3>
        <p id="slot-hint" class="hint">多個時段以逗號分隔，例如 09:00-12:00, 13:00-18:00。留白表示休息，全天為 00:00-24:00。</p>
        <div class="grid">
          <div v-for="(name, day) in days" :key="day">
            <label>{{ name }}<input :value="form['slot.' + day]" placeholder="休息" :aria-invalid="!!invalid['slot.' + day]"
              :aria-describedby="'slot-hint slot-error-' + day" @input="set('slot.' + day, $event)"></label>
            <p :id="'slot-error-' + day" class="problem">{{ invalid['slot.' + day] }}</p>
          </div>
        </div>
        <label>假日（每行一個日期）<textarea :value="String(form.holidays)" rows="4" placeholder="2027-01-01" :aria-invalid="!!invalid.holidays"
          aria-describedby="holidays-error" @input="set('holidays', $event)" /></label>
        <p id="holidays-error" class="problem">{{ invalid.holidays }}</p>
        <label class="check"><input type="checkbox" :checked="!!form.pause" @change="set('pause', $event)"> 等待報案人補件時暫停計時</label>
      </section></TabPanel>

      <TabPanel id="settings" v-model="tab" name="targets"><section class="ds-panel" aria-labelledby="targets">
        <h2 id="targets">期限目標與提醒</h2>
        <div class="targets">
          <fieldset v-for="p in priorities" :key="p">
            <legend>{{ p }}</legend>
            <label>首次回應（分鐘）<input type="number" min="0" step="1" required :value="form['first.' + p]" @input="set('first.' + p, $event)"></label>
            <label>處理（分鐘）<input type="number" min="0" step="1" required :value="form['resolve.' + p]" @input="set('resolve.' + p, $event)"></label>
          </fieldset>
        </div>
        <div class="grid">
          <label>期限前幾分鐘提醒<input type="number" min="1" max="1440" step="1" required :value="form.remindMinutes" @input="set('remindMinutes', $event)"></label>
        </div>
      </section></TabPanel>

      <TabPanel id="settings" v-model="tab" name="transitions"><section class="ds-panel" aria-labelledby="transitions">
        <h2 id="transitions">案件狀態轉移</h2>
        <p class="hint">在原有權限之外再收緊。取消勾選的角色不能進行該轉移，具有多個角色的人只要一個符合即可。</p>
        <div class="scroll" tabindex="0" role="region" aria-labelledby="transitions">
          <table>
            <thead><tr><th scope="col">轉移</th><th v-for="(name, role) in roles" :key="role" scope="col">{{ name }}</th><th scope="col">須填理由</th></tr></thead>
            <tbody>
              <tr v-for="move in moves" :key="move">
                <th scope="row">{{ moveName(move) }}<span v-if="nobody(move)" class="problem">沒有角色可以進行</span></th>
                <td v-for="(name, role) in roles" :key="role"><label class="check"><input type="checkbox" :checked="!!form['role.' + move + '.' + role]"
                  :aria-label="moveName(move) + '，' + name" @change="set('role.' + move + '.' + role, $event)"><span aria-hidden="true">{{ name }}</span></label></td>
                <td><label class="check"><input type="checkbox" :checked="!!form['reason.' + move]" :aria-label="moveName(move) + '，須填理由'"
                  @change="set('reason.' + move, $event)"><span aria-hidden="true">須填理由</span></label></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section></TabPanel>

      <TabPanel id="settings" v-model="tab" name="limits"><section class="ds-panel" aria-labelledby="limits">
        <h2 id="limits">日誌查詢限制</h2>
        <div class="grid">
          <div>
            <label>事發前後的時間窗（分鐘）<input :value="form.windowsMinutes" placeholder="5, 15, 30" :aria-invalid="!!invalid.windowsMinutes"
              aria-describedby="windows-hint windows-error" @input="set('windowsMinutes', $event)"></label>
            <p id="windows-hint" class="hint">查不到時依序擴大。</p>
            <p id="windows-error" class="problem">{{ invalid.windowsMinutes }}</p>
          </div>
          <label v-for="item in limits" :key="item.key">{{ item.name }}<input type="number" min="1" :max="item.max" step="1" required
            :value="form[item.key]" @input="set(item.key, $event)"></label>
        </div>
      </section></TabPanel>

      <template v-if="approved">
        <TabPanel id="settings" v-model="tab" name="outbound"><section class="ds-panel" aria-labelledby="outbound">
          <h2 id="outbound">外部服務</h2>
          <p class="hint">只能選用部署端核准的項目。分析管道另在<RouterLink to="/analysis-provider">分析管道</RouterLink>設定。</p>
          <fieldset>
            <legend>通知目的地</legend>
            <p class="hint">站內通知一律保留，勾選的目的地會另外收到一份。</p>
            <p v-if="!destinations.length">部署端尚未核准任何通知目的地。</p>
            <label v-for="item in destinations" :key="item.key" class="check">
              <input type="checkbox" :checked="!!form[item.key]" @change="set(item.key, $event)">
              {{ item.id }}（{{ item.kind ?? '核准已撤回，不會送出' }}）
            </label>
          </fieldset>
          <fieldset>
            <legend>附件辨識</legend>
            <p v-if="!approved.recognition.length">部署端尚未核准辨識服務，附件內容須由人員輸入。</p>
            <p v-else class="hint">可用服務：<template v-for="(site, i) in approved.recognition" :key="site.id">{{ i ? '、' : '' }}{{ site.id }}（{{ site.external ? '外部，每次須經上傳者同意' : '站內' }}）</template></p>
            <label v-if="approved.recognition.length || base.recognitionEnabled" class="check">
              <input type="checkbox" :checked="!!form.recognitionEnabled" @change="set('recognitionEnabled', $event)"> 允許辨識附件內容</label>
          </fieldset>
          <div class="grid">
            <label>歷史案例的向量模型<select :value="form.knowledgeRef" @change="set('knowledgeRef', $event)">
              <option value="">不使用，只比對文字</option>
              <option v-for="id in models" :key="id">{{ id }}</option>
              <option v-if="base.knowledgeRef && !models.includes(String(base.knowledgeRef))" :value="base.knowledgeRef">{{ base.knowledgeRef }}（核准已撤回）</option>
            </select></label>
          </div>
        </section></TabPanel>

        <TabPanel id="settings" v-model="tab" name="retention"><section class="ds-panel" aria-labelledby="retention">
          <h2 id="retention">資料保存天數</h2>
          <p class="hint">超過天數的資料會自動刪除，無法復原。留白的類別不會刪除。</p>
          <div class="grid">
            <div v-for="(item, key) in categories" :key="key">
              <label>{{ item.name }}<input type="number" step="1" :min="grant(key)?.minDays" :max="grant(key)?.maxDays" placeholder="待設定"
                :disabled="!grant(key) && base['retention.' + key] === ''" :value="form['retention.' + key]" :aria-describedby="'retention-' + key"
                @input="set('retention.' + key, $event)"></label>
              <p :id="'retention-' + key" class="hint">
                <template v-if="form['retention.' + key] === ''">待設定，不會刪除資料。</template>
                <template v-else>自{{ item.from }}起算。</template>
                <template v-if="grant(key)">核准範圍 {{ grant(key)!.minDays }} 至 {{ grant(key)!.maxDays }} 天。</template>
                <template v-else-if="base['retention.' + key] === ''">部署端尚未核准。</template>
                <template v-else>核准已撤回，目前不會刪除。請清空後再儲存。</template>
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
            <p>下列欄位已被其他人修改。你的輸入仍保留，儲存後會取代目前的值：</p>
            <ul><li v-for="key in conflicts" :key="key">{{ nameOf(key) }}，目前為 {{ shown(base[key]) }}</li></ul>
          </div>
        </div>
        <ElButton type="primary" native-type="submit" :disabled="!data || !dirty.length" :loading="busy">儲存變更</ElButton>
        <ElButton v-if="dirty.length" @click="discard">捨棄修改</ElButton>
        <span>{{ dirty.length ? '已修改 ' + dirty.length + ' 個欄位' : '沒有未儲存的變更' }}</span>
      </div>
    </fieldset>
  </form>
  <TabPanel id="settings" v-model="tab" name="routing"><RoutingAdmin @available="routing = true" /></TabPanel>

  <dialog ref="dialog" aria-labelledby="shorten-title" @close="closed">
    <h1 id="shorten-title">儲存後會刪除過期資料</h1>
    <p>下列類別超過新天數的資料會永久刪除，無法復原：</p>
    <ul><li v-for="item in deleted" :key="item.key">{{ categories[item.key as Category].name }}：{{ item.from }} → {{ item.to }}</li></ul>
    <form method="dialog">
      <button class="el-button" value="cancel" autofocus>取消</button>
      <button class="el-button el-button--danger" value="save">確認並儲存</button>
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
  td .check { justify-content: flex-start; }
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
