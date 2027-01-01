package api

import "slices"

// PortfolioIconGroups are the icons a portfolio may have, by group, in the order a picker shows them. The names are
// those the current app stores (the Material Design icons of react-icons, such as "MdWallet"), so its data maps one
// to one. `make types` writes this table into the web app, which draws each icon from web/src/icons.ts.
var PortfolioIconGroups = []struct {
	Group string
	Icons []string
}{
	{"money", []string{
		"MdWallet", "MdAccountBalanceWallet", "MdAccountBalance", "MdSavings", "MdAttachMoney", "MdMonetizationOn",
		"MdPaid", "MdPayments", "MdCreditCard", "MdCreditScore", "MdCurrencyExchange", "MdCurrencyBitcoin",
		"MdEuroSymbol", "MdPriceCheck", "MdReceiptLong", "MdRequestQuote", "MdPointOfSale", "MdLocalAtm",
	}},
	{"charts", []string{
		"MdTrendingUp", "MdTrendingDown", "MdShowChart", "MdBarChart", "MdStackedLineChart", "MdPieChart",
		"MdInsights", "MdAnalytics", "MdQueryStats", "MdCandlestickChart", "MdAssessment",
	}},
	{"homeAndWork", []string{
		"MdHome", "MdHouse", "MdApartment", "MdVilla", "MdCottage", "MdRealEstateAgent", "MdMeetingRoom",
		"MdBusiness", "MdBusinessCenter", "MdWork", "MdStore", "MdStorefront", "MdFactory", "MdCorporateFare",
	}},
	{"life", []string{
		"MdShoppingCart", "MdShoppingBag", "MdDirectionsCar", "MdFlight", "MdBeachAccess", "MdSchool", "MdMenuBook",
		"MdRestaurant", "MdLocalCafe", "MdFitnessCenter", "MdSportsEsports", "MdMusicNote", "MdMovie",
		"MdCameraAlt", "MdComputer", "MdPhoneIphone", "MdPets", "MdChildFriendly", "MdHealthAndSafety",
		"MdMedicalServices", "MdCardGiftcard", "MdRedeem", "MdVolunteerActivism", "MdCelebration",
	}},
	{"symbols", []string{
		"MdStar", "MdFavorite", "MdBolt", "MdRocketLaunch", "MdDiamond", "MdEmojiEvents", "MdShield", "MdSecurity",
		"MdLock", "MdLightbulb", "MdFlag", "MdAnchor", "MdKey", "MdWorkspacePremium",
	}},
	{"nature", []string{"MdEco", "MdPark", "MdForest", "MdWaterDrop", "MdSolarPower"}},
}

// IsPortfolioIcon says whether name is an icon of PortfolioIconGroups.
func IsPortfolioIcon(name string) bool {
	for _, g := range PortfolioIconGroups {
		if slices.Contains(g.Icons, name) {
			return true
		}
	}
	return false
}
