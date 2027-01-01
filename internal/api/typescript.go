package api

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/strict"
)

// TypeScriptFile is where `make types` writes TypeScript(), relative to the repository root.
const TypeScriptFile = "web/src/api.gen.ts"

// clientTypes are the types the web app sees, in the order TypeScript() declares them. Add a request or response
// type here, then run `make types`. A union (strict.Union) is declared as the TypeScript union of its variants, and
// each variant listed here with its "type".
var clientTypes = []reflect.Type{
	reflect.TypeFor[Meta](),
	reflect.TypeFor[ServerUpdate](),
	reflect.TypeFor[ServerRelease](),
	reflect.TypeFor[ServerUpdateResult](),
	reflect.TypeFor[Health](),
	reflect.TypeFor[SetupStatus](),
	reflect.TypeFor[SetupRequest](),
	reflect.TypeFor[LoginRequest](),
	reflect.TypeFor[Me](),
	reflect.TypeFor[MeUpdate](),
	reflect.TypeFor[PasswordChange](),
	reflect.TypeFor[Brokerage](),
	reflect.TypeFor[BrokerageCreate](),
	reflect.TypeFor[BrokerageUpdate](),
	reflect.TypeFor[Account](),
	reflect.TypeFor[AccountCreate](),
	reflect.TypeFor[AccountUpdate](),
	reflect.TypeFor[AccountDelete](),
	reflect.TypeFor[Portfolio](),
	reflect.TypeFor[PortfolioCreate](),
	reflect.TypeFor[PortfolioUpdate](),
	reflect.TypeFor[InnerTransfers](),
	reflect.TypeFor[PortfolioDelete](),
	reflect.TypeFor[PortfolioOrder](),
	reflect.TypeFor[PlanLine](),
	reflect.TypeFor[PlanLineCreate](),
	reflect.TypeFor[PlanLineUpdate](),
	reflect.TypeFor[Money](),
	reflect.TypeFor[Instrument](),
	reflect.TypeFor[InstrumentOverride](),
	reflect.TypeFor[InstrumentUpdate](),
	reflect.TypeFor[SplitWrite](),
	reflect.TypeFor[Split](),
	reflect.TypeFor[SplitFix](),
	reflect.TypeFor[InstrumentCandidate](),
	reflect.TypeFor[InstrumentSearch](),
	reflect.TypeFor[MarketDataProvider](),
	reflect.TypeFor[ProviderOrder](),
	reflect.TypeFor[Quote](),
	reflect.TypeFor[ProviderCode](),
	reflect.TypeFor[InstrumentCodes](),
	reflect.TypeFor[ProviderCodeSet](),
	reflect.TypeFor[Transaction](),
	reflect.TypeFor[TransactionCreate](),
	reflect.TypeFor[TransactionUpdate](),
	reflect.TypeFor[Counterpart](),
	reflect.TypeFor[Place](),
	reflect.TypeFor[TransferCreate](),
	reflect.TypeFor[Transfer](),
	reflect.TypeFor[TransactionBatch](),
	reflect.TypeFor[BatchItem](),
	reflect.TypeFor[TransactionBatchAnswer](),
	reflect.TypeFor[BatchItemAnswer](),
	reflect.TypeFor[ImportColumns](),
	reflect.TypeFor[ImportMapping](),
	reflect.TypeFor[ImportRequest](),
	reflect.TypeFor[ImportPreview](),
	reflect.TypeFor[ImportUnknownInstrument](),
	reflect.TypeFor[ImportCounts](),
	reflect.TypeFor[ImportRow](),
	reflect.TypeFor[ImportAnswer](),
	reflect.TypeFor[Cash](),
	reflect.TypeFor[MissingRate](),
	reflect.TypeFor[HoldingFigures](),
	reflect.TypeFor[Holding](),
	reflect.TypeFor[Holdings](),
	reflect.TypeFor[Lot](),
	reflect.TypeFor[HoldingDetail](),
	reflect.TypeFor[PluginAsks](),
	reflect.TypeFor[PluginSource](),
	reflect.TypeFor[Plugin](),
	reflect.TypeFor[PluginEnable](),
	reflect.TypeFor[PluginRepoRequest](),
	reflect.TypeFor[PluginDirectory](),
	reflect.TypeFor[PluginListing](),
	reflect.TypeFor[PluginReleases](),
	reflect.TypeFor[PluginRelease](),
	reflect.TypeFor[PluginPreviewRequest](),
	reflect.TypeFor[PluginPreview](),
	reflect.TypeFor[PluginInstallRequest](),
	reflect.TypeFor[PluginInstall](),
	reflect.TypeFor[PluginUpdateRequest](),
	reflect.TypeFor[PluginUpdateInstallRequest](),
	reflect.TypeFor[PluginTokenRequest](),
	reflect.TypeFor[PluginData](),
	reflect.TypeFor[PluginRemoveRequest](),
	reflect.TypeFor[ProviderLimits](),
	reflect.TypeFor[PluginSetting](),
	reflect.TypeFor[PluginProvider](),
	reflect.TypeFor[PluginSettings](),
	reflect.TypeFor[PluginSettingsUpdate](),
	reflect.TypeFor[Job](),
	reflect.TypeFor[JobRun](),
	reflect.TypeFor[KindQuotes](),
	reflect.TypeFor[DataStatus](),
	reflect.TypeFor[Signed](),
	reflect.TypeFor[Hero](),
	reflect.TypeFor[ScreenRow](),
	reflect.TypeFor[WealthScreen](),
	reflect.TypeFor[HomeScreen](),
	reflect.TypeFor[GrowthPoint](),
	reflect.TypeFor[GrowthYear](),
	reflect.TypeFor[PlanMonth](),
	reflect.TypeFor[MonthLine](),
	reflect.TypeFor[HoldingListScreen](),
	reflect.TypeFor[AssetClassHoldings](),
	reflect.TypeFor[Choice](),
	reflect.TypeFor[TextRow](),
	reflect.TypeFor[CashRow](),
	reflect.TypeFor[HoldingRow](),
	reflect.TypeFor[TransactionRow](),
	reflect.TypeFor[LotRow](),
	reflect.TypeFor[HoldingScreenFigures](),
	reflect.TypeFor[Allocation](),
	reflect.TypeFor[AllocationSlice](),
	reflect.TypeFor[AccountScreen](),
	reflect.TypeFor[PortfolioScreen](),
	reflect.TypeFor[BrokerageScreen](),
	reflect.TypeFor[HoldingScreen](),
	reflect.TypeFor[SplitRow](),
	reflect.TypeFor[SplitTrade](),
	reflect.TypeFor[SplitFraction](),
	reflect.TypeFor[List[typeParam]](),
	reflect.TypeFor[ErrorResponse](),
	reflect.TypeFor[ErrorDetail](),
	reflect.TypeFor[Shortfall](),
	reflect.TypeFor[TransactionMonth](),
	reflect.TypeFor[TransactionsScreen](),
	reflect.TypeFor[TransactionForm](),
	reflect.TypeFor[TransactionScreen](),
	reflect.TypeFor[ScreenLine](),
	reflect.TypeFor[JobRow](),
	reflect.TypeFor[JobsScreen](),
	reflect.TypeFor[BackupsScreen](),
	reflect.TypeFor[BackupSettings](),
	reflect.TypeFor[BackupSettingsUpdate](),
	reflect.TypeFor[BackupDestinationUpdate](),
	reflect.TypeFor[BackupAddable](),
	reflect.TypeFor[BackupLocationCreate](),
	reflect.TypeFor[BackupLocationChange](),
	reflect.TypeFor[BackupRunStart](),
	reflect.TypeFor[BackupPassphraseGenerate](),
	reflect.TypeFor[BackupPassphraseGenerated](),
	reflect.TypeFor[BackupPassphraseConfirm](),
	reflect.TypeFor[BackupPassphraseConfirmed](),
	reflect.TypeFor[BackupPassphraseReveal](),
	reflect.TypeFor[BackupPassphraseRevealed](),
	reflect.TypeFor[BackupLast](),
	reflect.TypeFor[BackupFailure](),
	reflect.TypeFor[BackupKindSummary](),
	reflect.TypeFor[BackupItem](),
	reflect.TypeFor[BackupLocation](),
	reflect.TypeFor[BackupTest](),
	reflect.TypeFor[Chart](),
	reflect.TypeFor[ChartParts](),
	reflect.TypeFor[ChartPoint](),
	reflect.TypeFor[Amount](),
	reflect.TypeFor[Panel](),
	reflect.TypeFor[PluginUI](),
	reflect.TypeFor[TransactionEntry](),
	reflect.TypeFor[NavigationEntry](),
	// A plugin's views and actions, the SDK's types: what POST /plugins/{id}/views/{view} and
	// /actions/{action} take and answer.
	reflect.TypeFor[sdk.ViewRequest](),
	reflect.TypeFor[PluginView](),
	reflect.TypeFor[PluginNode](),
	reflect.TypeFor[sdk.Option](),
	reflect.TypeFor[sdk.Target](),
	reflect.TypeFor[sdk.Confirmation](),
	reflect.TypeFor[sdk.Value](),
	reflect.TypeFor[sdk.ActionRequest](),
	reflect.TypeFor[sdk.ActionResult](),
	reflect.TypeFor[sdk.CloseResult](),
	reflect.TypeFor[sdk.MessageResult](),
	reflect.TypeFor[sdk.FieldErrorsResult](),
	reflect.TypeFor[sdk.ViewResult](),
	reflect.TypeFor[sdk.RefreshResult](),
}

