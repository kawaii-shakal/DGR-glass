# Repository Guidelines

## Project Structure

DGR Glass is a local OBS donation widget. The root Go package contains goal calculations, persistence, and HTTP handlers in `main.go`. DonationAlerts polling and duplicate detection live in `da.go`.

Go embeds `web/` at build time. The OBS overlay uses `index.html` and `overlay.js`. The control panel uses `panel.html` and `panel.js`. Keep README screenshots in `preview.png` and `docs/`.

## Build, Test, and Development

Run commands from the repository root with Go 1.26.10 and Node.js with built-in test support.

- `go run .` starts the local server. Open `http://127.0.0.1:18767/web/panel.html` for controls or `http://127.0.0.1:18767/web/` for the 480 × 480 overlay.
- `go test ./...` runs the Go tests.
- `node --test overlay.test.cjs` runs the overlay animation test.
- `GOOS=windows GOARCH=amd64 go build -o DGR-Glass.exe .` builds the Windows x64 executable from a POSIX shell.

Restart `go run .` or rebuild after editing `web/`. To test palette overrides, put `theme.css` beside the compiled executable and refresh the browser source.

## Coding Style

Format Go files with `gofmt`. Use tabs for Go indentation and short, descriptive names. Keep money in integer kopecks. Preserve exported field names consumed by JavaScript through `/state`. Use two-space indentation, camelCase, and single-quoted strings in JavaScript.

## Testing Guidelines

Add Go cases to `main_test.go` using `TestXxx` names. Use descriptive `node:test` cases in `overlay.test.cjs`. No coverage threshold is configured.

Check exact targets, carryover, and duplicate donations when changing goal logic. With a 100 ₽ start and 10 ₽ step, 350 ₽ should trigger MULTISHOT ×3 and leave 20 ₽ toward 130 ₽. Manual donations affect saved progress, so use a test profile.

## Commits and Pull Requests

Use short, action-oriented subjects. Recent commits mostly use Russian, such as “Добавить настройку цены и шага рюмки”. Describe the change, list tests run, link related issues when applicable, and include screenshots for visual changes.

Never commit local progress files or the plaintext OAuth token in `dgr-glass.json.token`.
