import type { Choice, Member, Session } from './api'
import type { Draft, Receipt, Summary } from './desk'
import type { CaseDetail, Incident, Investigation } from './detail'
import type { FaultGraph } from './fault'
import type { Article } from './knowledge'
import type { MetricPage } from './metrics'
import type { Audit, Delivery, Notice } from './ops'
import type { PolicyView } from './policy'
import type { PageRecord, Preview } from './routing'

const SESSION_KEY = 'charlotte.demo.session'

interface DemoIdentity {
  key: string
  session: Session
}

const IDENTITIES: DemoIdentity[] = [
  {
    key: 'support',
    session: {
      tenantId: 'demo-tenant',
      userId: 'support.agent',
      roles: ['support'],
      teamIds: ['support-1'],
      permissions: ['cases:read', 'cases:write', 'knowledge:propose'],
    },
  },
  {
    key: 'support_lead',
    session: {
      tenantId: 'demo-tenant',
      userId: 'support.lead',
      roles: ['support', 'support_lead'],
      teamIds: ['support-1'],
      permissions: ['cases:read', 'cases:write', 'cases:assign', 'metrics:read', 'knowledge:propose'],
    },
  },
  {
    key: 'engineer',
    session: {
      tenantId: 'demo-tenant',
      userId: 'eng.oncall',
      roles: ['engineer', 'engineering_lead', 'reviewer'],
      teamIds: ['identity-team', 'platform-ops'],
      permissions: ['cases:read', 'cases:write', 'cases:assign', 'metrics:read', 'knowledge:review'],
    },
  },
  {
    key: 'admin',
    session: {
      tenantId: 'demo-tenant',
      userId: 'sys.admin',
      roles: ['admin', 'support_lead', 'engineering_lead', 'reviewer'],
      teamIds: ['support-1', 'identity-team', 'platform-ops'],
      permissions: ['cases:read', 'cases:write', 'cases:assign', 'metrics:read', 'knowledge:review', 'members:manage', 'audit:read'],
    },
  },
]

const SYSTEMS: Choice[] = [
  { id: 'online-apply', name: '線上申請系統' },
  { id: 'member-portal', name: '會員查詢入口' },
  { id: 'payment-gw', name: '帳務付款閘道' },
]

const TEAMS: Choice[] = [
  { id: 'support-1', name: '客服一組' },
  { id: 'identity-team', name: '驗證團隊' },
  { id: 'platform-ops', name: '平台維運組' },
]

const now = Date.now()
const isoOffset = (minutes: number) => new Date(now + minutes * 60000).toISOString()

interface DemoCaseStore {
  summary: Summary
  detail: CaseDetail
  investigation?: Investigation
  faultGraph?: FaultGraph
  routing?: Preview
  pages: PageRecord[]
}

