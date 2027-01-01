# PiggyBank

Grodt's design system. A screen in `web/src` uses only these components, imported from
`@grodt/piggybank`; what is missing is added here, with its tests, examples and a row below.

## Rules

- No `className`, `style`, `as` or spread HTML attributes on a component.
- Layout with `Stack` and `Inline`, and token-named gaps.
- Variation as a named variant.
- Repeated content as data.
- Text comes from the caller (`messages.ts`), and shared chrome labels from `PiggyBankProvider`.
- One folder per component, `src/components/<Name>/`: `<Name>.tsx`, `<Name>.module.css`,
  `<Name>.test.tsx` and `<Name>.examples.tsx`, and `src/index.ts` exports the component and its
  `<Name>Props` type.
- Props are a named exported `<Name>Props` type.
- A variant is a `data-*` attribute on the root element (`data-variant`, `data-tone`, `data-gap`, …), and
  the CSS module selects on it (`.root[data-tone="muted"] { … }`). Tests assert these attributes, roles
  and text, never class names.
- CSS uses only `var(--pb-…)` tokens for colours, spaces, radii, sizes, type, durations, easings and
  shadows, and every module's rules sit inside `@layer pb.components { … }`. Inside PiggyBank an inline
  `style` only passes a token variable picked by a prop, as `Stack`'s gap does.
