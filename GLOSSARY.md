# Grodt

A self-hosted portfolio tracker for one household. The core keeps a ledger and computes every figure from it; plugins bring knowledge about instrument kinds, tax wrappers and brokers.

## Language

### People and access

**User**:
A person who logs in, with a username and a password. Each user has their own data and sees no one else's.
_Avoid_: Account, login, member

**Owner**:
The user a piece of data belongs to. It is a role name, not a separate thing: every user is the owner of their own data and of nothing else.
_Avoid_: Tenant, household, customer

**Onboarding**:
What a user goes through before first reaching Home: creating the first user on a fresh install, then choosing a home currency and confirming a time zone and a number and date format; a user then installs and enables a market-data provider (Yahoo Finance), or skips it.
_Avoid_: Setup wizard, first run

**Setup code**:
A one-time code the server prints on a fresh install; the first user can only be created with it.

**Session**:
A browser's logged-in state for one user.

**Device**:
A phone or program that holds its own named, revocable token, obtained by pairing.

### Where money is held, and what it is for

**Place**:
Where a user's money is held or what it is for: a brokerage, an account or a portfolio.

**Brokerage**:
A company that holds accounts for the owner.
_Avoid_: Broker, bank, institution

**Account**:
A brokerage account: one place at a brokerage where instruments and cash are held.
_Avoid_: Brokerage account (in new text), wallet, user account

**Portfolio**:
An optional label on a transaction that says what the money is for. It is independent of accounts and can span several brokerages.
_Avoid_: Goal, bucket, group

**Plan line**:
One line of a user's investment plan: a target amount to put into a portfolio, or into money without a portfolio, every period (weekly, every two weeks, twice a month, monthly, every 2, 3 or 6 months, or yearly). It is done for a period when the ledger has a buy in that portfolio dated inside it; any amount counts.
_Avoid_: Savings plan, standing order, recurring buy

**Long-term**:
A choice on a portfolio: its money is kept for the long run and counts on Home (the total, the chart and year by year). Money without a portfolio counts as long-term.
_Avoid_: Retirement, core, excluded from net worth

**Home currency**:
The currency an owner sees totals in.
_Avoid_: Base currency, default currency, portfolio currency

**Number and date format**:
How a user's numbers, money, percentages and dates are written, such as English (UK) or Hungarian; a user setting, `locale` in code and the API. Not the language of the interface, which is English.
_Avoid_: Language, region

### The ledger

**Ledger**:
All of an owner's transactions. It is the only record of what happened; everything else is computed from it.
_Avoid_: Cash ledger, journal, history

**Transaction**:
One row of the ledger: one dated fact in one account. Its amount is never negative; its type gives the direction.
_Avoid_: Entry, movement, cash row, trade

**Transaction type**:
One of deposit, withdrawal, buy, sell, income, fee, transfer in, transfer out.
_Avoid_: Direction, acquire, dispose

**Settlement**:
Whether a buy, sell or income was paid from or into the account's cash (`cash`), or from or to somewhere outside Grodt (`external`).
_Avoid_: Funding, "out of portfolio", "keep as cash"

