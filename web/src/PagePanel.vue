<script setup lang="ts">
import { computed, onUnmounted, shallowRef, watch } from 'vue'
import UiIcon from './UiIcon.vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { useSession } from './session'
import { useDetail } from './useDetail'
import type { PageRecord, Preview } from './routing'
import type { Incident } from './detail'

const props = defineProps<{ caseVersion: number; contact?: string; path: string; number: string; run: string; revision: number; incidents: Incident[] }>()
const session = useSession()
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
}, refused => { if (refused) { reason.value = ''; incident.value = '' } }, {409:'通報或班表已變更，請更新狀態後再核對。'})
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
const states = { pending:'待投遞', waiting:'待認領', claimed:'已認領', cancelled:'已撤銷', manual:'需人工接手' }
</script>

<template>
  <section class="paging" aria-label="值班通報">
    <div class="bar"><h2><UiIcon name="bell" /> 值班通報</h2><ElButton text :disabled="busy" aria-label="更新通報狀態" title="更新通報狀態" @click="reload()"><UiIcon name="refresh" /></ElButton></div>
    <p v-if="error" role="alert">{{ error }}</p><p v-if="notice" role="status">{{ notice }}</p>
    <template v-if="preview && data">
      <p v-if="data.pages.some(p => p.incidentId && p.state !== 'cancelled' && unresolved.some(i => i.id === p.incidentId))">此異常已有共用通報，請追蹤認領狀態，無須重送。</p>
      <template v-if="active">
        <strong class="recipient">{{ active.team }} · {{ states[active.state] }}</strong>
        <p v-if="active.sent">第 {{ active.level + 1 }} 級 · {{ active.received ? '已送達（已讀回條）' : '已送出，尚無已讀回條' }}</p>
        <ElButton v-if="engineering" :disabled="busy" type="primary" @click="change(active,'claim')">認領通報</ElButton>
        <template v-if="lead">
          <label>更正或撤銷理由<input v-model.trim="reason" maxlength="300"></label>
          <ElButton :disabled="!reason || busy" @click="change(active,'cancel')">撤銷通報並重新核對</ElButton>
        </template>
      </template>
      <p v-else-if="preview.manual">請由人工協調窗口接手。</p>
      <template v-else-if="staff && data.pages[0]?.state !== 'claimed'">
        <strong class="recipient">{{ preview.team }} · {{ preview.role }}</strong>
        <p class="sub">班表有效至 {{ new Date(preview.validUntil).toLocaleString('zh-TW') }}</p>
        <p class="message">站內訊息<br>{{ number }} 故障通報，請登入認領</p>
        <ol aria-label="通報時程">
          <li v-for="m in preview.minutes" :key="m">{{ m ? m+' 分' : '立即' }}</li>
        </ol>
        <p class="sub">未認領才逐級通知，案件承辦不變。</p>
        <label v-if="unresolved.length">共用異常<select v-model="incident"><option disabled value="">請選擇已核對的異常</option>
          <option v-for="item in unresolved" :key="item.id" :value="item.id">{{ item.title }}</option>
        </select></label>
        <ElButton v-if="contact && contact.length <= 300" :disabled="busy || !!reason" @click="reason = contact">帶入聯絡說明</ElButton>
        <label>通報理由<textarea v-model.trim="reason" rows="2" maxlength="300" placeholder="說明已核對的線索及需要協助的事項"></textarea></label>
        <ElButton type="primary" :disabled="busy || !reason || (unresolved.length > 0 && !incident) || preview.revision !== revision || preview.runId !== run" @click="confirm">確認通知值班人員</ElButton>
      </template>
      <p class="history" v-for="p in data.pages.filter(p=>p!==active)" :key="p.id">{{ p.team }} · {{ states[p.state] }}
        {{ p.claimedBy }} {{ new Date(p.claimedAt ?? p.confirmedAt).toLocaleString('zh-TW') }}
        <template v-if="p.sent && p.correct == null && session.user?.roles.includes('engineering_lead')">
          <ElButton :disabled="busy" @click="review(p,true)">裁定正確</ElButton>
          <ElButton :disabled="busy" @click="review(p,false)">裁定錯派</ElButton>
        </template>
        <span v-else-if="p.correct != null">{{ p.correct ? '已裁定正確' : '已裁定錯派' }}</span>
      </p>
    </template>
  </section>
</template>

<style scoped>
.paging { margin:0; min-width:0; font-size:14px; }
.bar,h2,ol { display:flex; align-items:center; gap:8px; flex-wrap:wrap; }
.bar { justify-content:space-between; margin-bottom:16px; padding-bottom:10px; border-bottom:1px solid var(--line); }
h2 { margin:0; }
.recipient { font-size:17px; }
.sub { margin:4px 0 14px; color:var(--muted); }
.message { padding:12px; border-radius:7px; background:var(--soft); }
.paging label { margin:14px 0; }
.paging :is(input,select,textarea) { display:block; margin-top:6px; width:100%; border:1px solid var(--field); background:var(--panel); color:inherit; font:inherit; font-weight:400; padding:9px; border-radius:7px; }
textarea { resize:vertical; }
ol { list-style:none; padding:0; margin:12px 0 6px; gap:6px; }
li { display:flex; align-items:center; gap:6px; font-weight:600; }
li:first-child { color:var(--accent); }
li+li:before { content:''; width:12px; border-top:1px solid var(--field); }
.history { display:flex; flex-wrap:wrap; gap:8px; }
.history span { color:var(--ok); font-weight:600; }
.el-button--primary { width:100%; }
</style>
