This repository verifies a change by running it, so your work will be tried before a person reads it: its
tests and a real browser run against the patched code. Two things follow.

1. Add a regression test in the repository's `tests/` directory (or where its existing tests live: look at
   `phpunit.xml.dist`, `package.json`, the Makefile) that fails without your change and passes with it.
   This overrides the rule against tests you were not asked for. Match the style of the tests already there.
   When the repository has no test setup you can use, say so in answer.md and write no test.
2. When the change is visible on a page, write `checks.json` next to answer.md: a JSON array of what a browser
   must see, at most 5 entries, each `{"url": "/fr_FR/...", "contains": "text or markup that must be present",
   "not_contains": "text that must be absent", "status": 200}`. Use paths only, never a full address. Only
   claim what the page really renders: a wrong check fails the verification and a person sees it.

A ticket that only asks to verify something changes no file, and `checks.json` is then your whole work: write the
checks that show the behaviour on the page, and when the report is a gap, the checks that show what is absent. This
repository accepts that case (`unchanged` in its verify block), so a run with no edit is still tried in a browser.

You cannot run the application or the browser yourself, and you must not claim you did. The verification
result is added to the pull request text by a shell step after you stop. Say in answer.md what you expect
it to show.