function createInitialState() {
  const cases: DemoCaseStore[] = [
    {
      summary: {
        id: 'case-1042',
        number: 'CS-1042',
        version: 3,
        summary: '申請送出失敗，未收到案號（E-17）',
        priority: 'P2',
        status: 'working',
        progress: 'completed',
        ownerId: 'support.agent',
        teamId: 'support-1',
        firstReplyDue: isoOffset(18),
        resolutionDue: isoOffset(195),
      },
      detail: {
        record: {
          id: 'case-1042',
          version: 3,
          number: 'CS-1042',
          summary: '申請送出失敗，未收到案號（E-17）',
          priority: 'P2',
          status: 'working',
          progress: 'completed',
          receivedAt: isoOffset(-34),
          updatedAt: isoOffset(-4),
          ownerId: 'support.agent',
          teamId: 'support-1',
          systemId: 'online-apply',
          runId: 'run-1042-1',
          firstReplyDue: isoOffset(18),
          resolutionDue: isoOffset(195),
        },
        intake: {
          description: '使用者按下送出申請後畫面顯示錯誤 E-17，未收到申請案號。',
          contact: '林小姐 · #4821',
          clues: {
            tracePrefix: 'ab12cd',
            traceId: 'ab12cd90ef112233',
            errorCode: 'E-17',
            occurredAt: isoOffset(-36),
            screen: '申請確認送出頁',
          },
        },
        events: [
          { at: isoOffset(-34), actorId: 'support.agent', action: 'received', to: 'new', note: '已受理並觸發授權日誌查詢' },
          { at: isoOffset(-29), actorId: 'support.agent', action: 'claim', from: 'new', to: 'working', note: '客服一組接手核對' },
        ],
        nextStep: '請核對呼叫經過與値班窗口，確認後送出站內故障通報。', nextStepCode: 'next_completed',
        allowedActions: ['reply', 'note', 'request_clues', 'resolve'],
        incidentIds: ['inc-101'],
        attachments: [],
        assessment: {
          summary: '申請系統呼叫身分驗證時發生 ERR_KEY_EXPIRED 錯誤，導致入件中止並回傳 E-17。',
          preliminary: true,
          aiAssisted: true,
          possibleSystem: '身分驗證',
          nextSteps: ['請驗證團隊核對驗章金鑰狀態與申請是否重複入件', '確認修復後以新操作追蹤碼重測'],
          suggestedReply: '我們已記錄您的申請失敗狀況並正由技術團隊核對驗證服務，暫時請勿重複送出，確認後將立即通知您結果。',
        },
      },
      investigation: {
        run: { id: 'run-1042-1', caseId: 'case-1042', revision: 1, progress: 'completed' },
        providerState: 'completed',
        selectedId: 'cand-1',
        assessment: {
          summary: '身分驗證驗章金鑰過期導致入件失敗（高信心）',
          preliminary: true,
          aiAssisted: true,
          possibleSystem: '身分驗證',
          nextSteps: ['請驗證團隊核對驗章金鑰狀態與申請是否重複入件'],
          suggestedReply: '我們已記錄您的申請失敗狀況並正由技術團隊核對驗證服務，確認後將立即通知您結果。',
        },
        candidates: [
          { id: 'cand-1', at: isoOffset(-36), offsetSeconds: 2, basis: ['tracePrefix ab12cd', 'errorCode E-17'] },
        ],
        coverage: [
          {
            phase: 'candidate_search',
            coverage: 'complete',
            candidateCount: 1,
            canAutoSelect: true,
            sources: [{ sourceId: 'elk-prod-a', status: 'complete', hits: 3, elapsedMs: 142, from: isoOffset(-46), to: isoOffset(-26) }],
          },
          {
            phase: 'downstream',
            coverage: 'complete',
            candidateCount: 1,
            canAutoSelect: true,
            sources: [{ sourceId: 'elk-prod-a', status: 'complete', hits: 6, elapsedMs: 185, from: isoOffset(-40), to: isoOffset(-30) }],
          },
        ],
        evidence: [
          {
            id: 'ev-gw',
            kind: 'event',
            service: '線上入口',
            summary: 'POST /submit 收到下游錯誤 502，對使用者回傳 E-17。',
            at: isoOffset(-36),
            outcome: 'error',
            location: { service: '線上入口', commit: '9c41a2b', snapshotRef: 'v2.14.0', digest: 'sha256:9c41a2b', file: 'gateway/handler/submit.go', line: 88, symbol: 'HandleSubmit' },
          },
          {
            id: 'ev-app',
            kind: 'event',
            service: '申請系統',
            summary: 'CreateApplication 呼叫身分驗證失敗後中止寫入並轉傳錯誤。',
            at: isoOffset(-36),
            outcome: 'error',
            location: { service: '申請系統', commit: '51e8d0f', snapshotRef: 'v4.8.2', digest: 'sha256:51e8d0f', file: 'application/service/create.go', line: 142, symbol: 'Create' },
          },
          {
            id: 'ev-auth',
            kind: 'event',
            service: '身分驗證',
            summary: 'VerifySessionToken 檢核時發生 ERR_KEY_EXPIRED 驗章金鑰過期例外。',
            at: isoOffset(-36),
            outcome: 'error',
            location: { service: '身分驗證', commit: '7a2f19c', snapshotRef: 'v3.5.1', digest: 'sha256:7a2f19c', file: 'identity/token/verify.go', line: 64, symbol: 'VerifySessionToken' },
          },
        ],
        gaps: ['尚須人工確認該時段是否有半成品申請資料寫入資料庫'], gapCodes: [{ code: 'gap_check_chain' }],
        analysis: {
          summary: '身分驗證服務驗章金鑰過期造成上游申請入件失敗（高信心）。',
          facts: [
            { statement: '線上入口於 14:03 回傳 502 E-17', evidenceIds: ['ev-gw'] },
            { statement: '身分驗證於 VerifySessionToken 拋出 ERR_KEY_EXPIRED', evidenceIds: ['ev-auth'] },
          ],
          hypotheses: [
            {
              cause: '身分驗證驗章金鑰已過期未輪替',
              suspectedSystem: '身分驗證',
              confidence: '高',
              basis: '直接觀測到 VerifySessionToken 回傳 ERR_KEY_EXPIRED 並向申請系統及入口傳播',
              support: ['ev-auth', 'ev-app'],
              against: [],
              counterpoint: '需核對其他同時間入件案是否同樣失敗',
            },
          ],
          gaps: ['待確認資料庫無重複草稿入件'],
          nextSteps: ['由驗證團隊檢查金鑰輪替與快取狀態'],
          suggestedReply: '目前正由值班工程師查證驗證金鑰狀態，確認後將第一時間協助補辦或通知結果。',
        },
        nextStep: '核對呼叫路徑與班表後通知驗證團隊值班人員。', nextStepCode: 'next_completed',
        repair: {
          canRetest: true,
          status: 'not_started',
          baselineRunId: 'run-1042-1',
          baselineRound: 1,
          predictedSystem: '身分驗證',
          hypothesis: '驗章金鑰過期',
        },
      },
      faultGraph: {
        supportPath: ['線上入口', '申請系統', '身分驗證'],
        runId: 'run-1042-1',
        revision: 1,
        gaps: [],
        coverage: [],
        nodes: [
          {
            id: 'n-gw',
            service: '線上入口',
            operationId: 'POST /submit',
            role: 'report',
            outcome: 'error',
            statusCode: '502',
            errorCode: 'E-17',
            version: 'v2.14.0',
            startedAt: isoOffset(-36),
            endedAt: isoOffset(-36),
            evidenceIds: ['ev-gw'],
          },
          {
            id: 'n-app',
            service: '申請系統',
            operationId: 'CreateApplication',
            role: 'relay',
            outcome: 'error',
            statusCode: '500',
            errorCode: 'E-17',
            version: 'v4.8.2',
            startedAt: isoOffset(-36),
            endedAt: isoOffset(-36),
            evidenceIds: ['ev-app'],
          },
          {
            id: 'n-auth',
            service: '身分驗證',
            operationId: 'VerifySessionToken',
            role: 'suspect',
            outcome: 'error',
            statusCode: '500',
            errorCode: 'ERR_KEY_EXPIRED',
            version: 'v3.5.1',
            startedAt: isoOffset(-36),
            endedAt: isoOffset(-36),
            evidenceIds: ['ev-auth'],
          },
        ],
        edges: [
          { from: 'n-gw', to: 'n-app', kind: 'call', basis: 'trace ab12cd', evidenceIds: ['ev-gw'] },
          { from: 'n-app', to: 'n-auth', kind: 'call', basis: 'trace ab12cd', evidenceIds: ['ev-app'] },
          { from: 'n-auth', to: 'n-app', kind: 'propagation', basis: 'ERR_KEY_EXPIRED', evidenceIds: ['ev-auth'] },
          { from: 'n-app', to: 'n-gw', kind: 'propagation', basis: 'E-17', evidenceIds: ['ev-app'] },
        ],
        candidates: [
          {
            targetAttemptId: 'n-auth',
            role: 'suspect',
            confidence: 'high',
            ruleVersion: 'v1',
            support: ['ev-auth', 'ev-app'],
            against: [],
          },
        ],
      },
      routing: {
        runId: 'run-1042-1',
        revision: 1,
        version: 1,
        caseVersion: 3,
        target: 'identity-team',
        team: '驗證團隊',
        role: '主值班', roleCode: 'role_duty',
        validUntil: isoOffset(360),
        minutes: [0, 10, 20],
        manual: false,
        token: 'demo-route-token-1042',
      },
      pages: [],
    },
    {
      summary: {
        id: 'case-1041',
        number: 'CS-1041',
        version: 2,
        summary: '會員查詢頁逾時，等待驗證回應',
        priority: 'P1',
        status: 'working',
        progress: 'awaiting_candidate',
        ownerId: 'eng.oncall',
        teamId: 'identity-team',
        firstReplyDue: isoOffset(-12),
        resolutionDue: isoOffset(45),
      },
      detail: {
        record: {
          id: 'case-1041',
          version: 2,
          number: 'CS-1041',
          summary: '會員查詢頁逾時，等待驗證回應',
          priority: 'P1',
          status: 'working',
          progress: 'awaiting_candidate',
          receivedAt: isoOffset(-55),
          updatedAt: isoOffset(-10),
          ownerId: 'eng.oncall',
          teamId: 'identity-team',
          systemId: 'member-portal',
          runId: 'run-1041-1',
          firstReplyDue: isoOffset(-12),
          resolutionDue: isoOffset(45),
        },
        intake: {
          description: '查詢個人案件列表時等待超過 15 秒後顯示逾時。',
          clues: { errorCode: '504', occurredAt: isoOffset(-58) },
        },
        events: [
          { at: isoOffset(-55), actorId: 'support.lead', action: 'received', to: 'new', note: '緊急案件受理' },
          { at: isoOffset(-48), actorId: 'eng.oncall', action: 'claim', from: 'new', to: 'working', note: '工程師接手' },
        ],
        nextStep: '僅有逾時線索，有多個吻合操作候選，請人工確認。', nextStepCode: 'next_awaiting_candidate',
        allowedActions: ['reply', 'note', 'resolve'],
        incidentIds: [],
        attachments: [],
      },
      investigation: {
        run: { id: 'run-1041-1', caseId: 'case-1041', revision: 1, progress: 'awaiting_candidate' },
        providerState: 'completed',
        candidates: [
          { id: 'c1', at: isoOffset(-58), offsetSeconds: 4, basis: ['會員查詢入口 GET /profile'] },
          { id: 'c2', at: isoOffset(-57), offsetSeconds: 18, basis: ['會員查詢入口 GET /orders'] },
        ],
        coverage: [
          {
            phase: 'candidate_search',
            coverage: 'partial',
            candidateCount: 2,
            canAutoSelect: false,
            sources: [{ sourceId: 'elk-prod-a', status: 'timeout', hits: 2, from: isoOffset(-68), to: isoOffset(-48) }],
          },
        ],
        gaps: ['日誌來源部分逾時且有兩筆同分候選，回退人工確認'], gapCodes: [{ code: 'gap_entry_incomplete' }],
        nextStep: '請選擇與來電者操作吻合之候選事件。', nextStepCode: 'next_awaiting_candidate',
      },
      pages: [],
    },
    {
      summary: {
        id: 'case-1040',
        number: 'CS-1040',
        version: 1,
        summary: '補件附件上傳失敗（錯誤碼 E-17）',
        priority: 'P3',
        status: 'new',
        progress: 'searching',
        teamId: 'support-1',
        firstReplyDue: isoOffset(42),
        resolutionDue: isoOffset(420),
      },
      detail: {
        record: {
          id: 'case-1040',
          version: 1,
          number: 'CS-1040',
          summary: '補件附件上傳失敗（錯誤碼 E-17）',
          priority: 'P3',
          status: 'new',
          progress: 'searching',
          receivedAt: isoOffset(-8),
          updatedAt: isoOffset(-8),
          teamId: 'support-1',
          systemId: 'online-apply',
          firstReplyDue: isoOffset(42),
          resolutionDue: isoOffset(420),
        },
        intake: {
          description: '補件上傳 PDF 時出現 E-17 錯誤訊息。',
          clues: { errorCode: 'E-17' },
        },
        events: [{ at: isoOffset(-8), actorId: 'support.agent', action: 'received', to: 'new' }],
        nextStep: '系統正在查詢授權日誌中。', nextStepCode: 'next_searching',
        allowedActions: ['claim', 'note', 'request_clues'],
        attachments: [],
      },
      pages: [],
    },
    {
      summary: {
        id: 'case-1039',
        number: 'CS-1039',
        version: 4,
        summary: '付款完成後狀態頁延遲更新（已解決）',
        priority: 'P2',
        status: 'resolved',
        progress: 'completed',
        ownerId: 'support.agent',
        teamId: 'support-1',
      },
      detail: {
        record: {
          id: 'case-1039',
          version: 4,
          number: 'CS-1039',
          summary: '付款完成後狀態頁延遲更新（已解決）',
          priority: 'P2',
          status: 'resolved',
          progress: 'completed',
          receivedAt: isoOffset(-240),
          updatedAt: isoOffset(-30),
          ownerId: 'support.agent',
          teamId: 'support-1',
          systemId: 'payment-gw',
        },
        intake: { description: '付款成功後重新整理頁面才顯示已入帳。' },
        events: [
          { at: isoOffset(-240), actorId: 'support.agent', action: 'received', to: 'new' },
          { at: isoOffset(-30), actorId: 'support.agent', action: 'resolve', from: 'working', to: 'resolved', note: '已重測確認即時同步恢復' },
        ],
        nextStep: '可提出案例至知識庫或等待確認後結案。', nextStepCode: 'next_resolved',
        allowedActions: ['close', 'reopen', 'note'],
        attachments: [],
      },
      pages: [],
    },
  ]

  const incidents: Incident[] = [
    {
      id: 'inc-101',
      version: 2,
      title: '身分驗證驗章金鑰過期導致入件失敗',
      status: 'investigating',
      caseIds: ['case-1042'],
      description: '14:00 起部分驗章節點仍快取舊金鑰，影響線上申請與附件上傳。',
      cause: '金鑰輪替通知未送達部分驗證執行個體',
      progress: '值班工程師正在重新載入金鑰設定並確認無重複入件',
      suggestedReply: '目前正進行驗證服務金鑰更新，預計恢復後將協助確認申請狀態。',
    },
  ]

  const articles: Article[] = [
    {
      id: 'kb-1',
      version: 1,
      status: 'approved',
      title: '驗證金鑰輪替延遲導致 E-17 查證步驟',
      symptoms: '線上申請或上傳補件回傳 E-17，身分驗證記錄 ERR_KEY_EXPIRED。',
      confirmedCause: '驗證節點本地快取未及時更新新金鑰。',
      solution: '重載驗證節點設定並請客服以新追蹤碼重測入件操作。',
      audiences: ['support-1', 'identity-team'],
    },
    {
      id: 'kb-2',
      version: 1,
      status: 'proposed',
      title: '會員查詢頁 504 逾時排查清單',
      symptoms: '尖峰時段查詢列表超過 15 秒回應逾時。',
      confirmedCause: '待審確認中（連線池上限設定過低）。',
      solution: '調整唯讀查詢池上限並加入索引提示。',
      audiences: ['identity-team'],
    },
  ]

  const notices: Notice[] = [
    {
      id: 'not-1',
      at: isoOffset(-15),
      kind: 'fault_page',
      title: 'CS-1042 身分驗證異常待確認（驗證團隊）',
      caseId: 'case-1042',
      incidentId: 'inc-101',
      read: false,
    },
    {
      id: 'not-2',
      at: isoOffset(-40),
      kind: 'deadline_soon',
      title: 'CS-1041 首次回應期限即將到期', titleCode: 'notice_first_soon', titleParams: { number: 'CS-1041' },
      caseId: 'case-1041',
      read: false,
    },
  ]

  const drafts: Draft[] = [
    {
      id: 'draft-1',
      version: 1,
      input: {
        systemId: 'online-apply',
        description: '進件表單上傳失敗（暫存示範草稿）',
        clues: { errorCode: 'E-17' },
      },
      attachments: [],
    },
  ]

  const members: Member[] = [
    { id: 'm-1', principalId: 'support.agent', version: 1, roles: ['support'], teamIds: ['support-1'], active: true },
    { id: 'm-2', principalId: 'support.lead', version: 1, roles: ['support', 'support_lead'], teamIds: ['support-1'], active: true },
    { id: 'm-3', principalId: 'eng.oncall', version: 1, roles: ['engineer', 'engineering_lead', 'reviewer'], teamIds: ['identity-team'], active: true },
    { id: 'm-4', principalId: 'sys.admin', version: 1, roles: ['admin', 'support_lead', 'engineering_lead', 'reviewer'], teamIds: ['platform-ops'], active: true },
  ]

  const deliveries: Delivery[] = [
    {
      id: 'del-1',
      notificationId: 'not-1',
      kind: 'fault_page',
      recipientId: 'eng.oncall',
      channel: 'inbox',
      state: 'delivered',
      attempts: [{ at: isoOffset(-15), finishedAt: isoOffset(-15), outcome: 'delivered' }],
      updatedAt: isoOffset(-15),
    },
    {
      id: 'del-2',
      notificationId: 'not-1',
      kind: 'fault_page',
      recipientId: 'eng.oncall',
      channel: 'webhook',
      destination: 'oncall-webhook',
      state: 'failed',
      attempts: [{ at: isoOffset(-14), finishedAt: isoOffset(-14), outcome: 'timeout' }],
      updatedAt: isoOffset(-14),
    },
  ]

  const audits: Audit[] = [
    { id: 'aud-1', at: isoOffset(-34), actorId: 'support.agent', action: 'POST /api/v1/cases', resourceId: 'CS-1042', result: 'success' },
    { id: 'aud-2', at: isoOffset(-15), actorId: 'support.lead', action: 'POST /api/v1/cases/case-1042/pages', resourceId: 'identity-team', result: 'success' },
    { id: 'aud-3', at: isoOffset(-5), actorId: 'sys.admin', action: 'PATCH /api/v1/settings', resourceId: 'demo-tenant', result: 'success' },
  ]

  const policy: PolicyView & { settings: PolicyView['settings'] & { provider?: unknown } } = {
    version: 3,
    settings: {
      transitions: [
        { from: 'new', to: 'working', roles: ['support', 'support_lead', 'engineer', 'engineering_lead'] },
        { from: 'working', to: 'resolved', roles: ['support', 'support_lead', 'engineer', 'engineering_lead'], reasonRequired: false },
      ],
      windowsMinutes: [5, 15, 30],
      maxCalls: 6,
      maxRounds: 3,
      totalSeconds: 45,
      remindMinutes: 10,
      calendar: {
        timeZone: 'Asia/Taipei',
        weeklySlots: ['Mon 09:00-18:00', 'Tue 09:00-18:00', 'Wed 09:00-18:00', 'Thu 09:00-18:00', 'Fri 09:00-18:00'],
        holidays: ['2026-01-01'],
        pauseOnWaiting: true,
        targets: [
          { priority: 'P1', firstMinutes: 15, resolveMinutes: 120 },
          { priority: 'P2', firstMinutes: 30, resolveMinutes: 240 },
          { priority: 'P3', firstMinutes: 60, resolveMinutes: 480 },
          { priority: 'P4', firstMinutes: 120, resolveMinutes: 1440 },
        ],
      },
      destinationRefs: ['oncall-webhook'],
      recognitionEnabled: true,
      knowledgeRef: 'embed-demo-v1',
      retentionDays: { draft: 14, attachment: 90, contact: 365, evidence: 180, analysis: 180, case: 365, knowledge: 730, proposal: 90, audit: 365 },
      provider: { mode: 'corgi', endpoint: 'https://corgi-demo.example.invalid', project: 'charlotte-ops', alias: 'fault-analyst', credentialRef: 'demo-corgi-key', timeoutMs: 45000 },
    },
    approved: {
      destinations: [{ id: 'oncall-webhook', kind: 'webhook', external: false }],
      recognition: [{ id: 'ocr-demo', kind: 'ocr', external: false }],
      embeddings: [{ id: 'embed-demo-v1', kind: 'embedding', external: false }],
      retention: [
        { category: 'draft', minDays: 7, maxDays: 90 },
        { category: 'attachment', minDays: 30, maxDays: 365 },
        { category: 'contact', minDays: 90, maxDays: 730 },
        { category: 'evidence', minDays: 30, maxDays: 365 },
        { category: 'analysis', minDays: 30, maxDays: 365 },
        { category: 'case', minDays: 180, maxDays: 1095 },
        { category: 'knowledge', minDays: 180, maxDays: 1825 },
        { category: 'proposal', minDays: 30, maxDays: 365 },
        { category: 'audit', minDays: 180, maxDays: 1825 },
      ],
    },
  }

  const logSources = [
    {
      id: 'elk-prod-a',
      version: 2,
      name: 'prod-app-elk-demo',
      endpoint: 'https://elk-demo.example.invalid:9200',
      authMode: 'bearer',
      credentialRef: 'elk-ro-token',
      enabled: true,
      indices: ['app-logs-*'],
      systemIds: ['online-apply', 'member-portal'],
      services: ['線上入口', '申請系統', '身分驗證'],
      environment: 'prod',
      entry: true,
      fields: { timestamp: '@timestamp', traceId: 'trace.id', errorCode: 'error.code', service: 'service.name', message: 'message' },
      timeZone: 'Asia/Taipei',
      timeoutMs: 5000,
      maxHits: 200,
    },
  ]

  let preferences = {
    version: 1,
    theme: 'system',
    columns: ['number', 'summary', 'priority', 'owner', 'status', 'progress', 'due'],
    views: [{ name: '我的待辦預設', default: false, filters: {} }],
  }

  return { cases, incidents, articles, notices, drafts, members, deliveries, audits, policy, logSources, preferences, nextCaseNum: 1043 }
}

