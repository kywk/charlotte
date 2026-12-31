<script setup lang="ts">
import { computed } from 'vue'
import { ElButton } from 'element-plus'
import { exact } from '../clock'
import { fields, type Investigation } from '../detail'
import { saidAll, t } from '../i18n'
import type { SupplementDraft } from './useSupplement'

const draft = defineModel<SupplementDraft>({ required: true })
const props = defineProps<{ busy: boolean; running: boolean; choosing: boolean; run?: Investigation; runId?: string }>()
const emit = defineEmits<{ submit: [] }>()
const candidates = computed(() => props.choosing ? props.run?.candidates ?? [] : [])
const prefixPattern = String.raw`(?:\S{6}|\S{8})`
</script>

<template>
  <section class="ds-panel">
    <h2 id="supplement" tabindex="-1">{{ t('supplement.title') }}</h2>
    <p v-if="run">{{ t('supplement.current', { n: run.run.revision }) }}</p>
    <form @submit.prevent="emit('submit')">
      <fieldset :disabled="busy || running">
        <label v-if="candidates.length">{{ t('supplement.candidate') }}
          <select v-model="draft.candidateId" @change="draft.previousRunId = runId || ''">
            <option value="">{{ t('supplement.cluesOnly') }}</option>
            <option v-for="(item, index) in candidates" :key="item.id" :value="item.id">
              {{ t('supplement.option', { n: index + 1, at: exact(item.at), seconds: item.offsetSeconds, basis: saidAll(item.basis, item.basisCodes).join(t('list.separator')) }) }}
            </option>
          </select>
        </label>
        <p v-if="draft.candidateId">{{ t('supplement.onlyCandidate') }}</p>
        <div v-else class="clues">
          <label v-for="(name, key) in fields" :key="key">{{ name }}
            <input v-model.trim="draft.clues[key]" :type="key === 'occurredAt' ? 'datetime-local' : 'text'"
              :pattern="key === 'tracePrefix' ? prefixPattern : undefined" />
          </label>
        </div>
        <label>{{ draft.candidateId ? t('supplement.confirmReason') : t('supplement.reason') }}<textarea v-model.trim="draft.reason" required /></label>
        <ElButton type="primary" native-type="submit" :disabled="busy || !draft.reason">{{ draft.candidateId ? t('supplement.confirm') : t('supplement.submit') }}</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
<style scoped>
.clues { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(160px, 100%), 1fr)); gap: 0 12px; align-items: end; }
.clues label { margin: 6px 0; min-width: 0; }
</style>
