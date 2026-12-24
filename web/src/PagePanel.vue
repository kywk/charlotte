<script setup lang="ts">
import { computed, onUnmounted, shallowRef } from 'vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { useSession } from './session'
import { useDetail } from './useDetail'
import type { PageRecord, Preview } from './routing'
import type { Incident } from './detail'

const props = defineProps<{ path: string; number: string; run: string; revision: number; incidents: Incident[] }>()
const session = useSession()
const reason = shallowRef('')
const incident = shallowRef('')
const path = computed(() => props.path + '/pages')
const staff = computed(() => session.user?.roles.some(r => ['support','support_lead'].includes(r)))
const lead = computed(() => session.user?.roles.some(r => ['support_lead','engineering_lead'].includes(r)))
const engineering = computed(() => session.user?.roles.some(r => ['engineer','engineering_lead'].includes(r)))
const { data, busy, error, notice, save, reload } = useDetail(() => path.value + props.run + props.revision, async signal => {
  const [route, pages] = await Promise.all([json<Preview>(props.path + '/routing',{signal}),json<PageRecord[]>(path.value,{signal})])
  return { route, pages }
}, () => { reason.value = ''; incident.value = '' }, {409:'通報或班表已變更，請更新狀態後再核對。'})
const active = computed(() => data.value?.pages.find(p => ['pending','manual','waiting'].includes(p.state)))
const preview = computed(() => data.value?.route)
const timer = setInterval(() => {
  if (active.value && !document.hidden) void reload()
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
    <div class="bar"><h2>值班通報</h2><ElButton :disabled="busy" @click="reload()">更新通報狀態</ElButton></div>
    <p v-if="error" role="alert">{{ error }}</p><p v-if="notice" role="status">{{ notice }}</p>
    <template v-if="preview && data">
      <template v-if="active">
        <strong>{{ active.team }} · {{ states[active.state] }}</strong>
        <p v-if="active.sent">第 {{ active.level + 1 }} 級 · {{ active.received ? '已送達（已讀回條）' : '已送出，尚無已讀回條' }}</p>
        <ElButton v-if="engineering" :disabled="busy" type="primary" @click="change(active,'claim')">認領通報</ElButton>
        <template v-if="lead">
          <label>更正或撤銷理由<input v-model.trim="reason" maxlength="300"></label>
          <ElButton :disabled="!reason || busy" @click="change(active,'cancel')">撤銷通報並重新核對</ElButton>
        </template>
      </template>
      <p v-else-if="preview.manual">請由人工協調窗口接手。</p>
      <template v-else-if="staff && data.pages[0]?.state !== 'claimed'">
        <p>通知 {{ preview.team }} · {{ preview.role }}，班表有效至 {{ new Date(preview.validUntil).toLocaleString('zh-TW') }}</p>
        <p>站內訊息「{{ number }} 故障通報，請登入認領」</p>
        <p>確認後{{ preview.minutes.map(m => m ? '第 '+m+' 分鐘' : '立即').join('、') }}依序通知，認領後停止升級。案件承辦不變。</p>
        <label v-if="incidents.length">共用異常<select v-model="incident"><option value="">只通報本案</option>
          <option v-for="item in incidents.filter(i=>i.status!=='fixed')" :key="item.id" :value="item.id">{{ item.title }}</option>
        </select></label>
        <label>通報理由<input v-model.trim="reason" maxlength="300"></label>
        <ElButton type="primary" :disabled="busy || !reason || preview.revision !== revision || preview.runId !== run" @click="confirm">確認通知值班人員</ElButton>
      </template>
      <p v-for="p in data.pages.filter(p=>p!==active)" :key="p.id">{{ p.team }} · {{ states[p.state] }}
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
.paging { margin-block: 16px; border-inline-start: 4px solid var(--accent); }
.paging label { display: block; max-width: 36rem; margin-block: 12px; }
</style>
