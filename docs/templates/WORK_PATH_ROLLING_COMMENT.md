# Work-Path Rolling Recovery Comment – Template

Adaptiert aus dem [Lenovo Rolling-Comment-Template](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/templates/WORK_PATH_ROLLING_COMMENT.md) am Referenzstand 2026-12-11. Ein aktives Ledger pro Issue; Archivierung und Schreibprotokoll siehe [GITHUB_HOWTO](../GITHUB_HOWTO.md). Alle Platzhalter durch belegte Fakten oder unknown/not run/N/A mit Grund ersetzen. Keine privaten Daten, Zugangsdaten oder privaten Chat-URLs.

## Chat-Provenienz

Nach bekanntem GitHub-Issue und Work-Path-Auswahl, vor substantieller Arbeit, frische Suchmarke `FMHC<issue-number>CHAT<12 uppercase random hex digits>` erzeugen (sechs sichere Zufallsbytes, soweit verfügbar). Exakt als normal sichtbare Chatnachricht ausgeben, danach dieselbe Marke ins Ledger. Wenn kein sicherer Generator verfügbar, not issued mit Grund; keine erfundene frühere ID. Dies ist nur ein Suchmarker, keine interne ChatGPT-ID, Authentifizierung oder Eigentumsnachweis. Neue Ausführungschats chronologisch ergänzen, ursprünglichen Marker nie ersetzen. Sucherfolg nur user-confirmed; sonst unverified.

## Kanonische aktive Kommentarstruktur

```markdown
<!-- FMHC_ROLLING_LEDGER_V1 -->
## FMHC-<issue> — Rolling Development & Recovery State

**Revision:** <n>
**Archive head:** <verified archive comment ID/link | none>
**Last heartbeat:** <UTC timestamp>
**Agent-State:** ACTIVE | WAITING_FOR_GITHUB | BLOCKED_EXTERNAL | IDLE | STOPPED | COMPLETED
**Issue:** #<number>
**Authorization:** <scope, source, timestamp if observed>
**Base main:** <sha>
**Work branch:** work/FMHC-<number>
**Current work head:** <sha/status>
**Last product checkpoint:** <sha/status>
**Target version/profile:** <version/profile | not assigned>
**Current phase:** <phase>
**Next action:** <exact next action>

### Chat origin
- Execution platform:
- Originating Work-Chat-ID:
- Originating marker visibly posted: yes/no/unverified
- Additional execution chats: chronological markers
- Search confirmation: user-confirmed/unverified/unavailable

### Work-Path decision and scope
- Reason, allowed changes, excluded/protected paths and constraints:
- Product decisions, acceptance criteria:
- Active recovery facts and open risks:

### Validation plan
- Test owners and focused RED/GREEN:
- Safety/contract propagation/change impact:
- Full-worktree, native and actual device evidence needed:
- Release/acceptance gates or N/A with reason:

### Readable update
- Checkpoint:
- Progress:
- Tests:
- Outstanding:
- Limitations:
- Next:

### Checkpoint <n> — <UTC>
- Commit SHA, changed files, completed scope:
- Actual validation (command, SHA, passed/expected, evidence):
- Failure/experiment, correction, outstanding work:
- Next:

### Development Completion
- Exact tested SHA, attempt IDs, PASS/FAIL/BLOCKED/NOT RUN:
- Test counts, logs, native/device evidence, outstanding:

### Candidate Entry
- PASS/BLOCKED/N/A with reason, exact SHA, expected diff, evidence:

### Candidate attempt <n>
- SHA/ref/run, actual status, failed gate and correction:

### Release
- Version, run, PR, tag, artifact, status or N/A:

### Final Release Verification
- PR number/link, pinned base/head, pre-merge native acceptance and exact PR-CI:
- merge SHA/main SHA, integration ancestry, delete_branch_on_merge setting, actual head-branch absence, exact main-push CI run and gate:
- main, merge/commit/tag, artifacts (sizes/SHA-256), actual gates, cleanup:
- Owner/native/device acceptance: pending/accepted/not required:
- Issue status:

### Measurement ledger
| Event | UTC / duration | Evidence |
|---|---|---|
| User authorization | | |
| Issue creation / Work-Path selection | | |
| Checkpoint / test / workflow events | | |
| Final verification | | |

### Counters
- Checkpoints, Development Completion attempts/failures, Candidates, releases:

### Evidence audit
- Sources, exact validator totals, each error/failure/limitation linked:
- Timing anchors and provenance (model/effort only if relevant, user-reported vs runtime vs unknown):
- Singleton headings/unique numbered attempts, no stale contradictions:
- Archive chain checked, remaining uncertainties:

### Plan-conformance assessment
- PASS / PASS WITH CORRECTION / FAIL:
- Deviations, remaining acceptance, exact next action:
```

Update singleton sections in place; one numbered block per actual attempt/checkpoint, not one per heartbeat. Keep current active state compact, prior exact bodies in verified archive chain. Preserve evidence and cumulative chronology; do not silently delete failures or substitute vague PASS for counts. Distinguish Git commit, ref update, workflow creation, gate result, promotion, release and actual owner acceptance. If no release machinery exists or phase does not require release, mark appropriate sections N/A or NOT RUN truthfully.

## Heartbeat and state semantics

- ACTIVE: active interactive work at recorded timestamp; max ca. 3 minutes since previous persisted heartbeat. Update immediately before longer/riskanter Sequenz. If no new finding, truthful liveness only; no heartbeat commits.
- WAITING_FOR_GITHUB: exact independently verified queued/in_progress Actions run ID/link and next check; not a claim of interactive background work.
- BLOCKED_EXTERNAL: actual observed external outage or inaccessible write path with last verified SHA; if write fails report outside ledger and reconcile on resume.
- IDLE / STOPPED: no interactive work continuing (pause/end of turn/interruption when known); precise next action.
- COMPLETED: authorized implementation lifecycle and required technical verification complete, required pre-merge owner/native acceptance satisfied (or justified N/A), PR merged, integrated Head-Branch deletion verified, exact main-push CI PASS. Issue closure independently verified or immediately pending final readback; missing gate means not COMPLETED. Documentation-only exception per Development Guidelines. No claim of release where none occurred.

ACTIVE older than ca. 3 minutes is missed heartbeat. Older than ca. 5 minutes with no running verified workflow indicates interrupted interactive work; verify current state, resume from persisted GitHub evidence. New chat reads current main, issue/ledger/archive, work head/checkpoint and referenced runs; new visible Work-Chat-ID; immediately ACTIVE update. No auto-resume of unauthorized backlog or device mutation.

## Completion audit

Before closure verify title/Issue, scope, source history, actual counts, exact SHA/run evidence, archive and readback, status consistency, required pre-merge owner/native acceptance, PR merge, actual head-branch deletion and exact main-push CI PASS for executable work. For a pure documentation-only issue follow the documented exception. Update same active comment to terminal state, do not add redundant final comment. Missing evidence explicitly named, failed/blocked gates never GREEN. For a live FRITZ!-device test distinguish read-only observation, controlled test and actual Recovery; no unapproved intervention.
