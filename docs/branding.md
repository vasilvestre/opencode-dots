# Branding one dashboard

A dashboard instance can show a company name, an accent color and a logo. The
public repository stays generic; the values live on the machine, in
`branding.json` beside the repository root and in the `branding/` folder.

The settings apply to every page, including the sign-in page. The dashboard
reads them on each request, so a reload shows a change without restarting the
service. The configuration file and the folder are ignored by git.

## Files

Create `branding.json` at the repository root (`DOTS_HOME`, usually
`~/dots`):

```json
{
  "name": "Acme",
  "accent": "#f29e19",
  "accent_light": "#b45309",
  "logo": "logo.svg",
  "logo_light": "logo-dark.svg"
}
```

| Field | Effect |
| --- | --- |
| `name` | Brand name in the header, the page title and the sign-in page. Without it, `dots`. Maximum 80 characters. |
| `accent` | Accent color in dark theme, as `#rrggbb`. Without it, the built-in blue. |
| `accent_light` | Accent color in light theme. Without it, `accent`. |
| `logo` | Logo file for dark theme, relative to `branding/`. Without it, the brand name and the dots mark show. |
| `logo_light` | Logo file for light theme. Without it, `logo`. |

Put logo files in `branding/`. Allowed extensions are `.svg`, `.png`, `.webp`,
`.jpg` and `.jpeg`. A filename has no folder: a value with `/` or `..` is
ignored. A missing or invalid file also falls back to the text mark. The
header logo is 30 pixels tall and at most 150 pixels wide.

## Example for a white-label instance

Use the white logo on the dark theme and the dark logo on the light theme:

```json
{
  "name": "Acme",
  "accent": "#f29e19",
  "accent_light": "#b45309",
  "logo": "logo.svg",
  "logo_light": "logo-dark.svg"
}
```

Name the dark-theme logo `branding/logo.svg` and the light-theme logo
`branding/logo-dark.svg`, mode `644`.

## Routes

The page reads `GET /api/branding`, which returns the name, the colors and the
logo URLs. Logos are served from `/branding/logo` and `/branding/logo-light`.
These routes need no sign-in so the sign-in page keeps the brand. They only
read local files configured above and never list the `branding/` folder.

## Next

```bash
mkdir -p branding
cp /path/to/logo.svg branding/logo.svg
cp /path/to/logo-dark.svg branding/logo-dark.svg
# write branding.json with the JSON above, then reload the dashboard
```