// typeParam stands for T when a generic type is listed in clientTypes.
type typeParam struct{}

// TypeScript returns the TypeScript declarations of clientTypes, the currency table, the portfolio icons and the
// locales.
func TypeScript() string {
	var b strings.Builder
	b.WriteString("// Code generated by `make types` from internal/api. DO NOT EDIT.\n\nexport type Decimal = string;\n")
	tags := map[reflect.Type]string{} // each variant of a union in clientTypes, with its "type"
	names := map[string]bool{}
	for _, t := range clientTypes {
		if names[tsName(t)] {
			panic("api: two client types are named " + tsName(t) + " in TypeScript")
		}
		names[tsName(t)] = true
		for tag, v := range strict.Variants(t) {
			tags[v] = tag
		}
	}
	for _, t := range clientTypes {
		if variants := strict.Variants(t); variants != nil { // a union: one of its variants, told by "type"
			var members []string
			for _, tag := range slices.Sorted(maps.Keys(variants)) {
				members = append(members, tsName(variants[tag]))
			}
			// As Biome formats it: on one line when it fits in 80 characters.
			if line := fmt.Sprintf("export type %s = %s;", tsName(t), strings.Join(members, " | ")); len(line) <= 80 {
				fmt.Fprintf(&b, "\n%s\n", line)
			} else {
				fmt.Fprintf(&b, "\nexport type %s =\n  | %s;\n", tsName(t), strings.Join(members, "\n  | "))
			}
			continue
		}
		fmt.Fprintf(&b, "\nexport interface %s {\n", tsName(t))
		if tag, ok := tags[t]; ok {
			fmt.Fprintf(&b, "  type: %q;\n", tag)
		}
		for i := range t.NumField() {
			f := t.Field(i)
			if strict.IsOptional(f.Type) { // a key that may be left out
				fmt.Fprintf(&b, "  %s?: %s;\n", strict.JSONName(f), tsType(f.Type.Field(1).Type))
			} else {
				fmt.Fprintf(&b, "  %s: %s;\n", strict.JSONName(f), tsType(f.Type))
			}
		}
		b.WriteString("}\n")
	}
	b.WriteString("\n/** Each supported currency's minor unit, by code: the Go table Currencies. */\nexport const currencies: Record<string, number> = {\n")
	for _, c := range slices.Sorted(maps.Keys(Currencies)) {
		fmt.Fprintf(&b, "  %s: %d,\n", c, Currencies[c])
	}
	b.WriteString("};\n")
	b.WriteString("\n/** The icons a portfolio may have, each with its group, in the order a picker shows them: the Go table PortfolioIconGroups. */\nexport const portfolioIcons: Record<string, string> = {\n")
	for _, g := range PortfolioIconGroups {
		for _, icon := range g.Icons {
			fmt.Fprintf(&b, "  %s: %q,\n", icon, g.Group)
		}
	}
	b.WriteString("};\n")
	b.WriteString("\n/** The number and date formats a user may choose, by tag, with their names, in the order a picker shows them: the Go table Locales. */\nexport const locales: Record<string, string> = {\n")
	for _, l := range Locales {
		fmt.Fprintf(&b, "  %q: %q,\n", l.Tag, l.Name)
	}
	b.WriteString("};\n")
	return b.String()
}

