---
name: Grodt
description: A calm, self-hosted portfolio tracker for people who invest every month.
colors:
  page: "#f3f4f6"
  panel: "#ffffff"
  raised: "#ffffff"
  ink: "#111827"
  muted: "#636a76"
  brand-tint: "#f3f4f6"
  track: "#e9ebef"
  segment: "#ffffff"
  hairline: "#e5e7eb"
  field: "#868d99"
  danger: "#b42318"
  forecast: "#e2701d"
  forecast-text: "#b4530f"
  series-1: "#2a78d6"
  series-2: "#eb6834"
  series-3: "#6250d6"
  series-4: "#eda100"
  series-5: "#e87ba4"
  series-6: "#008300"
  series-7: "#e34948"
  series-cash: "#1baf7a"
  series-other: "oklch(0.7 0 240)"
  page-dark: "#0f1012"
  panel-dark: "#18191c"
  raised-dark: "#212327"
  ink-dark: "#f3f4f6"
  muted-dark: "#9ca3af"
  brand-tint-dark: "#26282c"
  track-dark: "#26282c"
  segment-dark: "#3a3d42"
  hairline-dark: "#2c2f34"
  field-dark: "#767d89"
  danger-dark: "#f97066"
  forecast-dark: "#f08a3c"
  forecast-text-dark: "#f08a3c"
  series-1-dark: "#3987e5"
  series-2-dark: "#d95926"
  series-3-dark: "#9085e9"
  series-4-dark: "#c98500"
  series-5-dark: "#d55181"
  series-6-dark: "#0ca30c"
  series-7-dark: "#e66767"
  series-cash-dark: "#199e70"
  series-other-dark: "oklch(0.5 0 240)"
  backdrop: "color-mix(in oklch, black 45%, transparent)"
typography:
  display:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "2rem"
    fontWeight: 600
    letterSpacing: "-0.02em"
    fontFeature: "tnum"
  headline:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 600
    letterSpacing: "-0.01em"
  title:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 600
  body:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.4
    fontFeature: "tnum"
  label:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
  body-strong:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "1rem"
    fontWeight: 500
    lineHeight: 1.4
    fontFeature: "tnum"
  sheet-title:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 600
  small:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 400
  badge:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 500
  amount:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "2.75rem"
    fontWeight: 600
    fontFeature: "tnum"
rounded:
  swatch: "4px"
  chip: "6px"
  control: "8px"
  card: "12px"
  pill: "999px"
spacing:
  hair: "0.125rem"
  xs: "0.25rem"
  sm: "0.5rem"
  snug: "0.375rem"
  md: "0.75rem"
  cozy: "0.625rem"
  base: "1rem"
  card: "1.25rem"
  section: "1.5rem"
  lg: "2rem"
  xl: "2.5rem"
motion:
  duration-quick: "180ms"
  duration-base: "200ms"
  duration-sheet: "240ms"
  duration-slide: "240ms"
  duration-lift: "280ms"
  duration-pulse: "1.2s"
  easing-standard: "cubic-bezier(0.2, 0.8, 0.2, 1)"
  easing-out: "ease-out"
  easing-pulse: "ease-in-out"
shadow:
  menu: "0 8px 24px color-mix(in oklch, black 12%, transparent)"
  tooltip: "0 4px 12px color-mix(in oklch, {colors.ink} 8%, transparent)"
  segment: "0 1px 2px color-mix(in oklch, black 8%, transparent)"
  knob: "0 1px 2px color-mix(in oklch, black 20%, transparent)"
size:
  row: "4.5rem"
  choice-row: "3.75rem"
  group-row: "3rem"
  control: "3rem"
  touch: "2.75rem"
  chip: "2rem"
  icon: "1.5rem"
  icon-small: "1.25rem"
  tick: "1rem"
  avatar: "2.5rem"
  avatar-small: "2.25rem"
  avatar-medium: "3.5rem"
  avatar-large: "4.5rem"
  switch-width: "2.875rem"
  switch-height: "1.75rem"
  switch-knob: "1.375rem"
  menu-min: "10rem"
  popover: "22rem"
  kit-height: "12rem"
  sheet: "26rem"
  sidebar: "14rem"
  sidebar-collapsed: "4.5rem"
  column: "48rem"
  column-wide: "64rem"
z:
  nav: 10
  menu: 30
  tooltip: 40
