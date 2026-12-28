# Contributing to SentinelProxy

1. Clone the repository and keep raw datasets or model binaries outside Git.
2. Run Python compile and pytest checks, Go tests (`go test -count=1 ./...`), and TypeScript typechecks (`npx tsc --noEmit`).
3. Keep database event timestamps in UTC `TIMESTAMPTZ`, and keep calendar dates and numbered labels out of Markdown docs and commit messages.
4. Record every meaningful change with sequential IDs (`CHANGE-XXX`, `SESSION-XXX`).