function jsonResponse(body: unknown, status = 200, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  })
}

function readSession(): Session | undefined {
  try {
    const key = sessionStorage.getItem(SESSION_KEY)
    if (!key) return undefined
    return IDENTITIES.find(item => item.key === key)?.session
  } catch {
    return undefined
  }
}

function writeSessionKey(key?: string) {
  try {
    if (!key) sessionStorage.removeItem(SESSION_KEY)
    else sessionStorage.setItem(SESSION_KEY, key)
  } catch { /* ignore */ }
}

function findIdentityByUsername(username: string): DemoIdentity {
  const clean = username.trim().toLowerCase()
  return (
    IDENTITIES.find(item => item.session.userId === clean || item.key === clean) ??
    IDENTITIES.find(item => clean.includes('admin')) ??
    IDENTITIES.find(item => clean.includes('eng')) ??
    IDENTITIES.find(item => clean.includes('lead')) ??
    IDENTITIES[0]
  )
}

export function installDemoFetch(preview = false) {
  let previewIdentity = IDENTITIES.find(item => item.key === 'engineer')!
  const state = createInitialState()
  const originalFetch = window.fetch.bind(window)

  window.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const rawUrl = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url
    const parsed = new URL(rawUrl, window.location.origin)
    if (!parsed.pathname.startsWith('/api/v1/')) {
      return originalFetch(input, init)
    }

    const path = parsed.pathname.slice('/api/v1'.length)
    const method = (init?.method ?? (input instanceof Request ? input.method : 'GET')).toUpperCase()
    const bodyText = typeof init?.body === 'string' ? init.body : undefined
    const body = bodyText ? JSON.parse(bodyText) : undefined

    if ((path === '/auth/login' || path === '/auth/ldap') && method === 'POST') {
      const identity = findIdentityByUsername(String(body?.username || ''))
      if (preview) previewIdentity = identity
      else writeSessionKey(identity.key)
      return jsonResponse(identity.session)
    }

    if (path === '/auth/logout' && method === 'POST') {
      if (!preview) writeSessionKey(undefined)
      return new Response(null, { status: 204 })
    }

    const session = preview ? previewIdentity.session : readSession()
    if (!session) {
      return jsonResponse({ code: 'unauthorized' }, 401)
    }

    if (path === '/me' && method === 'GET') {
      return jsonResponse(session)
    }

    if (path === '/me/preferences') {
      if (method === 'GET') return jsonResponse(state.preferences)
      if (method === 'PUT') {
        state.preferences = { ...state.preferences, ...body, version: state.preferences.version + 1 }
        return jsonResponse(state.preferences)
      }
    }

    if (path === '/systems') return jsonResponse({ items: SYSTEMS })
    if (path === '/teams') return jsonResponse({ items: TEAMS })

    if (path === '/notifications/summary') {
      const unread = state.notices.filter(n => !n.read).length
      return jsonResponse({ unread, older: false, newest: state.notices[0]?.id })
    }
    if (path === '/notifications') return jsonResponse({ items: state.notices })
    const readMatch = path.match(/^\/notifications\/([^/]+)\/read$/)
    if (readMatch && method === 'POST') {
      const item = state.notices.find(n => n.id === decodeURIComponent(readMatch[1]!))
      if (!item) return jsonResponse({ code: 'not_found' }, 404)
      item.read = true
      return jsonResponse(item)
    }

    if (path === '/cases/summary') {
      return jsonResponse({
        all: state.cases.length,
        mine: state.cases.filter(c => c.summary.ownerId === session.userId).length || 1,
        unclaimed: state.cases.filter(c => !c.summary.ownerId).length,
        urgent: state.cases.filter(c => c.summary.priority === 'P1').length,
        soon: 2,
        overdue: 1,
        reply: 1,
      })
    }

    if (path === '/cases' && method === 'GET') {
      const q = (parsed.searchParams.get('q') || '').toLowerCase()
      const view = parsed.searchParams.get('view') || ''
      const systemId = parsed.searchParams.get('systemId') || ''
      const status = parsed.searchParams.get('caseStatus') || ''
      const priority = parsed.searchParams.get('priority') || ''
      let items = state.cases.map(c => c.summary)
      if (q) items = items.filter(c => c.number.toLowerCase().includes(q) || c.summary.toLowerCase().includes(q))
      if (systemId) items = items.filter(c => state.cases.find(x => x.summary.id === c.id)?.detail.record.systemId === systemId)
      if (status) items = items.filter(c => c.status === status)
      if (priority) items = items.filter(c => c.priority === priority)
      if (view === 'mine') items = items.filter(c => c.ownerId === session.userId || c.id === 'case-1042')
      if (view === 'unclaimed') items = items.filter(c => !c.ownerId)
      if (view === 'urgent') items = items.filter(c => c.priority === 'P1')
      if (view === 'overdue') items = items.filter(c => c.id === 'case-1041')
      if (view === 'soon') items = items.filter(c => c.id === 'case-1042' || c.id === 'case-1040')
      if (view === 'reply') items = items.filter(c => c.id === 'case-1042')
      return jsonResponse({ items })
    }

    if (path === '/cases' && method === 'POST') {
      const num = state.nextCaseNum++
      const id = `case-${num}`
      const number = `CS-${num}`
      const summaryText = String(body?.description || body?.clues?.message || '合成報案案件').slice(0, 60)
      const hasClues = Boolean(body?.clues?.traceId || body?.clues?.occurredAt)
      const record: Summary = {
        id,
        number,
        version: 1,
        summary: summaryText,
        priority: body?.priority || 'P2',
        status: 'new',
        progress: hasClues ? 'searching' : 'waiting_clues',
        teamId: 'support-1',
        firstReplyDue: isoOffset(30),
        resolutionDue: isoOffset(240),
      }
      state.cases.unshift({
        summary: record,
        detail: {
          record: {
            ...record,
            receivedAt: new Date().toISOString(),
            updatedAt: new Date().toISOString(),
            systemId: body?.systemId,
          },
          intake: body,
          events: [{ at: new Date().toISOString(), actorId: session.userId, action: 'received', to: 'new' }],
          nextStep: hasClues ? '系統正在查詢授權日誌中。' : '可稍後補充追蹤碼或事發時間以啟動調查。', nextStepCode: hasClues ? 'next_searching' : 'next_waiting_clues',
          allowedActions: ['claim', 'reply', 'note', 'resolve'],
          attachments: [],
        },
        pages: [],
      })
      const receipt: Receipt = { record, nextStep: hasClues ? '已排程日誌調查。' : '已取得案號。', nextStepCode: hasClues ? 'next_searching' : 'next_waiting_clues' }
      return jsonResponse(receipt, 201)
    }

    if (path === '/intake/parse' && method === 'POST') {
      const text = String(body?.text || '')
      const trace = text.match(/\b([a-f0-9]{6,16})\b/i)?.[1]
      const err = text.match(/\b(E-\d+|ERR_[A-Z0-9_]+|50\d)\b/i)?.[1]
      return jsonResponse({
        ...(trace && { tracePrefix: trace.slice(0, 8) }),
        ...(err && { errorCode: err.toUpperCase() }),
      })
    }

    if (path === '/drafts' && method === 'GET') return jsonResponse({ items: state.drafts })
    if (path === '/drafts' && method === 'POST') {
      const draft: Draft = { id: `draft-${Date.now()}`, version: 1, input: body, attachments: [] }
      state.drafts.unshift(draft)
      return jsonResponse(draft, 201)
    }
    const draftMatch = path.match(/^\/drafts\/([^/]+)$/)
    if (draftMatch) {
      const draftId = decodeURIComponent(draftMatch[1]!)
      const idx = state.drafts.findIndex(d => d.id === draftId)
      if (idx === -1) return jsonResponse({ code: 'not_found' }, 404)
      if (method === 'GET') return jsonResponse(state.drafts[idx])
      if (method === 'PUT') {
        state.drafts[idx] = { ...state.drafts[idx]!, version: state.drafts[idx]!.version + 1, input: body }
        return jsonResponse(state.drafts[idx])
      }
      if (method === 'DELETE') {
        state.drafts.splice(idx, 1)
        return new Response(null, { status: 204 })
      }
    }

    const caseDetailMatch = path.match(/^\/cases\/([^/]+)$/)
    if (caseDetailMatch && method === 'GET') {
      const found = state.cases.find(c => c.summary.id === decodeURIComponent(caseDetailMatch[1]!))
      return found ? jsonResponse(found.detail) : jsonResponse({ code: 'not_found' }, 404)
    }

    const caseSubMatch = path.match(/^\/cases\/([^/]+)\/(.+)$/)
    if (caseSubMatch) {
      const found = state.cases.find(c => c.summary.id === decodeURIComponent(caseSubMatch[1]!))
      if (!found) return jsonResponse({ code: 'not_found' }, 404)
      const sub = caseSubMatch[2]!
      if (sub.startsWith('investigations/')) {
        return found.investigation ? jsonResponse(found.investigation) : jsonResponse({ code: 'not_found' }, 404)
      }
      if (sub === 'fault-graph') {
        return found.faultGraph ? jsonResponse(found.faultGraph) : jsonResponse({ code: 'not_found' }, 404)
      }
      if (sub === 'incident-suggestions') return jsonResponse({ items: [] })
      if (sub === 'similar') return jsonResponse({ count: 1, impacts: [{ id: 'inc-101', title: '身分驗證驗章金鑰過期導致入件失敗', linked: true, cases: 2, systems: 2 }] })
      if (sub === 'routing') {
        return jsonResponse(found.routing ?? { runId: 'none', revision: 0, version: 1, caseVersion: found.summary.version, target: '', team: '', role: '', validUntil: isoOffset(60), minutes: [], manual: true, token: '' })
      }
      if (sub === 'pages' && method === 'GET') return jsonResponse(found.pages)
      if (sub === 'pages' && method === 'POST') {
        const page: PageRecord = {
          id: `page-${Date.now()}`,
          caseId: found.summary.id,
          team: found.routing?.team || '驗證團隊',
          state: 'waiting',
          version: 1,
          level: 0,
          confirmedAt: new Date().toISOString(),
          received: false,
          sent: true,
        }
        found.pages = [page, ...found.pages]
        return jsonResponse(page, 201)
      }
      const pageActionMatch = sub.match(/^pages\/([^/]+)\/(claim|cancel|review)$/)
      if (pageActionMatch && method === 'POST') {
        const p = found.pages.find(item => item.id === decodeURIComponent(pageActionMatch[1]!))
        if (!p) return jsonResponse({ code: 'not_found' }, 404)
        p.version++
        if (pageActionMatch[2] === 'claim') {
          p.state = 'claimed'
          p.claimedBy = session.userId
          p.claimedAt = new Date().toISOString()
        } else if (pageActionMatch[2] === 'cancel') {
          p.state = 'cancelled'
        } else if (pageActionMatch[2] === 'review') {
          p.correct = Boolean(body?.correct)
        }
        return jsonResponse(p)
      }
      if (sub === 'actions' && method === 'POST') {
        found.summary.version++
        found.detail.record.version = found.summary.version
        if (body?.action === 'claim') {
          found.summary.ownerId = session.userId
          found.summary.status = 'working'
          found.detail.record.ownerId = session.userId
          found.detail.record.status = 'working'
        } else if (body?.action === 'resolve') {
          found.summary.status = 'resolved'
          found.detail.record.status = 'resolved'
        }
        found.detail.events.unshift({ at: new Date().toISOString(), actorId: session.userId, action: String(body?.action || 'note'), note: body?.note || body?.reason })
        return jsonResponse({ record: found.summary })
      }
      if (sub === 'replies' && method === 'POST') {
        found.detail.events.unshift({ at: new Date().toISOString(), actorId: session.userId, action: 'reply', note: String(body?.body || '') })
        return jsonResponse(found.detail)
      }
    }

    if (path === '/incidents' && method === 'GET') return jsonResponse({ items: state.incidents })
    const incMatch = path.match(/^\/incidents\/([^/]+)$/)
    if (incMatch && method === 'GET') {
      const inc = state.incidents.find(i => i.id === decodeURIComponent(incMatch[1]!))
      return inc ? jsonResponse(inc) : jsonResponse({ code: 'not_found' }, 404)
    }

    if (path === '/knowledge' && method === 'GET') {
      const status = parsed.searchParams.get('status')
      const items = status ? state.articles.filter(a => a.status === status) : state.articles
      return jsonResponse({ items })
    }
    const kbMatch = path.match(/^\/knowledge\/([^/]+)$/)
    if (kbMatch && method === 'GET') {
      const art = state.articles.find(a => a.id === decodeURIComponent(kbMatch[1]!))
      return art ? jsonResponse(art) : jsonResponse({ code: 'not_found' }, 404)
    }

    if (path === '/metrics') {
      const page: MetricPage = {
        from: isoOffset(-7 * 1440),
        to: new Date().toISOString(),
        timeZone: 'Asia/Taipei',
        paging: { correct: 12, wrong: 1, undecided: 2, unsent: 0, p90Seconds: 184 },
        items: [
          { bucket: new Date(now - 3 * 86400000).toISOString().slice(0, 10), measure: 'first_reply', cases: 6, incidents: 1, eligible: 6, onTime: 5 },
          { bucket: new Date(now - 3 * 86400000).toISOString().slice(0, 10), measure: 'resolution', cases: 6, incidents: 1, eligible: 5, onTime: 5, handlingMinutes: 210, resolved: 5, reopened: 0 },
          { bucket: new Date(now - 1 * 86400000).toISOString().slice(0, 10), measure: 'first_reply', cases: 8, incidents: 1, eligible: 8, onTime: 7 },
          { bucket: new Date(now - 1 * 86400000).toISOString().slice(0, 10), measure: 'resolution', cases: 8, incidents: 1, eligible: 6, onTime: 6, handlingMinutes: 195, resolved: 6, reopened: 1 },
        ],
      }
      return jsonResponse(page)
    }
    if (path === '/metrics/cases') {
      return jsonResponse({
        items: [
          { caseId: 'case-1042', number: 'CS-1042', bucket: new Date(now - 86400000).toISOString().slice(0, 10), systemId: 'online-apply', teamId: 'support-1', receivedAt: isoOffset(-34), incidentIds: ['inc-101'], reopened: 0, firstReply: 'on_time', resolution: 'not_due' },
        ],
      })
    }

    if (path === '/members' && method === 'GET') return jsonResponse({ items: state.members })
    const memberMatch = path.match(/^\/members\/([^/]+)$/)
    if (memberMatch) {
      const member = state.members.find(m => m.id === decodeURIComponent(memberMatch[1]!))
      if (!member) return jsonResponse({ code: 'not_found' }, 404)
      if (method === 'GET') return jsonResponse(member, 200, { ETag: `"${member.version}"` })
      if (method === 'PATCH') {
        member.active = Boolean(body?.active)
        member.version++
        return jsonResponse(member)
      }
    }

    if (path === '/settings') {
      if (method === 'GET') return jsonResponse(state.policy)
      if (method === 'PATCH') {
        Object.assign(state.policy.settings, body)
        state.policy.version++
        return jsonResponse(state.policy)
      }
    }

    if (path === '/log-sources' && method === 'GET') return jsonResponse({ items: state.logSources })
    const srcMatch = path.match(/^\/log-sources\/([^/]+)$/)
    if (srcMatch && method === 'GET') {
      const src = state.logSources.find(s => s.id === decodeURIComponent(srcMatch[1]!))
      return src ? jsonResponse(src) : jsonResponse({ code: 'not_found' }, 404)
    }
    const srcTestMatch = path.match(/^\/log-sources\/([^/]+)\/test$/)
    if (srcTestMatch && method === 'POST') return jsonResponse({ ok: true, message: '合成連線檢查成功', messageCode: 'probe_ok', elapsedMs: 42 })

    if (path === '/deliveries') return jsonResponse({ items: state.deliveries })
    const delMatch = path.match(/^\/deliveries\/([^/]+)\/retry$/)
    if (delMatch && method === 'POST') {
      const d = state.deliveries.find(x => x.id === decodeURIComponent(delMatch[1]!))
      if (!d) return jsonResponse({ code: 'not_found' }, 404)
      d.state = 'pending'
      d.updatedAt = new Date().toISOString()
      return jsonResponse(d)
    }

    // The demo has no duty roster, as a site where it is not in use.
    if (path === '/routing/directory') return jsonResponse({ code: 'not_found' }, 404)
    if (path === '/audit') return jsonResponse({ items: state.audits })

    return jsonResponse({ items: [] })
  }
}
