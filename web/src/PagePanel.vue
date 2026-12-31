<script setup lang="ts">
import { computed, onUnmounted, shallowRef, watch } from 'vue'
import UiIcon from './UiIcon.vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { useSession } from './session'
import { useDetail } from './useDetail'
import type { PageRecord, Preview } from './routing'
import { dateFormat, said, t } from './i18n'
import type { Incident } from './detail'

const props = defineProps<{ caseVersion: number; contact?: string; path: string; number: string; run: string; revision: number; incidents: Incident[] }>()
const session = useSession()
const format = dateFormat({ year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' })
const at = (value: string) => format(new Date(value))
const reason = shallowRef('')
const incident = shallowRef('')
const path = computed(() => props.path + '/pages')
const staff = computed(() => session.user?.roles.some(r => ['support','support_lead'].includes(r)))
const lead = computed(() => session.user?.roles.some(r => ['support_lead','engineering_lead'].includes(r)))
const engineering = computed(() => session.user?.roles.some(r => ['engineer','engineering_lead'].includes(r)))
// Claiming the case changes the preview token, but keeps the same investigation draft.
const investigation = computed(() => [path.value, props.run, props.revision].join('/'))
watch(investigation, () => { reason.value = ''; incident.value = unresolved.value.length === 1 ? unresolved.value[0].id : '' })
const { data, busy, error, notice, save, reload, refresh } = useDetail(() => investigation.value + '/' + props.caseVersion, async signal => {
  const [route, pages] = await Promise.all([json<Preview>(props.path + '/routing',{signal}),json<PageRecord[]>(path.value,{signal})])
  return { route, pages }
}, refused => { if (refused) { reason.value = ''; incident.value = '' } }, {get 409() { return t('page.error.changed') }})
const unresolved = computed(() => props.incidents.filter(i => i.status !== 'fixed'))
watch(unresolved, items => {
  if (!items.some(i => i.id === incident.value)) incident.value = items.length === 1 ? items[0].id : ''
}, { immediate: true })
const active = computed(() => data.value?.pages.find(p => ['pending','manual','waiting'].includes(p.state)))
const preview = computed(() => data.value?.route)
const timer = setInterval(() => {
  if (active.value && !document.hidden) void refresh()
}, 5000)
onUnmounted(() => clearInterval(timer))
function review(p: PageRecord, correct: boolean) {
  void save(path.value+'/'+encodeURIComponent(p.id)+'/review', {correct}, p.version, clear)
}
function clear() { reason.value = '' }
function confirm() {
  const r = preview.value
  if (!r || r.manual || r.runId !== props.run || r.revision !== props.revision) return
  void save(path.value, { token:r.token, reason:reason.value, incidentId:incident.value }, r.caseVersion, clear)
}
function change(p: PageRecord, action: 'claim'|'cancel') {
  void save(path.value+'/'+encodeURIComponent(p.id)+'/'+action, action==='claim' ? {} : {reason:reason.value}, p.version, clear)
}
const states = { get pending() { return t('page.state.pending') }, get waiting() { return t('page.state.waiting') }, get claimed() { return t('page.state.claimed') }, get cancelled() { return t('page.state.cancelled') }, get manual() { return t('page.state.manual') } }
</script>

<template>
  <section class="ds-panel paging" :aria-label="t('page.region')">
    <div class="ds-panel-head"><h2>{{ t('page.region') }}</h2><ElButton text :disabled="busy" :aria-label="t('page.refresh')" :title="t('page.refresh')" @click="reload()"><UiIcon name="refresh" /></ElButton></div>
    <p v-if="error" role="alert">{{ error }}</p><p v-if="notice" role="status">{{ notice }}</p>
    <template v-if="preview && data">
      <p v-if="data.pages.some(p => p.incidentId && p.state !== 'cancelled' && unresolved.some(i => i.id === p.incidentId))">{{ t('page.shared') }}</p>
      <template v-if="active">
        <strong class="recipient">{{ active.team }} · {{ states[active.state] }}</strong>
        <p v-if="active.sent">{{ t('page.level', { n: active.level + 1, state: active.received ? t('page.received') : t('page.sent') }) }}</p>
        <ElButton v-if="engineering" :disabled="busy" type="primary" @click="change(active,'claim')">{{ t('page.claim') }}</ElButton>
        <template v-if="lead">
          <label>{{ t('page.cancelReason') }}<input v-model.trim="reason" maxlength="300"></label>
          <ElButton :disabled="!reason || busy" @click="change(active,'cancel')">{{ t('page.cancel') }}</ElButton>
        </template>
      </template>
      <p v-else-if="preview.manual">{{ t('page.manual') }}</p>
      <template v-else-if="staff && data.pages[0]?.state !== 'claimed'">
        <strong class="recipient">{{ preview.team }} · {{ said(preview.role, preview.roleCode) }}</strong>
        <p class="sub">{{ t('page.validUntil', { at: at(preview.validUntil) }) }}</p>
        <p class="message">{{ t('page.message') }}<br>{{ number }} 故障通報，請登入認領</p>
        <ol :aria-label="t('page.schedule')">
          <li v-for="m in preview.minutes" :key="m">{{ m ? t('time.minutes', { n: m }) : t('page.now') }}</li>
        </ol>
        <p class="sub">{{ t('page.escalation') }}</p>
        <label v-if="unresolved.length">{{ t('page.incident') }}<select v-model="incident"><option disabled value="">{{ t('page.chooseIncident') }}</option>
          <option v-for="item in unresolved" :key="item.id" :value="item.id">{{ item.title }}</option>
        </select></label>
        <ElButton v-if="contact && contact.length <= 300" :disabled="busy || !!reason" @click="reason = contact">{{ t('page.useContact') }}</ElButton>
        <label>{{ t('page.reason') }}<textarea v-model.trim="reason" rows="2" maxlength="300" :placeholder="t('page.reasonHint')"></textarea></label>
        <ElButton type="primary" :disabled="busy || !reason || (unresolved.length > 0 && !incident) || preview.revision !== revision || preview.runId !== run" @click="confirm">{{ t('page.submit') }}</ElButton>
      </template>
      <p class="history" v-for="p in data.pages.filter(p=>p!==active)" :key="p.id">{{ p.team }} · {{ states[p.state] }}
        {{ p.claimedBy }} {{ at(p.claimedAt ?? p.confirmedAt) }}
        <template v-if="p.sent && p.correct == null && session.user?.roles.includes('engineering_lead')">
          <ElButton :disabled="busy" @click="review(p,true)">{{ t('page.correct') }}</ElButton>
          <ElButton :disabled="busy" @click="review(p,false)">{{ t('page.wrong') }}</ElButton>
        </template>
        <span v-else-if="p.correct != null">{{ p.correct ? t('page.isCorrect') : t('page.isWrong') }}</span>
      </p>
    </template>
  </section>
</template>

<style scoped>
.paging { font-size:14px; }
ol { display:flex; align-items:center; gap:8px; flex-wrap:wrap; }
.recipient { font-size:15px; }
.sub { margin:4px 0 14px; color:var(--muted); }
.message { padding:12px; border-radius:8px; background:var(--soft); }
.paging label { margin:14px 0; }
.paging :is(input,select,textarea) { display:block; margin-top:6px; width:100%; border:1px solid var(--field); background-color:var(--panel); color:inherit; font:inherit; font-weight:400; padding-block:6px; padding-left:10px; min-height:36px; border-radius:8px; }
textarea { resize:vertical; }
ol { list-style:none; padding:0; margin:12px 0 6px; gap:6px; }
li { display:flex; align-items:center; gap:6px; font-weight:600; }
li:first-child { color:var(--accent); }
li+li:before { content:''; width:12px; border-top:1px solid var(--field); }
.history { display:flex; flex-wrap:wrap; gap:8px; }
.history span { color:var(--ok); font-weight:600; }
.el-button--primary { width:100%; }
</style>