- Every stylesheet (`global.css` and every module, the catalogue's too) starts with
  `@layer pb.reset, pb.tokens, pb.components;`: a layer's order is fixed by the first file that names
  it, so the order holds whichever file loads first.
- Dotted layer names nest (`pb.reset`, `pb.tokens`, `pb.components` are sublayers of `pb`); a
  stylesheet outside PiggyBank that must sit between them is a `pb.<name>` sublayer.
- Tests start with `// @vitest-environment happy-dom` and use `render` and `screen` from
  `@testing-library/react`; a component that needs the provider is rendered with `renderWithProvider`
  from `src/test-utils.tsx`, and `afterEach(cleanup)` where Testing Library needs it.
- Examples are `export const examples: Example[] = [{ name: "…", render: () => … }]`, with `Example` from
  `#internal/examples`, one per variant and state.
- A component's row below is ``| `Name` | <purpose> | `<main props>` | `components/Name/Name.examples.tsx` |``.

## Files of a component

`src/components/<Name>/` holds `<Name>.tsx`, `<Name>.module.css`, `<Name>.test.tsx` (Vitest, Testing
Library, `// @vitest-environment happy-dom` as its first line) and `<Name>.examples.tsx` (`export
const examples: Example[]`), and the component gets a row in the table below. Internals live in
`src/internal/`, imported as `#internal/<file>`.

## Components

<!-- biome-ignore format: the structure test reads each row's leading | `Name` | -->

| Component | Purpose | Main props | Examples |
| --------- | ------- | ---------- | -------- |
| `AmountField` | The amount as a page's headline, over a rule | `name`, `label`, `locale`, `currency` | `components/AmountField/AmountField.examples.tsx` |
| `AppShell` | The frame of every screen: the navigation and the main column | `navLabel`, `tabs`, `collapsed`, `onToggleCollapsed`, `wide` | `components/AppShell/AppShell.examples.tsx` |
| `AuthPage` | A screen without the navigation, such as login | `appName`, `logoSrc`, `title` | `components/AuthPage/AuthPage.examples.tsx` |
| `Avatar` | A circle of a name's initials, a portfolio's icon (solid or soft), or an empty placeholder | `name`, `icon`, `empty`, `size`, `tone` | `components/Avatar/Avatar.examples.tsx` |
| `AvatarPreview` | The large avatar and name a sheet shows as it is made | `avatar`, `name`, `placeholder` | `components/AvatarPreview/AvatarPreview.examples.tsx` |
| `Badge` | A small hairline mark after a row's second line | `stale` | `components/Badge/Badge.examples.tsx` |
| `BulletList` | A short list of points, each behind a bullet | `items` | `components/BulletList/BulletList.examples.tsx` |
| `Button` | The app's one main action, a quieter one, or a text button | `variant`, `wide`, `to`, `pending` | `components/Button/Button.examples.tsx` |
| `Card` | The card surface a screen's content sits on | `padded` | `components/Card/Card.examples.tsx` |
| `ChangeLine` | A hero's change, return, words and info button | `change`, `return`, `words`, `explain` | `components/ChangeLine/ChangeLine.examples.tsx` |
| `Chart` | A series drawn as an area, with a scrubbed tooltip | `points`, `label`, `sparkline` | `components/Chart/Chart.examples.tsx` |
| `ChartPanel` | A chart with its change, return, range in words and range switch | `chart`, `range`, `onRange`, `stale`, `words`, `explain` | `components/ChartPanel/ChartPanel.examples.tsx` |
| `ChoiceList` | A group card of chooser rows, each ending in a chevron, its detail optionally its description | `choices` | `components/ChoiceList/ChoiceList.examples.tsx` |
| `CodeBox` | A box of text to keep, with a button that copies it | `label`, `text`, `copyLabel` | `components/CodeBox/CodeBox.examples.tsx` |
| `Columns` | Two columns when there is room, stacked below 52rem | `children` | `components/Columns/Columns.examples.tsx` |
| `ConfirmSheet` | A sheet that confirms a destructive action | `title`, `line`, `onConfirm`, `confirmLabel` | `components/ConfirmSheet/ConfirmSheet.examples.tsx` |
| `DateField` | A date as a pill that opens a month calendar, empty until a day is picked | `name`, `label`, `emptyLabel`, `today`, `max`, `locale` | `components/DateField/DateField.examples.tsx` |
| `Donut` | A part-to-whole ring, hidden from a screen reader | `slices` | `components/Donut/Donut.examples.tsx` |
| `FieldGroup` | A group of related fields under its legend, with an optional note | `title`, `note` | `components/FieldGroup/FieldGroup.examples.tsx` |
| `Figure` | A change or a return, ▲/▼ in ink in place of its sign (still read out); flat muted; its direction also said when given the labels | `figure`, `size`, `directionLabels` | `components/Figure/Figure.examples.tsx` |
| `FileButton` | A button that opens a file chooser and hands the chosen file's name and text to its caller | `label`, `accept`, `onFile`, `variant` | `components/FileButton/FileButton.examples.tsx` |
| `Form` | A form that hands its values to `onSubmit` | `onSubmit`, `onChange`, `error`, `label` | `components/Form/Form.examples.tsx` |
| `FormAlert` | A form's alert for an error no field shows | `message` | `components/FormAlert/FormAlert.examples.tsx` |
| `Group` | A raised card of grouped rows, with an optional heading and note | `title`, `note` | `components/Group/Group.examples.tsx` |
| `GroupRow` | One row of a group, ending in its one control | `label`, `hint`, `value`, `to`, `onPress`, `select`, `input`, `toggle`, `tick` | `components/GroupRow/GroupRow.examples.tsx` |
| `GrowthBars` | Invested and growth per year as bars, solid and hatched, with a scrubbed tip | `bars`, `label`, `investedText`, `growthText` | `components/GrowthBars/GrowthBars.examples.tsx` |
| `GrowthChart` | Invested as a solid area, growth as a hatched band and the value line, with a scrubbed tip | `points`, `label`, `investedText`, `growthText` | `components/GrowthChart/GrowthChart.examples.tsx` |
| `Heading` | A page or section title, at one of the three levels, or a group's small muted title | `level`, `variant`, `tone` | `components/Heading/Heading.examples.tsx` |
| `Hero` | A scope's figures today: its value, then its chart and what they leave out | `label`, `value`, `lines` | `components/Hero/Hero.examples.tsx` |
| `HiddenField` | A value the form sends without showing it | `name`, `value` | `components/HiddenField/HiddenField.examples.tsx` |
| `Icon` | One line icon of the app, from the registry | `name`, `size`, `label` | `components/Icon/Icon.examples.tsx` |
| `IconButton` | A round button that holds one icon, named for a screen reader and in a tooltip | `icon`, `label`, `tone` | `components/IconButton/IconButton.examples.tsx` |
| `IconPicker` | A grid of icons in groups, under a row that chooses none | `name`, `groups`, `value`, `none` | `components/IconPicker/IconPicker.examples.tsx` |
| `InfoPopover` | A small info button or chip that opens a card of explanation under it | `label`, `title`, `chip`, `icon` | `components/InfoPopover/InfoPopover.examples.tsx` |
| `Inline` | A row of children, with a token-named gap | `gap`, `align`, `justify`, `wrap`, `even` | `components/Inline/Inline.examples.tsx` |
| `LastNext` | A screen's state as two facts side by side | `label`, `items`, `notes`, `action` | `components/LastNext/LastNext.examples.tsx` |
| `Legend` | A donut's rows, each with its swatch, label and value; a row with `to` opens it | `items` | `components/Legend/Legend.examples.tsx` |
| `Link` | A link to an app address, followed without a page load | `to`, `external` | `components/Link/Link.examples.tsx` |
| `List` | The tall rows of a card; with `cap` and `seeAll`, the first rows and a See all link; rows slide when their order changes, `lifted` over the others | `items`, `tail`, `cap`, `seeAll`, `lifted` | `components/List/List.examples.tsx` |
| `Menu` | A button, "more" unless given another icon, over a popover of actions or of choices, the chosen one marked | `items`, `icon`, `label`, `title` | `components/Menu/Menu.examples.tsx` |
| `MoneyField` | A labelled amount input in the user's number format | `name`, `label`, `locale` | `components/MoneyField/MoneyField.examples.tsx` |
| `Notice` | The muted line above a screen's sections, or an error | `tone` | `components/Notice/Notice.examples.tsx` |
| `PageHeader` | A detail screen's header: with a trail, a bar of back and its menu, then the avatar, the title and a muted line; one row without a trail; a trail shows as breadcrumbs from 48rem, a trail of one as "‹ Parent", and as a sticky bar with Back to the parent on phones | `title`, `line`, `trail`, `avatar`, `chip`, `menu`, `action`, `titleHidden` | `components/PageHeader/PageHeader.examples.tsx` |
| `PiggyBankProvider` | Navigation and the shared chrome labels, for every component below it | `navigate`, `labels` | `components/PiggyBankProvider/PiggyBankProvider.examples.tsx` |
| `RadioList` | A group of radio rows under its legend, with an optional error | `legend`, `name`, `value`, `options`, `error` | `components/RadioList/RadioList.examples.tsx` |
| `Reveal` | A text button that opens its children | `label`, `hiddenField` | `components/Reveal/Reveal.examples.tsx` |
| `SearchField` | The search box, with its magnifier inside | `label`, `value`, `onChange` | `components/SearchField/SearchField.examples.tsx` |
| `Section` | A small heading over one card, or the card alone, in one of four states, its add action an icon button | `title`, `label`, `badge`, `state`, `framed`, `actions`, `addLabel`, `emptyAddLabel`, `busy` | `components/Section/Section.examples.tsx` |
| `SegmentedControl` | A row of quiet pills that choose one option, at the start of its row, scrolling sideways when they don't fit | `legend`, `name`, `value`, `options`, `fill` | `components/SegmentedControl/SegmentedControl.examples.tsx` |
| `SelectField` | A labelled native select of options, in PiggyBank's own look with its chevron | `name`, `label`, `options`, `variant` | `components/SelectField/SelectField.examples.tsx` |
| `Sheet` | A modal sheet, with pages that drill down inside it, one kept while another shows | `title`, `open`, `onClose`, `onBack`; `SheetPage` `hidden` | `components/Sheet/Sheet.examples.tsx` |
| `Skeleton` | Placeholder bars, labelled for a screen reader, while content loads | `label`, `lines` | `components/Skeleton/Skeleton.examples.tsx` |
| `Spinner` | A turning ring, labelled for a screen reader, while something loads | `label`, `size` | `components/Spinner/Spinner.examples.tsx` |
| `Stack` | A column of children, with a token-named gap | `gap`, `align` | `components/Stack/Stack.examples.tsx` |
| `Submit` | A form's submit button, ready only when the form can be sent | `pending`, `needsChange`, `baseline` | `components/Submit/Submit.examples.tsx` |
| `SumList` | Rows of amounts that add up to a result, with a line under it | `rows`, `result`, `note` | `components/SumList/SumList.examples.tsx` |
| `Switch` | An on/off setting at the end of its row | `checked`, `onChange`, `label`, `name`, `describedBy`, `invalid` | `components/Switch/Switch.examples.tsx` |
| `Text` | A run of text in one type style and tone | `variant`, `tone`, `inline`, `truncate`, `preserveLines` | `components/Text/Text.examples.tsx` |
| `TextField` | A labelled text input, with a hint and an error under it | `name`, `label`, `hint`, `error` | `components/TextField/TextField.examples.tsx` |
| `Tile` | A quiet square that holds a row's type icon, or a symbol's letters | `icon`, `text`, `size` | `components/Tile/Tile.examples.tsx` |
| `Total` | A labelled amount, announced when it changes | `label`, `value` | `components/Total/Total.examples.tsx` |
| `VisuallyHidden` | Content for a screen reader only, hidden on screen | `children`, `role` | `components/VisuallyHidden/VisuallyHidden.examples.tsx` |

## Icons

`Icon`'s registry (`src/internal/icons.ts`) holds every line icon of the app, each on a 24 × 24
grid: `home`, `settings`, `puzzle`, `plugin`, `chevron-left`, `chevron-right`, `chevron-down`,
`chevron-up`, `panel`, `close`, `more`, `tick`, `plus`, `search`, `globe`, `clock`, `archive`, `deposit`,
`withdrawal`, `income`, `fee`, `buy`, `sell`, `transfer`, `entry`, `alert`, `pause`, `history`,
`calendar`, `repeat`, `hand`, `update`, `disk`, `cloud`, `folder`, `lock`, `unlock`, `download`,
`copy`, `eye`, `info`, `pie`, `list`, `eye-off`, `sort`, `arrow-down` and `arrow-up`.

## Catalogue

`make catalogue`, on http://127.0.0.1:58081.
