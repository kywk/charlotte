<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { json, HttpError } from './api'
import type { Directory } from './routing'

const data = ref<Directory>()
const busy = shallowRef(false)
const message = shallowRef('')
const schedule = shallowRef('')
const scheduleError = computed(() => {
  if (!schedule.value.trim()) return '請輸入有效 JSON 格式。'
  try {
    const parsed = JSON.parse(schedule.value)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? '' : '須為優先級對應分鐘陣列的 JSON 物件。'
  } catch {
    return 'JSON 格式錯誤，請檢查引號、括號與逗號。'
  }
})
const path = '/routing/'
async function read() {
  try {
    data.value = await json<Directory>(path+'directory')
    schedule.value = JSON.stringify(data.value.schedules)
  } catch (e) {
    if (!(e instanceof HttpError && [403,404].includes(e.status))) message.value = '無法讀取責任目錄'
  }
}
onMounted(read)
async function save(shifts: boolean) {
  if (!data.value || busy.value) return
  busy.value = true
  try {
    const body = shifts ? { shifts: data.value.shifts } : { rules: data.value.rules, schedules: JSON.parse(schedule.value) }
    const result = await json<{version:number}>(path+(shifts?'rotations':'directory'), {
      method:'PUT', headers:{'If-Match':'"'+data.value.version+'"','Idempotency-Key':crypto.randomUUID()}, body:JSON.stringify(body),
    })
    data.value.version = result.version
    message.value = (shifts?'輪班':'責任規則')+'已儲存'
  } catch (e) {
    message.value = e instanceof HttpError && [409,412].includes(e.status) ? '版本已變更，請重新讀取並核對。' : '請核對成員資格、時間區間、重疊規則及升級分鐘。'
  } finally { busy.value = false }
}
const kinds = { operation:'API 操作', service:'服務', system:'系統', fallback:'協調窗口' }
</script>

<template>
  <p v-if="message" role="status">{{ message }}</p>
  <details v-if="data" class="routing">
    <summary>責任目錄與輪班 · 修訂 {{ data.version }}</summary>
    <p>時間請含時差，例如 2026-12-25T23:00:00+08:00。結束時刻不含在班內。</p>
    <fieldset :disabled="busy">
      <legend>責任規則</legend>
      <div v-for="(r,i) in data.rules" :key="i" class="row">
        <label>環境<input v-model.trim="r.environment"></label>
        <label>範圍<select v-model="r.kind"><option v-for="(label,value) in kinds" :key="value" :value="value">{{ label }}</option></select></label>
        <label>識別<input v-model.trim="r.key" placeholder="協調窗口請留空"></label>
        <label>團隊<input v-model.trim="r.team"></label>
        <label>開始<input v-model.trim="r.start"></label><label>結束<input v-model.trim="r.end"></label>
        <button type="button" @click="data.rules.splice(i,1)">移除規則</button>
      </div>
      <label>各優先級升級分鐘（JSON）<input v-model="schedule" :aria-invalid="!!scheduleError"></label>
      <p v-if="scheduleError" role="alert" class="err">{{ scheduleError }}</p>
      <button type="button" @click="data.rules.push({environment:'',kind:'service',key:'',team:'',start:'',end:''})">新增規則</button>
      <button type="button" :disabled="!!scheduleError" @click="save(false)">儲存責任規則</button>
    </fieldset>
    <fieldset :disabled="busy">
      <legend>輪班與代班</legend>
      <div v-for="(s,i) in data.shifts" :key="i" class="row">
        <label>團隊<input v-model.trim="s.team"></label><label>成員代碼<input v-model.trim="s.member"></label>
        <label>層級（0 起）<input v-model.number="s.level" type="number" min="0" max="7"></label>
        <label>時區<input v-model.trim="s.zone"></label><label>開始<input v-model.trim="s.start"></label>
        <label>結束<input v-model.trim="s.end"></label><label><input v-model="s.substitute" type="checkbox">代班</label>
        <button type="button" @click="data.shifts.splice(i,1)">移除輪班</button>
      </div>
      <button type="button" @click="data.shifts.push({team:'',member:'',level:0,zone:'Asia/Taipei',start:'',end:'',substitute:false})">新增輪班</button>
      <button type="button" @click="save(true)">儲存輪班</button>
    </fieldset>
    <button type="button" @click="read">捨棄未儲存內容並重讀</button>
  </details>
</template>

<style scoped>
.routing { padding: 14px; background: var(--panel); margin-bottom: 16px; }
.routing summary { cursor: pointer; font-weight: bold; }
.row { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,12rem),1fr)); gap:10px; border-bottom:1px solid var(--line); padding-block:10px; }
.routing fieldset { margin-block:16px; }
.routing button { color:inherit; background:var(--panel); border:1px solid var(--muted); border-radius:6px; padding:8px; margin:4px; cursor:pointer; }
.routing .err { margin: 4px 0 8px; color: var(--danger); font-size: 13px; }
</style>