**Transfer**:
A move of cash or of units between two places, each an account with an optional portfolio, recorded as a transfer-out and a transfer-in that belong together. Nothing is bought or sold, and moved units keep their purchase date and cost.
_Avoid_: Rollover, re-contract (a re-contract is a TBSZ's; the user records its transfers, and the plugin writes none)

**Exchange**:
A transfer of cash whose two rows are in different currencies: what left in one currency and what arrived in the other, in one place or between two. Its fees are in the two amounts.
_Avoid_: Conversion, FX trade, currency swap

**Cash**:
Money held in an account in one currency. It is a sum over the ledger, never a stored balance.
_Avoid_: Balance, cash account

**Guard**:
A rule the core checks on every ledger write: no position's quantity, and no cash of one account, portfolio label and currency, may be below zero at the end of any day. Splits count when quantities are checked.
_Avoid_: Overdraw check, oversell check (as separate things)

**Source**:
Who wrote a transaction: the user, or one plugin. A plugin's **own transactions** are those whose source is itself, the only ones it can list, update or delete.

**User-modified**:
Said of a transaction a plugin wrote that the owner has since edited. The plugin no longer updates or deletes it.
_Avoid_: Overridden, locked

**Deleted by the owner**:
Said of a transaction a plugin wrote that the owner has since deleted, alone or with its account or portfolio. It stays deleted: the plugin's create under its key writes nothing from then on. Only the owner brings it back, by recording it as their own.
_Avoid_: Tombstoned, suppressed, ignored

**Batch**:
Writes a plugin hands the core at once, of transactions and of documents, which the core writes in one database transaction, all of them or none. Each transaction write of it has a **key**, which makes it safe to send again: one sent again is a **duplicate**, and writes nothing. A create's key stays as long as its transaction; any other transaction write's answers so until it has not been sent for 90 days. A document write has no key: the last one wins, as `Documents.Put` does.
_Avoid_: Bulk write, unit of work

**Creation key**:
The key of the batch operation that created a transaction. The transaction keeps it, and so does each lot it opened, wherever a transfer moves it; only the plugin that wrote it sees it. A plugin keeps what it knows about a purchase under its buy's creation key.

**Import**:
reading a file of a broker's transactions into one account, with a mapping of its columns. A row of a dividend or interest becomes an income of its instrument, or of none.

**Mapping** (import):
which column and value means which Grodt field and type; kept per account.

### Instruments and holdings

**Instrument**:
A thing that can be held and has a quantity: a share, a bond series.
_Avoid_: Asset, security, ticker, investment

**Instrument kind**:
The family an instrument belongs to. The core owns `equity`; exactly one plugin owns each other kind and knows how to value it.
_Avoid_: Asset type, instrument type

**Hidden instrument**:
An instrument a user took off their own lists, such as the picker of a buy. Their transactions and figures still include it; searching finds it, and choosing it shows it again. Only an instrument they do not hold can be hidden.

**Plugin-valued kind**:
An instrument kind its owner plugin values itself, called once per figure request with every position, its lots and the dates needed, rather than by quotes. What the plugin cannot value is left out of the figures, which say so.
_Avoid_: Custom kind, formula kind

**Stock share**:
The part of an instrument counted as stocks in allocation, from 0 to 1 (0.6 is 60%). Each user may set their own, as they may rename an instrument for themselves.
_Avoid_: Composition, equity ratio

**Exchange**:
The market an instrument is listed on, named by its MIC code (`XETR` for XETRA). With the ticker it identifies an equity.
_Avoid_: Market, venue

**Quote**:
The price of one unit of an instrument on one day, as traded that day, in its currency, with the provider that delivered it.
_Avoid_: Price point, historical price

**Split**:
A change in the number of units of an instrument on a day, with no change in what is owned: a date and a ratio new:old in whole numbers, shared by every user. The ledger keeps the number and price each trade was entered with.
_Avoid_: Corporate action, bonus issue

**Clear ratio**:
A split's ratio in lowest terms with one side 1, or both sides at most 5, such as 2:1, 3:2, 10:1 or 1:8; a split with a clear ratio reported by a provider applies by itself.
_Avoid_: Normal ratio, common ratio

**Waiting split**:
A split that waits for one owner because their own transactions say it was already counted: adjusted (trades typed on the new scale), added (the new shares recorded as a buy at price 0, or for a split that leaves fewer shares the shares that went away recorded as a sale at price 0) or conflict (counting it would take a position below zero). It counts for every other owner, and the holding is marked "Check split" and valued on the scale its transactions are on.
_Avoid_: Pending split, flagged split

**As traded**:
Said of a quote: the close as traded on its day, never restated for a later split. The core puts it on the scale of the units held on a day.
_Avoid_: Raw, unadjusted, nominal

**Market-data provider**:
A plugin that searches for instruments and delivers their quotes. The core uses the installed providers in the order a user sets, falling back to the next.
_Avoid_: Data source, price provider, feed (the feed is something else)

**Provider code**:
A provider's own name for an instrument (`VWCE.DE` at Yahoo, `VWCE.DEX` at Alpha Vantage). Derived by the provider from ticker and exchange, or set by a user. Never part of the instrument's identity.
_Avoid_: Symbol (the instrument's own ticker), ticker

**Needs a symbol**:
The state of an equity no enabled market-data provider can map to a provider code, so no prices are fetched for it until a user sets one.

**Position**:
One instrument in one account under one portfolio label (or none).

**Lot**:
The units opened by one buy or transfer-in, with their date and cost. Sales close the oldest lots first.

**Holding**:
An instrument as held within a scope: the sum of its positions there.
_Avoid_: Investment

**Scope**:
Any filter of the ledger that figures are computed for: everything, a brokerage, an account, a portfolio, an instrument.

### Bonds

The words of the MÁK plugin, which holds Hungarian government bonds.

**Series**:
One bond issue, named by its series code (`C260923U23`); one instrument of the kind `hu-gov-bond`. Its type, such as FixMÁP or EMÁP, sets its rules.
_Avoid_: Bond (for one issue), paper

**Catalogue**:
The series MÁK's price feed lists, with their terms, rates and prices, kept by the plugin in its shared data. A user buys a series from it.
_Avoid_: Bond list, offering

**Face**:
The amount a bond pays back at maturity: its quantity, in the series' currency.
_Avoid_: Nominal, principal, par (par is the face's price, 100 %)

**Coupon**:
The interest a series pays for one coupon period, posted as an income row on the payment date.
_Avoid_: Interest payment, dividend

**Coupon period**:
The days a coupon pays for, taken from MÁK's rate feed as it publishes them, never computed.
_Avoid_: Grid, interest period

**Payment date**:
The day after a coupon period ends, rolled forward to a business day. The holder at the end of the day before it gets the coupon.
_Avoid_: Coupon date, due date

**Redemption**:
What a series pays back at maturity: its face, at par, on the rolled maturity date. The plugin posts it, and it closes the holding.
_Avoid_: Maturity (that is the date)

**Clean price**:
A bond's price without accrued interest, as a percentage of par. A bond buy's unit price.

**Accrued interest**:
The part of the running coupon period's coupon earned up to a date. A buyer pays it on top of the clean price.

**Rate pending**:
The state of a coupon period whose rate MÁK has not announced yet. It accrues and pays nothing until then.

**Pull to par**:
How a bond lot is valued: a straight line from its clean price on the day it was bought to par at maturity, plus accrued interest.

**Buy-back price**:
The clean price, as a percentage of par, at which MÁK buys a series back on a day before its maturity; MÁK publishes it each day in its price feed. A bank that sells the series quotes its own.
_Avoid_: Bid (in user-facing text), redemption price, sale price (that is the price MÁK sells at)

**Buy-back amount**:
What selling a holding to MÁK would pay today, at MÁK's buy-back price plus accrued interest. Shown beside the value, not in it.
_Avoid_: Sale value, market value

**Par window**:
The five business days after each coupon's payment date of a MÁP Plusz series, in which MÁK buys it back at 100 % of par plus accrued interest.
_Avoid_: Free redemption, penalty-free window

**Manual price**:
A series' sale price or buy-back price on a day that a user enters for themselves, such as their bank's. In that user's quotes it comes before MÁK's price of that day; it is never shared and never enters a value.
_Avoid_: Override, custom price, price override

**Settle date**:
The day a snapshot of MÁK's price feed is for, which can be the next business day. Its prices are stored under it.
_Avoid_: Fetch date, price date (that is a value's quote date)

### TBSZ

The words of the TBSZ plugin, which follows a Hungarian long-term investment account.

**TBSZ**:
A tartós befektetési számla: a mark the TBSZ plugin puts on one account, with its collection year and settings, that makes its lock yield taxed at a lower rate the longer it runs. One account may hold one TBSZ after another, when the first is re-contracted into it.
_Avoid_: Envelope, wrapper, tax account

**Collection year**:
The calendar year of a TBSZ's first deposit, the only year whose money paid in is locked. A re-contract's is the year its predecessor's five-year period ended.
_Avoid_: Vintage, deposit window, gyűjtőév (in English text)

**Lock period**:
The three calendar years after the collection year, the three-year period, and the two after them, the two-year period. Each ends on 31 December, which is the law's last day.
_Avoid_: Lock-up, maturity

**Locked sum**:
The money paid into a TBSZ's account dated in its collection year, in forints; for a re-contract, what came from its predecessor, valued by the law. Always from the ledger, never typed in.
_Avoid_: Principal, basis, lekötött pénzösszeg (in English text)

**Lock yield**:
A TBSZ's account value on a day, plus what was withdrawn that day, minus its locked sum, in forints. Its tax is due on it when the TBSZ is broken, or ends before the five years.
_Avoid_: Gain, profit (those are the core's figures), lekötési hozam (in English text)

**Break**:
The first withdrawal from a TBSZ's account before its five-year period ends, other than the year-3 partial exit. It ends the TBSZ for the whole account, and fixes its lock yield on that day.
_Avoid_: Dissolve, close

**Year-3 partial exit**:
Taking part of a TBSZ out on the last day of its three-year period, when its owner extended only the rest. The part taken is taxed on its share of the lock yield; the rest runs on.
_Avoid_: Partial withdrawal, partial break

**Re-contract**:
Putting what a TBSZ holds at the end of its five years, whole or in part, into a new TBSZ, which is the old one's successor. In Grodt it is a mark on the account that holds the new TBSZ; the user moves the units and cash.
_Avoid_: Rollover, renewal, újrakötés (in English text)

**Ended**:
Said of a TBSZ past its last lock period, or past its three-year period when not extended, and not re-contracted. Its lock yield is fixed on its last day; later gains are taxed outside it.
_Avoid_: Matured, dissolved

### Figures

Agreed with the maintainer on 2026-11-19.

**Value**:
What a scope is worth on a date: its holdings plus its cash.

**Paid in**:
All money put into a scope. It is never reduced by money taken out.
_Avoid_: Invested

**Invested month**:
A calendar month with at least one buy of an amount above zero, paid from the account's cash or from outside, recorded by the user or a plugin. A sale in the month cancels nothing.
_Avoid_: Streak

**Crossover**:
The point in a calendar year when its profit so far is above the money paid in that year, in the home currency.
_Avoid_: Break-even

**Withdrawn**:
All money taken out of a scope.
_Avoid_: Realized

**Reinvested income**:
In a holding's own figures, the part of a buy from cash that income of that same holding, paid in cash that day, paid for. It is neither paid in nor withdrawn there, so a holding's return matches its account's (2026-11-24).
_Avoid_: Reinvestment, income put back

**Profit**:
Value plus withdrawn minus paid in, an unvalued holding counted at its cost.

**Return**:
Profit divided by paid in. Not annualised.

**Change**:
Profit at the end of a period minus profit at its start.
_Avoid_: Gain (for a period), performance

**Cost**:
What the units still held cost, first in, first out.
_Avoid_: Invested, book value

**Avg. price**:
Cost divided by quantity.

**Gain**:
A holding's value minus its cost. Unrealised only.

**Unvalued**:
Said of a holding with units but no value on a date: no price, or none from its kind's plugin. Its value, gain and return are unknown, shown as "–", not 0. A scope that holds it leaves it out of its value, counts it in its profit at its cost, and its figures are partial. A holding whose value has no exchange rate to a reporting currency on the date is unvalued in that currency.
_Avoid_: Worth 0

**Screen**:
What one view of a client shows, answered by one request to its screen endpoint: computed, and written as text in the user's number and date format. A screen whose figures leave something out says so in its Partial line.
_Avoid_: Page, view (for the endpoint)

**Trail**:
The screens a screen sits under, from the top, its parent last (Home, Erste, Main for an account). A wide screen shows it as breadcrumbs; a phone shows Back with the parent's name.

**Asset class**:
What a holding counts as in allocation: stocks, bonds, cash or other. An equity counts as stocks by its stock share and as bonds for the rest; a plugin's kind counts wholly as the class its manifest gives it, or as other; cash balances count as cash.
_Avoid_: Asset type, category

### Plugins

**Plugin**:
A separately installed program that adds knowledge to Grodt. It is trusted as much as Grodt itself.
_Avoid_: Extension, add-on, module

**Core**:
Everything that is not a plugin: the server, its database and the web app.
_Avoid_: Host (except for the part that runs plugin processes), backend

**Installation plugin**:
A plugin that serves the whole installation, such as a market-data provider. A user enables it once, for everyone; its calls are for no owner. Any other plugin is enabled by each user for themselves.
_Avoid_: Global plugin, system plugin

**Install**:
A user's choice of a plugin's release on github.com, recorded in the database with its repository, version,
optional token and checksum, from which the server runs the plugin. Also the act of making one.
_Avoid_: Deployment, download

**Plugin directory**:
The plugins Grodt finds on github.com, in public repositories tagged grodt-plugin, that a user can install. Anyone can be listed by tagging their repository.
_Avoid_: Catalogue (MÁK's), store, marketplace

**Plugin cache**:
The folder where the server unpacks the plugins installed from GitHub and runs them from; refilled from GitHub when
missing.
_Avoid_: Plugin folder (the hand-unpacked one), download folder

**Plugin folder**:
The folder `PLUGINS_DIR`, into which a developer unpacks plugins by hand; read only when that variable is set.
_Avoid_: Plugin directory, plugins volume

**Collection**:
A named set of a plugin's documents, declared in its manifest with its indexed fields. The core keeps each owner's documents in it apart, and each plugin's. A **shared collection**, marked so in the manifest, instead holds one set of documents for the whole installation, without an owner: every call of the plugin reads it, and only its system jobs write it.
_Avoid_: Table, store, bucket; global collection

**Document**:
A JSON object a plugin keeps in one of its collections, under a key of its own, for one owner, or for no owner in a shared collection.
_Avoid_: Record, row, entry

**Converge function**:
How a plugin keeps the ledger rows it posts right: it computes the rows that should exist, compares them with the rows it posted by a stable key, and creates, updates or deletes to match. A row the owner edited is left alone, and one the owner deleted stays deleted.
_Avoid_: Repair, re-derive, reconcile

**View**:
What a plugin shows in a place of the web app, such as a Holding panel: a list of nodes that the core draws with its own components, in a frame naming the plugin. Called by name, with its parameters in the body.
_Avoid_: Page, screen (a screen is the core's)

**Node**:
One part of a view: a PiggyBank component open to plugins, with its props. Its figures and dates are values the core writes in the user's number and date format.
_Avoid_: Block, widget

**Form**:
Fields in a form node the user types into (text, decimal, date, select) or chooses one of their own accounts or portfolios in (account, portfolio, which the core fills and checks), whose values go to the plugin exact: a decimal as a decimal string, a date as YYYY-MM-DD, an account or a portfolio as its id. A **live** form calls its view again with the values as the user types, to show an answer such as a quote.
_Avoid_: Input node

**Action**:
What a plugin does when the user presses a button, a row or a form's submit: called by name with its parameters and the view's values, it answers a **result** the frame follows (close, a message, field errors, another view, or refresh).
_Avoid_: Command, handler (in the UI), submit

**Flow**:
The views a plugin shows one after another in its frame, from an entry such as an Add-transaction entry, until an action closes it. Its **flow key**, new each time it is opened, goes with each of its actions, so that a plugin writes once for a repeated click in one flow, and again in another.
_Avoid_: Wizard, dialog

**Holding panel**:
A plugin's view drawn on the Holding screen of each instrument of a kind the plugin owns, named in its manifest.
_Avoid_: Holding widget, plugin section

**Account panel**:
A plugin's view drawn on the Account screen of each of the user's accounts, named in its manifest, called with the account. One with no nodes is not drawn, so a plugin shows nothing on an account it has nothing to say about.
_Avoid_: Account widget, account section

**Navigation entry**:
A plugin's tab in the web app's navigation, after Home and before Settings, named in its manifest with its label and view, which opens a screen of the plugin's own headed by the label.
_Avoid_: Plugin page, plugin tab, menu item (an account menu item is another place)

**Add-transaction entry**:
A plugin's entry beside the core's types in Add transaction, such as "Government bond", named in its manifest, which opens its flow for the account Add transaction was opened from.
_Avoid_: Transaction type (those are the core's), plugin type

**Indexed field**:
A top-level field of a collection's documents, of type string, decimal or date, that queries filter and order by; every document put into the collection must hold it.
_Avoid_: Index, column

### The web app

**PiggyBank**:
The web app's own design system, `web/piggybank/`: the tokens and every component a screen is made of. A screen uses only PiggyBank components.
_Avoid_: UI kit, component library (for PiggyBank itself), DS (in prose)

**Design token**:
A named value of PiggyBank (a colour role, a space step, a radius, a duration), defined in `DESIGN.md`'s frontmatter and used by name, never as a raw value.
_Avoid_: Variable, constant (for a token)

### Jobs

**Job**:
Background work with its own schedule, declared by the core in code or by a plugin in its manifest. A **system job** has no owner; an **owner job** runs for one owner at a time.
_Avoid_: Task, cron job, worker

**Run**:
One go of a job, for one owner or, for a system job, for none: queued, running, waiting, succeeded or failed. It is called in short pieces until it is done.
_Avoid_: Execution, attempt (an attempt is one failed call)

**Slot**:
A time the job's schedule names. Each slot gets at most one run; after downtime only the latest one does.

**Waiting**:
A run whose job answered "not ready": nothing to fetch yet, or a limit reached. Not a failure.
_Avoid_: Paused, blocked

### Backups and delivery

The words of M8.

**Backup**:
A copy of a Grodt database, with its transient state cleared (sessions, login limit counters, the setup code, job runs), made by the core, optionally encrypted, and kept in backup locations.
_Avoid_: Dump (on screen), snapshot, export

**Backup destination**:
A kind of place backups can be kept: the local folder, built in, or one a plugin implements, such as S3-compatible storage.
_Avoid_: Backup target, storage provider, remote

**Backup location**:
One configured place of a backup destination, with its name, on or off, keep count and settings: the local folder, or for example "Backblaze B2" of S3-compatible storage. A destination that declares location settings may have many. On screen, "location".
_Avoid_: Target, bucket (for the location itself), remote

**Automatic backup**:
A backup the core makes on its own: on the schedule, or before an update migrates the database.
_Avoid_: Scheduled backup (it includes the ones before an update)

**Manual backup**:
A backup a user starts with "Back up now", to every location that is on or to the ones chosen. Its file name ends in `-manual`.
_Avoid_: On-demand backup, ad hoc backup

**Local folder**:
The built-in backup destination: a folder on the server, `BACKUP_DIR`, `/data/backups` in the image.
_Avoid_: Local disk, volume

**Keep count**:
How many backups a location keeps. After each backup it stores, its oldest beyond the count are deleted.
_Avoid_: Retention, history size

**Passphrase**:
The secret backups are encrypted with: 10 words Grodt generates when a user asks, which take effect once the user confirms they saved the emergency kit. Required before any location but the local folder is turned on. Without it no encrypted backup can be restored, and Grodt cannot recover it.
_Avoid_: Password (a user's login), encryption key

**Emergency kit**:
The text with the passphrase, when it was generated, and how to restore with it. Grodt shows it when it generates a passphrase, and the user copies or downloads it before confirming; later a user can show or download it again with their password.
_Avoid_: Recovery key, backup code

**Restore**:
Replacing a database's content with a backup's, with the server command `grodt restore`, all or nothing.
_Avoid_: recover

**Image**:
The container image of the core, `ghcr.io/grodt-app/grodt`, with the web app inside and no plugin.
_Avoid_: Container (the running thing), Docker image (in new text)

**Release**:
A version tag of a repository and what it publishes: the image for the core (`vX.Y.Z`), a module version for the SDK (`sdk/vX.Y.Z`), an archive for a plugin (`vX.Y.Z` in its repository). Made only with the maintainer's word.
_Avoid_: Deploy, ship

**Updater**:
The `grodt-updater` container (the `grodt updater` command) that alone holds the Docker socket and updates Grodt to a newer release when a user asks.
_Avoid_: watchtower, self-updater

**Plugin template**:
The folder `grodt-plugin new <id>` writes for a new plugin: its manifest, a first view with its test, a README, and the CI and release workflows.
_Avoid_: Boilerplate, starter, skeleton