breakpoint:
  wide: "48rem"
components:
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.page}"
    rounded: "{rounded.control}"
    height: "3rem"
    width: "100%"
  button-primary-disabled:
    backgroundColor: "{colors.track}"
    textColor: "{colors.muted}"
    rounded: "{rounded.control}"
    height: "3rem"
    width: "100%"
  button-action:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.page}"
    rounded: "{rounded.control}"
    padding: "0.5rem 1.25rem"
  button-secondary:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0.5rem 1.25rem"
  button-danger:
    backgroundColor: "{colors.danger}"
    textColor: "{colors.page}"
    rounded: "{rounded.control}"
    height: "3rem"
  button-text:
    textColor: "{colors.ink}"
    typography: "{typography.label}"
    padding: "0.25rem 0"
  card:
    backgroundColor: "{colors.panel}"
    rounded: "{rounded.card}"
    padding: "0 1.25rem"
  hero:
    backgroundColor: "{colors.panel}"
    rounded: "{rounded.card}"
    padding: "1.25rem"
  row:
    height: "4rem"
    padding: "0.5rem 0"
  input:
    backgroundColor: "{colors.raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    height: "3rem"
    padding: "0 1rem"
  group:
    backgroundColor: "{colors.raised}"
    rounded: "{rounded.card}"
  group-row:
    height: "3rem"
    padding: "0.375rem 0.875rem"
  switch:
    backgroundColor: "{colors.track}"
    rounded: "{rounded.pill}"
    width: "2.875rem"
    height: "1.75rem"
  switch-on:
    backgroundColor: "{colors.ink}"
  amount:
    textColor: "{colors.ink}"
    typography: "{typography.display}"
  date-pill:
    backgroundColor: "{colors.brand-tint}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0.375rem 0.75rem"
  day-selected:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.page}"
    rounded: "{rounded.pill}"
    size: "2.5rem"
  chips:
    backgroundColor: "{colors.track}"
    rounded: "{rounded.control}"
    padding: "0.125rem"
  chip:
    textColor: "{colors.muted}"
    rounded: "{rounded.chip}"
    height: "2rem"
    padding: "0 0.75rem"
  chip-selected:
    backgroundColor: "{colors.segment}"
    textColor: "{colors.ink}"
  nav-item:
    textColor: "{colors.muted}"
    rounded: "{rounded.control}"
    height: "2.75rem"
    padding: "0 1rem"
  nav-item-active:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.page}"
  badge:
    textColor: "{colors.muted}"
    rounded: "{rounded.pill}"
    padding: "0 0.5rem"
---

# Design System: Grodt

## Overview

**Creative North Star: "The Yearly Statement"**

Grodt looks like a well-kept statement from a careful bank: ink on white cards over a light grey page, figures in tabular columns, nothing that flashes. It takes the category's clean card layout and removes its accent and its loud gain colours, so the month's plan and the habit read before market movement. A user opens it once a month, records what they bought, glances at the result and closes it. Nothing on the screen asks them to come back sooner.

The density is calm: tall rows (4.5rem), one narrow column (48rem at most), small section headings over one card each. Ink does the work that a brand colour does elsewhere: the text, the solid button, the active tab, the chart line and the focus ring. Colour is kept out of the frame. It lives only where a chart has to tell categories apart, in the avatars, in errors, and later in the forecast band.

The system font is a deliberate choice. It is native on every platform (San Francisco on Apple devices, close to Inter), it needs no font file in the binary, and it avoids the Inter look that AI tools default to. Tabular figures are on everywhere. Light is the default; dark follows the system and mirrors the same roles.

