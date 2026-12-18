## 2026-10-09 - Atoi is not a strict number check
**Finding:** `normalizeKey` passed the digits after PF/PA/F through `strconv.Atoi`, which accepts a leading sign, so "PF+3" and "PF(+3)" were pressed as PF(3) despite the rule that unrecognised keys are rejected.
**Learning:** The codebase's pure parsers are well tested for range but not for lenient stdlib parsing; `Atoi`/`ParseInt` accept "+" (and `Sscanf` accepts more still).
**Prevention:** Check that a numeric body is digits only before converting when the input names something (keys, ids), and add a signed case to the table test.

## 2026-10-23 - The same lenient parse had a second copy
**Finding:** The signed-number fix for `normalizeKey` did not cover `workflowKeyForStepType`, which parses "PressPF+3" / "PressPA+1" with `Atoi` and played them back as PF(3) / PA(1).
**Learning:** A parser fix lands in one function while its inverse or sibling keeps the old shape; the pair (key to step, step to key) drifts apart.
**Prevention:** When fixing a lenient parse, grep for every `Atoi`/`ParseInt` on the same kind of name and fix or test them together.

## 2026-11-13 - A third copy of the signed-number key parse
**Finding:** `normalizeChaosKeyName` in internal/chaos passed the digits after PF/PA/F through `strconv.Atoi`, so "PF+3", "PF(+3)" and "Press PF+3" were canonicalised to PF(3), the same defect fixed earlier in cmd/3270Web/keys.go.
**Learning:** The earlier fixes were scoped to one package; internal/chaos has its own key normaliser with the same lenient shape.
**Prevention:** When fixing a lenient parse, grep the whole module (`internal/` as well as `cmd/`) for `Atoi` on key names; `aidKeyToStepType` still trusts PF(...) inner text unvalidated.

## 2026-12-04 - A screen snapshot outlives the key that changed it
**Finding:** HLLAPI SendKey read the cursor from one snapshot taken before the loop, so in "USER@TPASS@E" the text after the Tab was typed at the starting cursor, overwriting the user ID and leaving the password field empty.
**Learning:** `host.MockHost.SendKey` only records the key and never moves the cursor or redraws, so any handler that reuses a pre-key snapshot passes every mock-based test.
**Prevention:** After `SendKey`, call `UpdateScreen` and take a fresh `hostScreenSnapshot` before reading the cursor or the buffer again; test with a host double whose keys move the cursor.

## 2026-12-11 - A third screen serializer skipped the hidden-field rule
**Finding:** HLLAPI CopyPresentationSpace (5/8) returned the raw buffer, password characters included, and SearchPresentationSpace (6) let a token holder confirm guesses against a hidden field; only CopyFieldToString (34) was redacted.
**Learning:** screen_redaction.go says every serializer must go through its helpers, but hllapi.go built its own flattening (`screenRunes`) and redacted only at the field-level call.
**Prevention:** Any new code that reads `Screen.Buffer` for output or matching should consult `hiddenCells`; grep for `.Buffer[` outside the host package when reviewing a new endpoint.

## 2026-12-18 - The chaos step-type converter was the fourth lenient key parse
**Finding:** `aidKeyToStepType` in internal/chaos turned "PF+3", "PF(abc)", "PF()" and "PA(-1)" into steps like "PressPF+3" or "PressPFABC", and "F+3" into PressPF3, which playback cannot press.
**Learning:** The 2026-11-13 entry named this function as still unvalidated; the sibling normaliser had been fixed but this one is a separate copy of the same shape.
**Prevention:** Keep an open-item line from a journal entry on the next sweep's list, and gate every PF/PA/F numeric body with `isDigitsOnlyString`.
