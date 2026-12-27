# Workspace tab checks

From the repository root, run the bounded check and the saved Go fuzz cases.

```sh
go test ./internal/ui/model -run '^(TestTabManagerAllTransitions|FuzzTabManager)$' -count=1
```

For a longer search, run the native Go fuzzer.

```sh
go test ./internal/ui/model -run '^$' -fuzz '^FuzzTabManager$' -fuzztime=30s -parallel=2
```

The bounded check enumerates the launcher and every ordered subset of three
removable tabs, with each possible focus. It requires 49 states and 784
transitions. The model tracks focus by ID. A new tab preserves focus, a
duplicate activates the original tab, and closing the focused tab selects
its predecessor. Invalid indices and attempts to close the launcher have
no effect.

The fuzzer checks up to 256 commands per input. The low four bits of each
byte select an operation. Values 0–3 add the launcher ID or one of the three
run IDs. Values 4–9 activate indices −1 through 4, and 10–15 close those
indices. Failures include the input prefix in hex. Go saves minimized inputs
under `internal/ui/model/testdata/fuzz/FuzzTabManager/`. Replay a saved case
with the command Go prints, or replace CASE with its filename below.

```sh
go test ./internal/ui/model -run '^FuzzTabManager$/^CASE$' -count=1
```