**Key Characteristics:**
- Ink (#111827) as the only accent; no brand hue.
- White cards with a 12px radius and no border on a light grey page.
- Gains and losses carry an arrow (▲ or ▼), never a colour.
- Tabular figures throughout, in the system font.
- Flat surfaces; a shadow only on what floats.
- Dashed means stale.

## Colors

A neutral palette in ink and greys, with colour held back for categories, errors and the forecast.

### Primary
- **Statement Ink** (#111827; #f3f4f6 in dark): text, the solid button, the active navigation item, links, the chart line, the focus ring, a portfolio's avatar and the checked icon choice. It is the brand colour (`--brand`) and the text colour (`--text`) at once.

### Tertiary
- **Forecast Orange** (#e2701d; text #b4530f; #f08a3c in dark): reserved for the forecast band of the plan-led Home. Nothing uses it yet. It is close to the second donut slice (#eb6834); revisit that slice when the forecast ships.

### Neutral
- **Ledger Grey** (#f3f4f6; #0f1012 in dark): the page behind the cards, and the text on an ink button.
- **Paper White** (#ffffff; #18191c in dark): cards, the hero, the sidebar and the bottom bar.
- **Raised White** (#ffffff; #212327 in dark): sheets, menus, tooltips and inputs. In light it equals the card; in dark it sits one step above.
- **Quiet Tint** (#f3f4f6; #26282c in dark): a transaction's tile, an info button while its popover is open.
- **Track Grey** (#e9ebef; #26282c in dark): the chosen pill of a segmented control and the quiet tint, a step darker than the page so it reads on a card.
- **Segment White** (#ffffff; #3a3d42 in dark): the chosen chip in a segmented control. No longer the chosen chip's ground since 2026-12-05; the switch's off knob still uses it.
- **Hairline** (#e5e7eb; #2c2f34 in dark): the navigation's edge, quiet buttons' borders, badges, the line over a form inside a card. Not cards or rows (since 2026-12-03).
- **Field Grey** (#868d99; #767d89 in dark): input borders, 3:1 against white.
- **Muted Slate** (#636a76; #9ca3af in dark): secondary text, inactive tabs, hints, a flat return, the chart's start line.

### Semantic
- **Danger Red** (#b42318; #f97066 in dark): errors, an invalid field's border, and the destructive button. Nothing else.

### Categorical (charts only)
- **Series 1 to 7, Cash and Other** (`--series-*`, with dark variants in the stylesheet): the donut's slices, instruments in order, then cash and Other. Checked with a colour-vision validator in both themes; adjacent slices need the legend beside them.
- **Avatar palette**: eight hues at one lightness and chroma (`oklch(0.5 0.12 h)`, h = 25, 60, 145, 185, 230, 270, 310, 350), white initials, the same colour for the same name. A brokerage's avatar; never a figure.

### Named Rules
**The Arrow, Not Colour Rule.** A gain and a loss (a change or a return) are told apart by an arrow before the figure, ▲ up and ▼ down, in ink at about 0.7 of the figure's size, in place of its + or −; flat is muted, with no arrow. Never green or red for a figure, a pill or a chart line.

**The Colour Has a Job Rule.** Colour appears only for categories in a chart, in avatars, for errors and destructive actions, and (later) for the forecast. Anywhere else it is ink or grey.

**The Danger Is Danger Rule.** Danger red is for an error or a destructive action only, never for a loss or a warning.

## Typography

**Display Font:** system-ui (with -apple-system, Segoe UI, Roboto, sans-serif)
**Body Font:** the same stack
**Label/Mono Font:** the same stack; monospace only for an emergency kit's text

**Character:** One family, the platform's own, set with tabular figures so every column of money lines up. Hierarchy comes from size and weight (400, 500, 600), not from a second face.

### Hierarchy
- **Display** (600, 2rem, -0.02em): a hero's value. One per screen. Home's net worth is 2.75rem.
- **Headline** (600, 1.5rem, -0.01em): a screen's title. A sheet's title is 1.25rem.
- **Title** (600, 0.9375rem, no case change): a section's heading above its card; block headings in plugin views at 1rem.
- **Body** (400, 1rem, 1.4): rows, values and prose. A row's title and value at 500.
- **Label** (400, 0.875rem): a row's second line, hints, captions, chips, a return in brackets (500). Badges at 0.75rem, 500.

### Named Rules
**The Tabular Rule.** Figures are always tabular (`font-variant-numeric: tabular-nums` on the body). The server formats every amount; the type must hold `1 234,56 Ft` and `€1,234.56` equally.

**The No Shouting Rule.** Headings keep their case and their letter spacing. No uppercase labels above headings.

## Layout

One column, at most 48rem wide, centred; Wealth's is at most 64rem, and from 64rem of column its Portfolios and Brokerages sit side by side, each a card of rows (stacked below that). On a phone (below 48rem) the navigation is a capsule floating over the bottom edge, every tab its icon over its label, and the main column is padded 1.5rem by 1rem, with room for the bar. From 48rem up, the navigation is a sticky left sidebar (14rem, or 4.5rem collapsed) and the main column is padded 2.5rem by 2rem. Its collapse control is an icon at the bottom (the panel icon, with no hover highlight), with the words in a tooltip, and the `[` key toggles it.

A screen is a title, then sections: a small heading (0.5rem above its card) over one card, 1.5rem between sections; the hero takes 2rem below it. Inside a card, rows are at least 4.5rem tall with no line between them; the card pads 0.5rem at the sides and 0.25rem at the top and bottom, and each row 0.75rem at its sides, so the rows set the rhythm. The spacing steps are 0.25, 0.5, 0.75, 1, 1.25, 1.5, 2 and 2.5rem.

Sheets come from the bottom on a phone and sit centred at 26rem on a wide screen. Touch targets are at least 2.75rem.

## Elevation & Depth

Flat by default. Depth is tonal: a grey page, white cards with no border, and in dark a raised step (#212327) for sheets and menus. A shadow appears only on something that floats over the content or is lifted out of a track.

### Shadow Vocabulary
- **Menu** (`box-shadow: 0 8px 24px color-mix(in oklch, black 12%, transparent)`): the "more" menu over a detail screen.
- **Tooltip** (`box-shadow: 0 4px 12px color-mix(in oklch, var(--text) 8%, transparent)`): the chart's scrub tooltip.
- **Segment** (`box-shadow: 0 1px 2px color-mix(in oklch, black 8%, transparent)`): the chosen chip, lifted out of its track.
- **Backdrop** (`color-mix(in oklch, black 45%, transparent)`): behind a sheet.

### Named Rules
**The Ground, Not Shadow Rule.** A card is set off from the page by its ground alone, never by a border or a shadow; rows inside it by their spacing, never by a line.

## Shapes

Gently rounded, in two sizes: 12px for cards, the hero, sheets, menus and a transaction's tile; 8px for controls (buttons, inputs, nav items). Avatars and icon buttons are circles; badges, pills and skeleton bars are fully rounded. Borders are 1px: hairline for structure, field grey for inputs. A dashed border means stale, on a badge and on nothing else. Line icons are drawn in the text colour, with round caps and joins.

## Components

### Buttons
Few, solid and quiet: one ink button leads a view, the rest stay out of its way.
- **Shape:** gently rounded (8px).
- **Primary:** ink ground, page-coloured text, 600, full width, 3rem tall, 1.5rem above it. The form's one main action, named for what it does ("Add portfolio", "Change password"; "Save" on an edit). Disabled, it takes the track ground and muted text: it stays disabled until every required field is filled and valid, and on an edit until something changed (see Forms and Sheets).
- **Action:** the same ink ground, sized to its label (0.5rem by 1.25rem), for a view's main action outside a form. In a card of rows, a row's action is always the secondary one.
- **Secondary:** card ground, ink text, hairline border. In a row, an action is always this quiet one; in a section's header, an action is an icon button (below). A wide variant (3rem, full width) sits under a form's primary, such as Remove.
- **Danger:** danger red ground, page-coloured text, full width; the confirm of a delete only.
- **Text:** ink, 600, no ground ("See all"); "See all" sits centred under the rows.
- **A capped list's end:** a list that grows with use (transactions, holdings, lots, backups) shows its first rows and ends, under them, in "See all", centred, text only, without a count and without a line above it, a link to a screen of its own that lists every row; never in its section's header, and never expanded in place. A list the user builds (portfolios, brokerages) is never capped.
- **Icon button:** a 2.75rem circle, ink icon. A section's header holds its actions as these, with no ground or border at rest, at the end of the heading's row: a plus to add, and any other action in a More menu (the `more` icon) beside it, such as "Reorder portfolios"; each named for a screen reader and in a tooltip ("Add portfolio", "More").

### Chips
- **Style:** a segmented control is a row of quiet pills sized to their labels, at the start of its row, with no track: muted text at 0.875rem, 2rem tall, fully rounded.
- **State:** the chosen pill is ink at 600 on the track tint; no tick and no shadow. **Width:** one row; when its options don't fit, it scrolls sideways with no scrollbar, and choosing a partly hidden one scrolls it into view. On a chart, the range switch spreads the same pills across the chart's width (see Hero).

### Cards / Containers
- **Corner Style:** 12px.
- **Background:** paper white (#18191c in dark).
- **Shadow Strategy:** none; see Elevation & Depth.
- **Border:** none (was 1px hairline; see The Ground, Not Shadow Rule).
- **Internal Padding:** 0.5rem at the sides and 0.25rem at the top and bottom; rows give the vertical rhythm. A form inside a card pads 1rem top and bottom, below a hairline. A group (its small title, its card and its note) keeps 1rem from what is above and below it.

### Inputs / Fields
- **Style:** 3rem tall, 1px field-grey border, 8px radius, raised ground, 1rem padding; a bold label above, a muted hint (0.875rem) below.
- **Focus:** a 2px ink outline, 2px out, as on every focusable thing. Nothing is focused for the user: a sheet or a page of it that opens puts the focus on its first control only when that is a field to type in or pick from; otherwise on itself, without a ring, so no row or button looks chosen before it is touched.
- **Error / Disabled:** an invalid field's border turns danger red, with the error in danger red under it.
- **Select:** the browser's list in our field: the browser's own look is off (Safari ignores our height with it on), and a muted chevron-down sits at the end, 1rem in.
- **Grouped rows:** what has a sensible default (a currency, an account, a portfolio, a date, an icon, a flag) sits in a grouped card: a 1px hairline, 12px radius, rows at least 3rem tall divided by hairlines, the label (500) on the left and the value (muted) on the right, ending in a chevron. A select is the row's value; a row that opens a page is a button; a choice of a few long options is a row each with a tick on the chosen one. A small muted heading (0.875rem, 600) may sit above a group.
- **Switch:** an on/off setting is a switch at the right end of its row (2.875rem by 1.75rem, track grey off, ink on, a white knob), its label saying what "on" means ("Count in net worth"), never a negated checkbox.
- **Amount:** the amount of a cash transaction is the sheet's hero: centred, 2.75rem, 600, tabular, placeholder "0", over a short rule that turns ink on focus, with its currency as a small pill under it.
- **Date:** never the browser's date input. A row "Date" with a pill ("Today", "Yesterday", else "Tue, 24 Nov 2026" in the user's format) that opens a month calendar inline under it: the week starts on the locale's first day, today has an ink ring, the chosen day an ink disc, later days than allowed are disabled, arrows move by day and week, Page Up and Down by month, Escape closes it. A date without a day yet reads "Choose a date" in muted, opens on this month (or the last allowed one), and a required one left empty keeps the main button disabled (The Ready Button Rule). A plugin's date is the same row, in a group of its own when the plugin put it outside one.

### Navigation
- **Style:** the card ground with a hairline edge. Items are muted, with a 1.5rem line icon and the label.
- **Active:** solid ink with page-coloured text at 600, the same as the primary button.
- **Mobile:** a capsule floating 0.75rem from the sides and 0.5rem above the safe area: pill-rounded, the card
  ground at 85% with a blur behind it, a hairline edge and the menu shadow. Every tab is its icon over its label
  (0.8125rem, one line, ending in an ellipsis; the tab's tooltip holds it whole), the tabs share its width equally,
  and the active one sits on the brand tint with ink text (not solid ink, as in the sidebar).

### Rows
A card of tall rows (4.5rem, no line between them, each padded 0.75rem at its sides, 8px rounded): an avatar or tile, the title (500) over a muted second line, then the value on the right (500), with its signed gain under it at 0.875rem. A badge (a hairline pill, 0.75rem) may follow the second line. A row ends in one control: a chevron, a switch or a secondary action, never two (The One Control Per Row Rule).
- **Reorder:** rows put in order with a move-up and a move-down button each (Reorder portfolios) slide to their new places: the row moved rises over its neighbour (scaled to 1.03, on the sheet's ground with the menu shadow) in 280ms, the other slides in 240ms, both on the standard easing. No motion under reduced motion. Save stays disabled until the order differs from the saved one (The Ready Button Rule).

### Sheets
A sheet is a form or a choice over the screen: from the bottom on a phone, centred at 26rem on a wide screen. Its head is the title (1.25rem) with the close button at the right; on a page reached by drilling down, a Back chevron at the left; a text action (such as "Edit list") may sit beside the close button. It enters in 240ms (a 1.5rem rise and a fade, ease-out) over a 200ms backdrop fade; a page inside it slides in by 1rem in 200ms. No motion under reduced motion.
- **Scrolling:** a sheet leaves 2rem of the screen free: above it on a phone, above and below it on a wide screen. When its content is taller, only the content scrolls, edge to edge and with no scrollbar; the head and a form's main button stay in view, and the page behind stays still, even when a scroll reaches the sheet's end.
- **Preview:** a sheet that makes something with a face (a portfolio, a brokerage, an account) opens with it: a 4.5rem avatar centred over the name as typed ("New portfolio" in muted while empty), redrawn as the user types or picks an icon.
- **Pages:** a choice that needs room (an icon among eighty, a transaction's type) is a page of the same sheet, reached from a row and left with Back; a tap on a choice goes back by itself, a choice made with the keyboard stays. The fields of every page belong to one form.

Focus given back when a menu or sheet closes draws its ring only after a key, never after a tap or click (`returnFocus`).

### Choosers and pickers
- **Chooser rows:** a list of what can be made, each a row: a tile with its icon, the name (500) over one muted line saying what it is ("Money paid into the account"), a chevron; grouped under small muted headings. The whole row is the button.
- **Instrument picker:** the field is a card (a symbol tile, "VWCE · XETRA" over its name, "Change"); the picker opens with the search focused, a magnifier inside the box, then "Yours" and "In the market" as grouped rows that are themselves the buttons, a plus on what is not yours yet, and skeleton rows while the market answers.

### Hero
A scope's value today (Home's net worth, a brokerage's, an account's, a portfolio's): straight on the page, with no card. A muted label, the value at 2.75rem, then one line: the change over the chosen range (500, signed), its return in brackets ("(+3,52%)", 500; muted when flat), the range in words (muted: "past 6 months", "since the start") and an info button. The change line sits right under the value (ChangeLine, a small negative top margin). Then the chart, about 11rem tall and the full width of the column, and right under it the range switch: quiet pills sized to their labels and spread across the chart's width (muted; the chosen one ink at 600 on the quiet tint, fully rounded), with no track. No profit or paid-in lines, no return pill and no Value/Profit switch: the range "All" gives the profit since the start.

**Home (2026-12-31)**: the long-term habit. Its title, then Total (only long-term money) with its change since the start (ChangeLine with the info breakdown) and a GrowthChart, then the month: this month's plan lines as a List (portfolio icon, portfolio, target · how often; open lines first with an Invest action that opens Add transaction on that portfolio, done lines with a tick), then Year by year (GrowthBars). No legends: scrubbing shows the figures. **No pressure**: no skip, no streak, no red; a line not bought simply stays open; the action says Invest, never Buy or Record.

**The plan (2026-12-31).** /plan lists the plan lines in a Section with Add line; each line is a List row with its portfolio's icon, its portfolio (or No portfolio) and the target with how often. A line opens the Plan line sheet: portfolio, amount with currency, how often; Delete line from that sheet. No instrument and no account on a line: those belong to the transaction.

### Info popover
An info button (a 2rem circle holding the info icon, muted, ink and quiet tint while open; its hit area reaches 2.75rem) opens a small card under it: raised ground, hairline, 8px radius, the menu shadow, 22rem wide at most, 1rem padded. Its title (600), then rows of a muted label and an amount at the right, a hairline, the result (600), and one muted line at 0.8125rem. A tap outside it or Escape closes it, and focus returns to the button. The hero's works the change out:

- Value today; − Value on <the range's first day>; − Paid in; + Withdrawn; then the Change. On "All" there is no first day: Value today − Paid in + Withdrawn = Profit.
- The line: "Return +3,52%: the change ÷ (value on 3 Jun 2026 + paid in)."; on "All", "Return +34,95%: the profit ÷ what you paid in."

The same card, with a chip as its button (the closed-eye icon and "Not in net worth", muted, hairline, fully rounded), says in a detail screen's header that a portfolio is left out of net worth.

### Page header
A detail screen's header names the screens it sits under, its trail. From 48rem the trail is a row of breadcrumbs (muted links divided by "/", the menu at the end of the same row), with the avatar (3.5rem, soft: the track tint, a hairline and an ink glyph), the title at Display size with at most one chip after it, and an optional muted line under the title (a portfolio's currency, "EUR · Euro"). A trail of one screen is not a row of breadcrumbs but Back: "‹" and the parent's name in ink, as on a phone. On a phone it is a sticky bar over the screen: "‹" and the parent's name at the start, the menu at the end, the page ground at 85% with a blur behind it; once the title scrolls away it appears small and centred in the bar, and a hairline shows under the bar. A plugin's own tab gives its pages the same header: the tab's name, then the title of each earlier view; a view without a title in a leading page header shows as the tab's name. A screen without a trail keeps one row: the title, a chip, its action and its menu.

### Holdings and allocation
A portfolio's holdings and its allocation share one section, one at a time, with no tabs under the header. The heading ends in one round icon button: a pie, "Show allocation", on the holdings; on the allocation the heading reads Allocation and the button is a list, "Show holdings"; never both. In the allocation, By instrument / By asset class sits at the top of its card, at its start, above the donut.

### Sort menu
A list's sort is a Menu on a round button with the `sort` icon, at the end of the list's filter row, titled "Sort by". Its rows are the keys; the chosen one ends in an arrow for its order (`arrow-down` for high to low, `arrow-up` for low to high or A to Z), not a tick. Choosing the chosen key again flips the order; another key sorts by it in its natural order: the biggest first, names A to Z. A choice closes the menu. The pills and the sort button share one centre line; in a row the pills carry no margin of their own.

### Cash
Cash is not a section of its own on a portfolio or an account: each balance is a row at the end of the holdings, titled Cash, its second line the account and the currency (on an account, the currency's name), its value the balance, kept after the rows a See all caps. A brokerage keeps a Cash section, shown only when it has cash: no screen shows an empty Cash section.

### Last and next
A screen's state as two facts side by side, as Backups' status: a card of two columns divided by a hairline, each a muted label ("Last backup", "Next backup"), the value at 1.375rem 600 ("Today, 03:30") and one muted line ("Stored in 2 locations"); an error line in danger red under them when the last one failed; then, behind a hairline, the view's one ink action ("Back up now"). No icon disc and no colour for success.

### Chart
One series in ink whichever way it moved: a 1.75px line over a 6% ink area, a dashed muted line at the start, a muted crosshair, and a dot with a panel-coloured ring. The tooltip gives the amount, then the date. While a new range loads, the old chart stays at 50% opacity. Categories are drawn only in the donut, with its swatches (4px) in the legend.

**Growth charts** (Home): invested and growth in ink only, never series colours: invested a solid 14% ink fill, growth a diagonal hatch of 50% ink lines (a bar of it has a 50% ink edge), the value (GrowthChart) the 1.75px ink line on top. No legend and no dashed line: scrubbing shows a tip with the date or year, the value, and a solid and a hatched swatch before the growth and invested amounts, growth first as it sits on top in the chart, so the tip is the key. GrowthBars' tip sits in the chart's corner away from the finger; the other years fade.

## Forms and Sheets

Forms follow Apple's Human Interface Guidelines where they fit the web: ask for what is needed now, with everything else defaulted, behind a row or a page.

### Named Rules
**The Ask Only What's Needed Rule.** A form asks first for what only the user knows (a name, an amount, an instrument) and defaults the rest from where it was opened and from the user: the account and portfolio it was opened from, the home currency, today.

**The Choose First Rule.** When a choice changes which fields a form has (a transaction's type), it is the first page: a chooser of rows. The form after it asks only that choice's fields, titled with it, with Back to choose again. Never a select whose change rebuilds the form under it. A chooser of many choices in groups (a transaction's types) opens on its groups, each a chooser row whose line names what it holds; a group drills down to a page of its choices, titled with the group, and Back from a choice's form returns to that page.

**The One Big Number Rule.** A form that records money leads with one number, large, its currency named in its label or as a pill under it. Everything else is a quiet row under it: what the number is made of first, then when and where. What the form works out is a muted row that always shows its unit. An optional field says nothing about being optional: its placeholder is a muted 0.

**The Ready Button Rule.** The main button is disabled until the form can be sent: every required field filled and valid, and, on an edit, something changed (a different type or date counts). A typed value the browser refuses says why under its field as soon as the field is left; the server's errors still show beside their field. One exception: Log in stays enabled, as a password manager's autofill tells the page nothing until the user acts.

**The Drill-Down Rule.** A choice with more options than fit in a row opens a page of the same sheet, not a scrolling box inside the form.

**The Name the Action Rule.** The main button says what happens ("Add portfolio", "Change password"); "Save" on an edit.

**The Hub Rule.** A settings screen is a hub of grouped link rows (an avatar or tile, the name, a muted line); each form lives on its own screen behind its row, with Back. The most-used comes first; installation-wide settings sit apart; the version sits under About.

**The One Control Per Row Rule.** A row is a link (it ends in a chevron) or a control (it ends in a switch or an action), never both. A thing that is on or off and also has settings, such as a backup location, is a link row: its switch is the first row of its own page, and the list groups such things under headings that say which state they are in ("Storing backups", "Not in use").

**The Summary Row Rule.** A section that sums up settings kept on another page is one link row: the main value as its title ("Daily at 03:30"), a count as its muted line ("To 2 locations"), and a chevron. Never rows of details that look tappable but are not, with a button under them.

**The Quiet Row Rule.** A row with an input draws no ring, ever; its caret shows where the user types. A row with a select, a switch or a tick draws one ring, the row's, only when it is reached with the keyboard, never after a pointer press or a pointer choice; what is inside a row never draws its own ring. A link or button row keeps its one ring.

**The No Hover Rule.** Nothing changes under the pointer or a finger: no hover tint, colour or underline, and no tap flash (`-webkit-tap-highlight-color: transparent`). The keyboard ring, an open or current state and a tooltip still show.

**The Check Row Rule.** What waits for the user is one section at the top of the screen it is about, titled as the badge is, with one link row per thing, gone once answered; the question itself is in a sheet. A fact that needs nothing sits in its own quiet section lower down.

**The Own Page Rule.** A thing with several actions, such as a plugin, is a link row in its list: its name, one state word as the muted line, at most one badge. Its own page's header holds its main action as a button and the others in the "more" menu; each change is its own sheet, which asks for the password once when it needs it.

**The Add Page Rule.** A thing the user can add from a list, such as a plugin from the plugin directory, has a page of the same shape before it is added: its description, then its main action (Install) as a wide solid button in the page, not in the header, then what it adds and its About group. Adding asks for no password.

**The Status Line Rule.** A screen that reports one state (the version and its updates) shows it as one status line: a headline, a muted line or a link under it, and at most one control at its right: the action the state calls for, or a spinner while it works. A check runs when the screen opens, not behind a button; problems go below the line, so the line never moves.

## Do's and Don'ts

### Do:
- **Do** use ink (#111827) for the one solid button in a view, the active tab, links and chart lines.
- **Do** give every gain and loss its arrow, in ink, and show flat in muted grey.
- **Do** write a return in brackets after its amount, never in a pill.
- **Do** put the parts of a figure (what was paid in, the value at the start) behind an info popover, not as more lines on the card.
- **Do** set every figure in tabular numerals, in the system font stack.
- **Do** set a card off by its ground and a 12px radius alone, and its rows by spacing.
- **Do** say stale with a dashed edge, not a colour.
- **Do** keep colour to the `--series-*` palette in charts that need categories, the fixed avatar palette, danger red for errors and destructive actions, and forecast orange for the forecast band.
- **Do** keep touch targets at 2.75rem or more.
- **Do** disable a form's main button until its required fields are filled, and an edit's until something changed.
- **Do** prefill what the context knows (account, portfolio, home currency, today) and put it in a grouped card.
- **Do** open a sheet that makes something with a live preview of it.
- **Do** put a choice that changes the form first, as a chooser page.

### Don't:
- **Don't** colour a figure, a return or a chart line green or red.
- **Don't** put a return in a pill or a tick in a chosen chip.
- **Don't** use danger red for a loss or a warning.
- **Don't** use forecast orange for anything but the forecast.
- **Don't** add a brand hue or a blue accent; ink is the accent.
- **Don't** put more than one solid ink button in a view.
- **Don't** add a web font; the system stack is the face.
- **Don't** give a row its own solid ink button; a row's action is secondary.
- **Don't** put a shadow on a card; shadows are for menus, tooltips and the chosen chip.
- **Don't** put an uppercase label or kicker above a heading.
- **Don't** use the browser's native date input in the core's forms; use the calendar row.
- **Don't** ask for an optional field up front; reveal it on request.
- **Don't** put a scrolling box of choices inside a form; drill down to a page.
- **Don't** word an on/off setting as its negation ("Excluded from…"); a switch says what "on" does.
- **Don't** put a chevron and a switch in one row; a row has one control.
- **Don't** list another page's settings as rows that look tappable; sum them up in one link row.
