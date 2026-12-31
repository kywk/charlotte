English | [繁體中文](../../architecture/workbench.md)

# Charlotte workbench and how to use it

Support and engineers share a case number and its history. Support sees what to do next, a summary of the assessment and the reply. Engineers can go further into events and the version at the time. [Case progress and automatic investigation progress](../../adr/0005-case-and-investigation-status.md) are shown separately.

The workbench offers the overview, new case, cases, case details, incidents, knowledge base, notifications, statistics, and administration pages for log sources, the analysis provider, site settings, deliveries and audit. The server calculates quick filters and counts over every case that matches the current conditions. Engineers can switch events, open the digest of the same-version snapshot, and check where an error code is thrown and what would disprove it. The search in the header covers cases, incidents and past cases at once and keeps the search text out of the address.

An administrator adds or changes sources under "Log sources", fills in the credential reference from the [deployment settings](../guides/operations.md), saves, and tests the connection. In a case, support compares candidates by their distance from the reported time, selects the operation and gives a reason. Opening the case again shows its progress. If some logs were not fully searched, the notice stays.

Engineers can select a service in the graph to filter the timeline, then select an event to check its index, document and original time. Missing sources can be retried one by one with a reason. A resolved or closed case takes no more investigation changes.

Once the analysis is complete, support can use the draft reply, edit it, confirm that the person was actually contacted, and record the reply. From the supporting or opposing evidence of each hypothesis, engineers go straight to the event or code location.

## From a report to a claimed alert

