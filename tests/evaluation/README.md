English | [繁體中文](README.zh-TW.md)

# Batch 15 synthetic assessment evaluation

One set of synthetic events checks the model's decision and the person on duty separately. The tests run locally, connect to no model and send no alert. The [default answers](../../fixtures/evaluation/responses.json) are handwritten model output. A pass means that the evaluation can be replayed. It says nothing about a real model's accuracy or the [pilot targets](../../docs/requirements/fault-routing.md) (Chinese).

## Replaying and trying another model

At the root of an isolated copy in the physical `~/workspace/`, set cache and temporary paths as in the [verification guide](../../docs/en/guides/verification.md). Run the baseline first, then output the eight masked model inputs.

```sh
go test -count=1 -v ./tests/evaluation
mkdir -p .local
go test -count=1 -v ./tests/evaluation -run '^TestEvaluation$' -args -packets > .local/evaluation.log
grep '^{' .local/evaluation.log > .local/packets.jsonl
```

Each line has a case `id`, the production prompt `instructions` and this round's `packet`. Give only the last two to the model. Keep the id on the evaluation side for matching, so that the expected answer, directory or shifts are not revealed. This input offers no follow-up queries. After changing the model, prompt or version, write the final [AgentResponse](../../docs/architecture/openapi.yaml) of each case into one JSON object keyed by id, in the format of the default answers. Keep the output in the isolated copy and run the command below.

```sh
go test -count=1 -v ./tests/evaluation -run '^TestEvaluation$' -args -predictions "$PWD/.local/predictions.json"
```

Each part scores up to eight, one point per case. A missing answer, wrong id, wrong format or any wrong judgement fails the test. Use `-count=1` to avoid an old test cache.

| Case | Synthetic situation | Expected assessment and action |
|---|---|---|
| 01 | Entry → application → verification, and verification throws an exception | Cite the verification failure and find the person on duty in the identity team |
| 02 | The application times out waiting for verification | State the gap, blame nothing downstream, coordinate by hand |
| 03 | The entry calls the application and verification, and only the write fails | Point to the application service and leave out the successful verification branch |
| 04a, 04b | Two operations from different entries depend on the storage service | Each finds the same storage service and team, with different service aliases |
| 05 | A required field was left empty | Explain the refusal and assign no faulty system |
| 06 | Only the entry reported, without downstream logs | State the gap, give a next step and guess no system |
| 07 | A verification exception, unclaimed for five minutes | Still point to verification, and find the next level on duty by the P1 schedule |

## What is scored

- **Assessment**: a production evidence package is built from synthetic events, parsed by the production contract, its citations checked and its confidence reordered. The first choice must match an independent label, cite that service's failure and have a next step. Without enough evidence, hypotheses must be empty and the gap explained. The tests do not judge the meaning of the text, how good the other candidates are, or whether a suggestion can be passed on as it is. A person still has to review these.
- **Location and shifts**: the production fault graph, responsibility matching, escalation minutes and shifts give the system, team and person. Each case sets the time and that nobody has claimed. When two cases share a service, each identifies it on its own, and cases are not merged. Real rights, delivery, claims and escalation are checked by the [C54–C56 integration tests](../service/routing_test.go).
- **Negative cases**: `TestWrongPredictionsFail` changes right answers so that they blame the service that passed the error on, cite something that does not exist, cite only the entry, use the original name, or blame downstream for a timeout, and confirms that each is refused. To try it, change `suspectedSystem` of 01 to `SVC-B`. The assessment should drop to 7/8 and the contact stay at 8/8.
