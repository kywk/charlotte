English | [繁體中文](../../GLOSSARY.md)

# Charlotte case intake and investigation

Support staff take in problems that people report and share one investigation record with engineers. An investigation keeps apart what the person saw, what actually happened, and causes that still need checking.

## Intake

**Case**
The record that support opens for one report and uses to follow its handling and replies. It has a case number even when no matching **trace** has been found.

**Incident**
A shared problem that affects one or more operations. Several **cases** can be linked to one incident, and each keeps its own intake, reply and closing records.

**Occurrence time**
Roughly when the person says the operation went wrong, with the time zone at that moment.

**Intake time**
When support received the report. It may be later than the **occurrence time**.

**Case status**
How far the owner has got with intake, assignment, clues, reply and closing. A **case** can already have a **preliminary assessment** while it waits for the person to add information.

**First reply due**
The deadline for the first reply to the person, set by the **case** priority and service level.

**Handling due**
The deadline for finishing the work, set by the **case** priority and service level. A case that had its first reply in time can still miss it.

**On-screen trace ID**
The first six or eight characters of a trace ID shown on an error screen. Different **traces** can share one.

**On-screen error code**
The code that a screen uses for a kind of error. The same error can occur in many operations. The error message on the screen is a separate clue.

## Investigation

**Trace**
The events that one request leaves across several steps, linked by the same full trace ID. They may be spread over different services and **log sources**.

**Log source**
A set of logs that an investigation can search separately and name as the origin. One **case** may need several.

**Entry event**
The event left when a person's operation enters a system. Finding **investigation candidates** starts here.

**Cross-system correlation**
What ties together the events that one operation leaves in different systems. One operation may contain several **traces**, each with its own ID.

**Search completeness**
Whether every **log source** due in this round returned a full result. Finding the operation and tracing what happened next each have their own.

**Automatic investigation status**
How far the system has got with searching logs, finding candidates, checking code and analyzing causes. The **case status** may still be in progress when the analysis is complete.

**Investigation candidate**
A **trace** that fits the **case** clues and may be the reported problem, or a single event without a full trace ID. A case may have several.

**Incident version**
The version of a service that actually handled an event when it happened. If several versions were live, it may only be possible to list candidates.

**Hypothesis**
A testable explanation of a problem, based on events or on code evidence from the **incident version**. The service that reported the error may not be the service or platform where the fault is thought to be.

**Preliminary assessment**
Likely causes, scope and suggested handling based on current evidence. A person still has to check it.

**Evidence gap**
Information that a **hypothesis** needs but that is missing or cannot be verified. For example, the failed operation is known, but the source platform's record of the request is missing.

**Follow-up query**
A further check of existing clues to settle a **hypothesis**. Asking the person for more clues is called adding clues.

## Replies and knowledge

**Suggested reply**
A draft explanation for support to confirm. What was actually said is recorded separately as a **reply record**.

**Reply record**
What staff told the person in a **case**, and when.

**Knowledge article**
A problem and solution drawn from a past **case**, checked by a person, de-identified and approved for sharing. A similar article can guide the search, but the cause of the current problem still needs evidence from its own case.

**Recognized clue**
Content read from an attachment that support has yet to confirm field by field. It becomes a **case** clue only once confirmed and used.

## Fault location and alerts

**Call attempt**
One specific service operation. A retry counts separately. Events in one trace did not necessarily call each other.

**Fault candidate**
An operation, service or call segment that may have caused the final failure, supported by evidence from the case. It differs from an **investigation candidate**, which is about which request to look at.

**Error propagation**
How a failure affects the final result after being passed on, wrapped or converted upstream.

**Responsibility directory**
The settings that give the responsible team and shift rules by tenant, environment, operation and service.

**Claiming an alert**
An authorized person confirms that they are taking over an internal alert. This stops that alert's escalation. Case ownership, replies and closing are handled separately.

**System phrase code**
A stable identifier for a fixed sentence that the server writes itself, such as a next step or an evidence gap. Interfaces in other languages use it to find the translation. It differs from on-screen error codes and API error codes.