The example is "the application failed to send and no case number came back". An administrator must have set up [logs and an analysis provider](../guides/operations.md#enable-an-analysis-provider), and enabled [fault location and shifts](../guides/operations.md#responsibility-directory-and-shifts) for the tenant.

1. **Support creates the case.** Under "New case", enter what the person did, the system, the start of the trace ID and the time, and select "Create and investigate". Open the details from the case number. If several operations match, first confirm a candidate and give a reason.
2. **Wait for the investigation.** The case page shows the real progress of searching logs, checking code or waiting for the AI. While a request is on its way without a receipt, it only shows that it is waiting. If the investigation ends without confirming receipt, nothing is sent again automatically. Background updates pause while you edit.
3. **Read the first assessment.** Look at "AI analysis" and "Preliminary assessment". For example, validation may have failed, but whether the application was received must still be checked. You can use the suggested reply. Promise nothing about the application until it is checked.
4. **Check the contact.** "Call path" lists the approved business names in order, for example "Online entry → Application system → Identity check". Select "Copy contact note" to pass it on to an internal contact. It has the case number, call path, cause to check and what to verify. Compare the likely source under "Fault location" with the team, role on duty, shift validity, message and escalation times under "On-call alerts". If there is only a timeout or nobody is eligible, ask a person to coordinate. Event evidence can be checked before the AI finishes.
5. **Confirm the alert.** Write a reason, or select "Use contact note" and edit it when the reason is empty and the note has at most 300 characters. The reason stays in the case. The in-app notification has only the case number and a prompt to sign in. After checking, select "Alert on-call staff". If the case or shift has changed, refresh the preview and check again. "Sent" only means that the in-app notification was delivered, not that anybody has taken over.
6. **The person on duty takes over.** The engineer opens the case from "Notifications", compares the call graph with the citations in the analysis, and selects "Claim alert". Support sees "Claimed" and the name in the case and continues with the reply. If nobody claims it, follow the [alert times and rules for manual handling](../guides/operations.md#on-call-alerts).
7. **Check the repair.** Operations staff repair and retest the affected system. While the case is in progress, an authorized engineer can select "Submit result and hand over to support" and record the action and the check. Support reviews it under "Actions and replies", contacts the person, records the reply, then marks the case resolved and closes it.

### Investigation history and checking a repair

The investigation history shows this revision's intake time, entry candidates, downstream completeness and AI response. It lists only what the backend reports, with no second-by-second reasoning and no invented progress. A new revision does not reuse old candidates or source results.

For a case that is in progress or needs a reply, engineers select "Retest with a new operation" and enter the full trace ID and local time of the same operation done again after the repair. If the case has an owner, only the owner or an engineering lead can do this. The retest switches to a new investigation revision and fault graph and leaves the original clues unchanged. Several candidates still have to be checked, and the case's query quota is not reset.

- **Successful response**: in the new operation, every service that failed before has a success record, and no more than that. If the original graph names a specific operation, the retest needs evidence that the same operation succeeded. Still check that the application was really received.
- **Still failing**: the new operation has errors or timeouts. Check the timeline. A timeout alone does not show that the downstream service is at fault.
- **Not enough evidence**: recovery cannot be confirmed when nothing matched, part of the source search failed, or a service that failed before has no success record.

When there is a single first assessment that events can verify again, an engineer can enter the system that was really responsible and the cause, and choose "Cause matches", "Cause differs" or "Can’t tell yet". System names are compared exactly after trimming spaces at both ends. A correction adds a new event, and the screen shows the latest. Support sees only the retest status and history. Technical feedback is not sent to the model and does not change a lead's review of an alert. Do not enter personal data, credentials or raw logs.

## Screens and main actions

| Screen | Shown first | Main actions |
|---|---|---|
| Workbench | My cases, urgent cases, due reminders and background investigations | Create a case, claim, return to the last case |
| New case | System, time, trace ID, error code, message and description | Paste and recognize, correct, add contact details and attachments, save a draft, create and investigate |
| Cases | Case number, priority, owner, both kinds of progress and due dates | Search, filter, assign in bulk, reassign |
| Case details | Preliminary assessment, fault candidates, contact on duty, action and reply history | Add clues, confirm a candidate, alert and claim, record a reply, close, reopen |
| Technical investigation | Event timeline, service call graph, source completeness, version and code evidence | Check citations, run follow-up queries, record findings |
| Incidents | Cases that may be related, scope, shared cause and repair progress | An engineer confirms links, updates the repair, notifies owners in bulk |
| Knowledge base | Similar cases, confirmed solutions and review progress | Search, de-identify, review, approve for sharing |
| Notifications | Personal in-app notifications and whether they are read | Open the case from a fault alert, mark as read |
| Statistics | Report trends, affected services, handling efficiency and SLA | Filter and view details |
| Administration | Users, roles, sites, several ELK sites, RAG, AI providers and SLA | Configure, check and manage permissions |

## Layout and interaction

### Shared behaviour

The workbench uses Vue 3, TypeScript, Vite, Pinia, Vue Router and Element Plus. It follows the system theme by default and supports light, dark and keyboard use. Following the [design specification](../../../DESIGN.md), a deep purple sidebar gives structure, purple marks main actions, and red or orange with text and an icon marks problems and overdue items. Tables keep compact rows and a fixed header. The main screen shows the owner the next step first.

| Area | Desktop | Tablet and phone |
|---|---|---|
| Top | Search by case number, trace ID, system and summary, with notifications and the current tenant | Search and notifications stay. Expanding shows the tenant. |
| Left | A fixed "New case" and navigation by permission | Navigation collapses and "New case" stays |
| Main | The counts for my cases, urgent, overdue and needs reply filter the table below | Cases in turn by column preference, with expandable search conditions |
| Case page | On the left, the next step, investigation gaps and shared fault come first, then tabs by task: Overview, Investigation, Actions & replies, Files & history. Case information and on-call alerts stay on the right. | One column with a scrolling tab bar. The case, selected event and unsent content are kept. |

Changing a filter keeps the sort order and column preferences. Going back to the list restores the search and focus. Focus stays inside an open dialog and returns to where it was opened. An update to the case must not take focus from an input. Sensitive clues are kept out of addresses, long-term browser storage and analytics.

- **Keyboard and focus**: the first Tab stops at "Skip to main content". After changing pages, focus moves to the page heading. The document title has only the route name, without the case number or summary, because it stays in the browser history. A control that was disabled during a request gets focus back afterwards.
- **Narrow screens**: up to 960px the navigation collapses into "Menu", which closes with Esc or on a page change, and "New case" stays. Up to 760px buttons and fields are at least 40px high and checkboxes at least 24px.
- **Theme and language**: "More" in the sidebar and "Display" on the sign-in page offer system (default), light or dark, and Traditional Chinese or English. Both are stored in the browser, not with the account. The menu stays open when the language changes, and typed content and position are kept. Case content, AI assessments, logs and knowledge articles stay in their original language.
- **Columns and filters**: lists can hide any column except case number and summary. Filters can be saved, applied, renamed and deleted, and one can be the default after sign-in. Search text is not saved. Intake dates are saved as fixed dates. [The rules are in the integration guide](interfaces.md#personal-preferences).
- **Failed preferences**: defaults are used when preferences fail to load or are slow. The case list waits at most 2 seconds. On a write conflict, the latest content is loaded, your input is kept, and "Retry" applies your change. Preferences are cleared on sign-out or a change of identity.
- **Unsent content**: when you change pages, a report and a case reply stay in memory and come back with the page. The reply must be confirmed again. They are cleared on sign-out, a change of identity or a loss of rights. The browser asks before reloading or closing the tab.
- **Updates**: existing content stays during searches, saves and background updates. A failed search clears old results. The result of a save always appears where it can be seen.
- **Shortcuts**: Ctrl/⌘+K goes to the search. In a report, Ctrl/⌘+Enter is the same as selecting the create button.
- **Page files**: pages load separately and are fetched ahead when idle. If one cannot be read, the reason is shown and it can be opened again.
- **Lost connection**: when offline, a notice appears at the top. Each screen explains lost connections, timeouts and 503 for itself, keeps unsent content and offers a retry or reload. If the regular sign-in check gets no answer, nobody is signed out and nothing is cleared. The screen only says that the data may be old. The server still authorizes every request.
- **Withdrawn rights and conflicts**: 401 returns to sign-in, and 403 clears that data and checks the identity again. Neither keeps content. 412 loads the latest version and keeps input. A reply must be confirmed again.
- **Roles**: the navigation lists only pages that the role can open. Typing an address shows that you have no right to read it. Only support leads and engineering leads can read statistics.
- **Dialogs**: these use the browser's own confirmation and, in site settings, the native dialog, so the browser handles focus limits and going back.
- **Routes**: statistics are at `/statistics`. `/metrics` on the same origin is for Prometheus, and the API path is still `/api/v1/metrics`.
- The first load keeps the header and search conditions. An empty list shows "Nothing to do yet" or "No cases match" with a way to clear the filters.
- After a save conflict, unsent content is kept and you are asked to read the differences. After an intake timeout, the same operation key is used. When rights are withdrawn, the cache for that case is cleared.
- After an image, PDF or text file is added to a draft, the progress of scanning and recognition is shown. External recognition needs permission. Uncertain fields are marked one by one, and recognition with low confidence never overwrites existing input directly.
- The case page polls progress in a way that can resume, so you can leave and come back by case number. Charts and buttons have text names. The service graph can also be used through the same event list.

### Taking a call

The home page always offers "New case". On a desktop, input is on the left and recognition results and missing clues are on the right. Narrow screens use one column, with the results below the input. All data here is synthetic.

| What support enters | What to check before sending |
|---|---|
| System: Online application | Online application selected |
| Error message: `14:03 E-17 送出失敗 Trace ab12cd` | First six characters of the trace ID: `ab12cd` / Error code: `E-17` |
| Time: 23 December, 14:03 | Time recognized. Check the date and time zone. |
| Description: saw an error after selecting send | Can be created now. Ask more if there are several candidates. |
| Open contact details and attachments | Save draft / **Create and investigate** |

Select "Just now" or use the calendar for the time. Both fill in the time zone. A time that cannot be read or is in the future asks for confirmation.

With only a description, the case can still be created. Afterwards the case number, current progress and next step appear. Searches stay in the background, so support can take the next call at once.

### Cases

"All" covers every authorized case that matches. The other six are "My cases", "Unclaimed", "Urgent", "Due soon", "Overdue" and "Needs reply", and leave out resolved and closed cases. "Due soon" means that nothing is overdue yet, one deadline falls within an hour, and the clock is running. Paused cases are not included. A paused case is in "Overdue" only if it was already overdue before the pause. The list does not wait for the counts. If they fail to load, select "Retry counts". Loaded pages and selections are kept. Counts update every minute, and a claimed case stays in its row until the next search. Each row shows both kinds of progress, and the due column says which deadline it is. States are shown in text, with colour as a help.

Up to 760px, "Search and filter" opens the search and column preferences. The number on the button is how many conditions are filled in, and collapsing it keeps the input. "Search" or a quick category applies the current conditions. After selecting several cases, "Clear selection" returns focus to the first selected case.

| Case | Priority | Summary | Owner | Case status | Investigation | Due |
|---|---|---|---|---|---|---|
| CS-1042 | P2 | Application failed to send | Support team 1 | Needs info | Confirm candidate | First reply in 7 min |
| CS-1041 | P3 | Search page timed out | Engineering team 2 | In progress | Analysis complete | Handling overdue by 12 min |

### Case details and technical investigation

The top of the page keeps the case number, priority, both kinds of progress, owner and SLA. The main content follows what has to be done now.

| Area | What support sees | What engineers also see |
|---|---|---|
| Next step | "Two operations may match. Ask for the last two characters of the trace ID." | Why they are candidates, source completeness and services still to check |
| Assessment | A plain explanation, the system that may be failing and suggested handling | Hypotheses, supporting and opposing evidence, version gaps |
| History | Calls, clues, assignments and actual replies | Investigation revisions, results and source references |
| Reply | An editable suggested reply and confirmation by staff | Unverified hypotheses apart from confirmed causes |

Selecting a node in the call graph or a service in the list filters the events, error codes, versions, source locations and evidence on the right. Connections seen in logs are solid lines. Inferred paths are dashed and give their basis. A downstream service that was not found shows a gap.

The technical investigation has three views: the event timeline, the service call graph and the code evidence. A selected event shows its time, actual service, [log source and search completeness](log-sources.md), version at the time, readable code location and related hypotheses. A call that comes only from static analysis must be clearly marked as unverified.

### One case, two readers

In the synthetic case CS-1042, the entry was confirmed after all eight characters were given. The engineer found that the backend had waited until a timeout, but the source platform's record is still missing. Support, picking up the case, first needs to know what to reply. The engineer needs to know which evidence is missing and how to retry.

| Place | Support's workbench | Engineer's investigation |
|---|---|---|
| Top | CS-1042 · Application failed to send · In progress · Not enough data | CS-1042 · Entry confirmed · Downstream search incomplete |
| First notice | Check the result of the application first, so that the person does not send it twice. | Source C timed out. Results from A and B are kept. |
| Main content | Preliminary assessment, reply to confirm, contact record | 14:03:01 entry received → 14:03:06 call timed out → 14:03:09 retry succeeded |
| Secondary content | Owner, handling due and linked incident | Selecting the timeout shows the service, version, code location and [supporting and opposing evidence](analysis.md). |
| Main action | Check the reply, contact the person, then record it | Retry source C and check the final state of the first attempt |

### Incidents

Unrepaired incidents are listed by default. Switch to repaired or all, and search titles and descriptions. Each load reads 50, and "Load more" gets the rest.

### Setting up several ELK sites

An administrator sees the current tenant's sources, whether they are enabled, which systems they serve and the connection test results. Editing is divided into connection and authentication, environment and service mapping, index and field mapping, and search limits. You can check which entry and downstream sources each application searches in each environment. The page never shows log content from cases or stored credentials.

### Analysis provider settings

An administrator with `members:manage` can see the current settings and status under "Analysis provider". The page shows the fields for the type and accepts only a credential reference. It neither asks for nor shows the credential.

| Type | Its own fields | Shared fields |
|---|---|---|
| OpenAI-compatible model | Model | Endpoint, credential reference (optional), timeout |
| A2A agent | None | Same |
| Agent called through Corgi | Project (real Project ID), agent alias | Same, with the credential reference required |

- **Save**: takes effect at once. Everything except the timeout must equal what the deployer approved, or it returns 422 and keeps your input.
- **Conflict**: returns 412 when another administrator has changed the settings. The latest settings are loaded, your input is kept, and you can save again after checking.
- **Disable**: select "Disable analysis provider" and confirm. This sends `provider: null`. Cases, log investigations and the timeline work as before.
- **Failure**: nothing is passed on to another provider automatically.

### Attachments and recognition

Choosing or dropping a file saves the draft and uploads it. After scanning, it can be read. Results are listed by field, and "Use" puts one in the form. When the field already has content, it says "Replace". Sending to an external service needs consent each time. If recognition fails, enter the text by hand and create the case as usual. An attachment for which "Send with the case" is cleared is deleted after intake. Attachments are still there when a draft is continued. Existing results are listed and can be switched under "Reading history" without sending the file again. You can delete your own attachments, and leads can also delete attachments on a case. Nothing can be deleted after a case is closed.

### Knowledge articles

An article can be proposed from a resolved or closed case, with the teams to share it with. A reviewer must confirm that it is de-identified and give a reason before approving, and cannot review their own proposal. A withdrawn article can no longer be found at once.

### Notifications, statistics and site settings

- **Notifications**: the header updates the unread count every 30 seconds, over the latest 200, with a "+" beyond that. Opening a notification goes to the case and marks it as read.
- **Statistics**: trends, on-time rate, average handling time and details by intake time. Cases that are not due yet are listed separately and left out of the rate. An incident that spans several periods counts once in each, so there is no total for the whole range. Dates, periods and intake times use the site's time zone, which the page names.
- **Site settings**: divided into tabs and saved together. Only items that the deployer approved can be selected. When retention is shortened or set for the first time, the categories to be deleted are listed for confirmation. If another administrator has made changes, your input is kept and conflicting fields are listed. Rules for changing case status are a grid of states and roles, and can require a reason. Existing rules that the page does not list are kept unchanged.
- **Deliveries and audit**: administrators see the result of each delivery and retry failures. The audit log shows the operation, person and result, without original content.

### Analysis status and next step

When an analysis is not complete, the case page explains why and offers buttons that open the right tab and section. Buttons depend on rights and case status and all work with the keyboard.

| Status | Meaning | Go to |
|---|---|---|
| Receipt not confirmed | It is not sent again automatically. Work from the current timeline. | Event timeline (engineers), add clues, reply |
| Not completed | Hand over with the current timeline and gaps. | Same |
| Cancelled | The timeline is unaffected. If an analysis is still needed, add clues to investigate again. | Same |

## Screens and the API

The public interface is REST with OpenAPI. The table is an extract of the [formal contract](../../architecture/openapi.yaml), and calling rules are in the [integration guide](interfaces.md). The backend builds each response for the role, and support clients never receive hidden technical fields. Creating a case and the analysis result are returned separately.

| Operation | HTTP | Result |
|---|---|---|
| Paste a message | `POST /api/v1/intake/parse` | Returns recognized fields that can be corrected. No case and no ELK search yet. |
| Create | `POST /api/v1/cases` | Returns the case number, status and investigation progress. Sending the same request again does not create another case. |
| Workbench and cases | `GET /api/v1/cases`, `GET /api/v1/cases/summary` | Pages, searches and filters what is visible, with due dates and both kinds of progress. summary returns the count of each category. |
| Case details | `GET /api/v1/cases/{id}` | Returns visible next steps, case information, summary and history. |
| Add clues or confirm a candidate | `POST /api/v1/cases/{id}/investigations` | Bound to the current revision and new clues, returns a new investigation ID. Old results cannot overwrite it. |
| Progress and evidence | `GET /api/v1/cases/{id}/investigations/{runId}` | Returns candidates, completeness, incident version and citations by permission. |
| Assign, handle and close | `POST /api/v1/cases/{id}/actions` | Checks rights and state, and keeps the person, time, reason and change. |
| Record a reply | `POST /api/v1/cases/{id}/replies` | Records the reply that staff confirmed and how it differs from the AI draft. |
| Link an incident | `POST /api/v1/incidents/{id}/cases` | An engineer confirms the link. Each case keeps its own history and reply rights. |
| Retry failed sources | `POST /api/v1/cases/{id}/investigations/{runId}/retry` | Checks the sources that failed and current rights, and keeps other valid results. |
| Source settings | `GET /api/v1/log-sources`, `POST /api/v1/log-sources`, `PATCH /api/v1/log-sources/{id}` | Manages the current tenant's sources and mappings. Responses leave out secrets. |
| Analysis provider | `GET /api/v1/settings`, `PATCH /api/v1/settings` | Reads or changes `provider`, visible only with `members:manage`. Changes need the version and an operation key. |
| Connection check | `POST /api/v1/log-sources/{id}/test` | Checks that ELK with the saved settings and reports the connection and any settings that can be corrected. |

## Handing over when several people call

1. Create the case first, then check the time, error code or trace ID with "Ask the caller". If the AI has more questions, the caller's answers can be recorded too. Never enter passwords or verification codes.
2. Similar reports are read when a case opens and updates. The same system and error code within 15 minutes only means that it is worth checking. An engineer opens the candidate incident, checks the evidence and gives a reason for the link. The number of visible linked cases includes earlier ones and is counted apart from similar reports within 15 minutes.
3. With one unrepaired link, the screen preselects that incident. With several, choose the one to handle. If a shared alert exists, its delivery and claim can be checked. Unrepaired links update about every 30 seconds while you are not editing and have no draft.
4. After engineering records the repair, support checks the result of each case. Texts from the system, AI suggestions and replies from operations all need confirmation by a person. Record a reply only after actually contacting the person.