func tsType(t reflect.Type) string {
	switch {
	case t == reflect.TypeFor[decimal.Decimal]():
		return "Decimal"
	case t == reflect.TypeFor[typeParam]():
		return "T"
	case t == reflect.TypeFor[uuid.UUID](), t == reflect.TypeFor[time.Time](): // sent as text: a UUID, an RFC 3339 instant
		return "string"
	}
	switch t.Kind() {
	case reflect.Pointer:
		return tsType(t.Elem()) + " | null"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "number"
	case reflect.Slice:
		if item := tsType(t.Elem()); !strings.Contains(item, " ") {
			return item + "[]"
		} else {
			return "(" + item + ")[]"
		}
	case reflect.Map: // a nil map is sent as null
		return "Record<string, " + tsType(t.Elem()) + "> | null"
	case reflect.Struct:
		return tsName(t)
	case reflect.Interface:
		if t == reflect.TypeFor[any]() {
			return "unknown"
		}
		if strict.Variants(t) != nil {
			return tsName(t)
		}
	}
	panic(fmt.Sprintf("api: no TypeScript type for %s", t))
}

// tsName is the TypeScript name of a struct type: "Meta", or "List<Meta>" for an instance of a generic type.
func tsName(t reflect.Type) string {
	name, arg, generic := strings.Cut(t.Name(), "[") // reflect names an instance "List[full/package/path.Meta]"
	if !generic {
		return name
	}
	arg = strings.TrimSuffix(arg[strings.LastIndex(arg, ".")+1:], "]")
	if arg == "typeParam" {
		arg = "T"
	}
	return name + "<" + arg + ">"
}
