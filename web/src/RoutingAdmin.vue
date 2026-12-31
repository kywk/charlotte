<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { ElButton } from 'element-plus'
import { json, HttpError } from './api'
import { t, useMessage } from './i18n'
import type { Directory } from './routing'

const emit = defineEmits<{ available: [] }>()
const data = ref<Directory>()
const busy = shallowRef(false)
const message = useMessage()
const schedule = shallowRef('')
const scheduleError = computed(() => {
  if (!schedule.value.trim()) return t('routing.error.json')
  try {
    const parsed = JSON.parse(schedule.value)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? '' : t('routing.error.object')
  } catch {
    return t('routing.error.syntax')
  }
})
const path = '/routing/'
async function read() {
  try {
    data.value = await json<Directory>(path+'directory')
    schedule.value = JSON.stringify(data.value.schedules)
    emit('available')
  } catch (e) {
    if (!(e instanceof HttpError && [403,404].includes(e.status))) message.value = () => t('routing.error.read')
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
    message.value = () => t('routing.saved', { what: (shifts?t('routing.shifts'):t('routing.rules')) })
  } catch (e) {
    message.value = () => e instanceof HttpError && [409,412].includes(e.status) ? t('routing.error.stale') : t('routing.error.invalid')
  } finally { busy.value = false }
}
const kinds = { get operation() { return t('routing.scope.operation') }, get service() { return t('routing.scope.service') }, get system() { return t('common.system') }, get fallback() { return t('routing.scope.fallback') } }
</script>

<template>
  <p v-if="message" role="status">{{ message }}</p>
  <section v-if="data" class="ds-panel routing">
    <div class="ds-panel-head"><h2>{{ t('routing.title', { n: data.version }) }}</h2></div>
    <p>{{ t('routing.hint') }}</p>
    <fieldset :disabled="busy">
      <legend>{{ t('routing.rules') }}</legend>
      <div v-for="(r,i) in data.rules" :key="i" class="row">
        <label>{{ t('routing.environment') }}<input v-model.trim="r.environment"></label>
        <label>{{ t('routing.scope') }}<select v-model="r.kind"><option v-for="(label,value) in kinds" :key="value" :value="value">{{ label }}</option></select></label>
        <label>{{ t('routing.key') }}<input v-model.trim="r.key" :placeholder="t('routing.keyHint')"></label>
        <label>{{ t('common.team') }}<input v-model.trim="r.team"></label>
        <label>{{ t('routing.start') }}<input v-model.trim="r.start"></label><label>{{ t('routing.end') }}<input v-model.trim="r.end"></label>
        <ElButton @click="data.rules.splice(i,1)">{{ t('routing.removeRule') }}</ElButton>
      </div>
      <label>{{ t('routing.escalation') }}<input v-model="schedule" :aria-invalid="!!scheduleError"></label>
      <p v-if="scheduleError" role="alert" class="err">{{ scheduleError }}</p>
      <ElButton @click="data.rules.push({environment:'',kind:'service',key:'',team:'',start:'',end:''})">{{ t('routing.addRule') }}</ElButton>
      <ElButton :disabled="!!scheduleError" @click="save(false)">{{ t('routing.saveRules') }}</ElButton>
    </fieldset>
    <fieldset :disabled="busy">
      <legend>{{ t('routing.shiftsTitle') }}</legend>
      <div v-for="(s,i) in data.shifts" :key="i" class="row">
        <label>{{ t('common.team') }}<input v-model.trim="s.team"></label><label>{{ t('routing.member') }}<input v-model.trim="s.member"></label>
        <label>{{ t('routing.level') }}<input v-model.number="s.level" type="number" min="0" max="7"></label>
        <label>{{ t('clue.timeZone') }}<input v-model.trim="s.zone"></label><label>{{ t('routing.start') }}<input v-model.trim="s.start"></label>
        <label>{{ t('routing.end') }}<input v-model.trim="s.end"></label><label><input v-model="s.substitute" type="checkbox">{{ t('routing.substitute') }}</label>
        <ElButton @click="data.shifts.splice(i,1)">{{ t('routing.removeShift') }}</ElButton>
      </div>
      <ElButton @click="data.shifts.push({team:'',member:'',level:0,zone:'Asia/Taipei',start:'',end:'',substitute:false})">{{ t('routing.addShift') }}</ElButton>
      <ElButton @click="save(true)">{{ t('routing.saveShifts') }}</ElButton>
    </fieldset>
    <ElButton @click="read">{{ t('routing.discard') }}</ElButton>
  </section>
</template>

<style scoped>
.routing legend { padding: 0; font-size: 15px; font-weight: 700; }
.row { display:grid; align-items:end; grid-template-columns:repeat(auto-fit,minmax(min(100%,12rem),1fr)); gap:10px; border-bottom:1px solid var(--line); padding-block:10px; }
.routing fieldset { margin-block:16px; }
.routing .err { margin: 4px 0 8px; color: var(--danger); font-size: 13px; }
</style>
