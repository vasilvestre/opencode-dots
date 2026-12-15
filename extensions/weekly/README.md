# Weekly report

One Markdown report per client each ISO week, read from GitHub only (docs/use-cases.md).

```text
bin/weekly-report    what the dot shipped for the repositories you name
bin/weekly-reports   writes STATE_DIR/reports/NAME/<year>-W<week>.md for each reports.list line
```

`reports.list` is local and gitignored: `NAME OWNER/REPO...`. Nothing is sent. Call them
with `bin/ext weekly weekly-reports`.
