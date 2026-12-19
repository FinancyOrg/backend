package httpapi

func intPtr(n int) *int { return &n }

func schemaRef(name string) openAPISchema {
	return openAPISchema{Ref: "#/components/schemas/" + name}
}

func stringSchema(desc string) openAPISchema {
	return openAPISchema{Type: "string", Description: desc}
}

func nullableString(desc string) openAPISchema {
	return openAPISchema{Type: "string", Nullable: true, Description: desc}
}

func integerSchema(desc string) openAPISchema {
	return openAPISchema{Type: "integer", Description: desc}
}

func booleanSchema(desc string) openAPISchema {
	return openAPISchema{Type: "boolean", Description: desc}
}

func minorAmountSchema(desc string) openAPISchema {
	return openAPISchema{Type: "string", Pattern: `^-?\d+$`, Description: desc}
}

func positiveMinorString(desc string) openAPISchema {
	return openAPISchema{Type: "string", Pattern: `^\d+$`, Description: desc}
}

func uuidSchema(desc string) openAPISchema {
	return openAPISchema{Type: "string", Format: "uuid", Description: desc}
}

func isoDateSchema(desc string) openAPISchema {
	return openAPISchema{Type: "string", Pattern: `^\d{4}-\d{2}-\d{2}$`, Description: desc}
}

func arrayOf(item openAPISchema) openAPISchema {
	return openAPISchema{Type: "array", Items: &item}
}

func objectSchema(required []string, props map[string]openAPISchema) openAPISchema {
	return openAPISchema{Type: "object", Required: required, Properties: props}
}

func jsonContent(schema openAPISchema) map[string]openAPIMediaType {
	return map[string]openAPIMediaType{"application/json": {Schema: schema}}
}

func textContent() map[string]openAPIMediaType {
	return map[string]openAPIMediaType{"text/plain": {Schema: openAPISchema{Type: "string"}}}
}

func jsonResponse(desc string, schema openAPISchema) openAPIResp {
	return openAPIResp{Description: desc, Content: jsonContent(schema)}
}

func jsonRefResponse(desc, name string) openAPIResp {
	return jsonResponse(desc, schemaRef(name))
}

func textResponse(desc string) openAPIResp {
	return openAPIResp{Description: desc, Content: textContent()}
}

func emptyResponse(desc string) openAPIResp {
	return openAPIResp{Description: desc}
}

func jsonErrorResponse(desc, name string) openAPIResp {
	return jsonRefResponse(desc, name)
}

func mixedBadRequest(desc string) openAPIResp {
	return openAPIResp{
		Description: desc,
		Content: map[string]openAPIMediaType{
			"application/json": {Schema: schemaRef("Error")},
			"text/plain":       {Schema: openAPISchema{Type: "string"}},
		},
	}
}

func domainErrorResponses() map[string]openAPIResp {
	return map[string]openAPIResp{
		"400": mixedBadRequest("Validation failed. Domain errors are JSON {error, message}. Some handlers return a plain-text reason instead."),
		"404": jsonErrorResponse("A referenced ledger object was not found. Codes end in NotFound.", "Error"),
		"409": jsonErrorResponse("The request conflicts with current ledger state.", "Error"),
		"422": jsonErrorResponse("A required ECB rate, valuation price, or functional cost is missing.", "Error"),
	}
}

func jsonBody(required bool, desc string, schema openAPISchema) *openAPIRequestBody {
	return &openAPIRequestBody{
		Description: desc,
		Required:    required,
		Content:     jsonContent(schema),
	}
}

func queryParam(name, desc string, required bool, schema openAPISchema) openAPIParameter {
	return openAPIParameter{Name: name, In: "query", Description: desc, Required: required, Schema: schema}
}

func uuidPath(desc string) openAPIParameter {
	return openAPIParameter{Description: desc, Schema: uuidSchema(desc)}
}

func stringPath(desc string) openAPIParameter {
	return openAPIParameter{Description: desc, Schema: stringSchema(desc)}
}

func withDomain(responses map[string]openAPIResp) map[string]openAPIResp {
	out := domainErrorResponses()
	for k, v := range responses {
		out[k] = v
	}
	return out
}

func openAPISchemas() map[string]openAPISchema {
	rational := objectSchema([]string{"numerator", "denominator"}, map[string]openAPISchema{
		"numerator":   minorAmountSchema("Rational numerator as a decimal string."),
		"denominator": minorAmountSchema("Rational denominator as a decimal string."),
	})
	return map[string]openAPISchema{
		"Error": objectSchema([]string{"error"}, map[string]openAPISchema{
			"error":   stringSchema("Stable error code, for example Unauthorized, AccountNotFound, or NotFound."),
			"message": stringSchema("Human-readable detail. Omitted on some auth and not-found bodies."),
		}),
		"UnauthorizedError": objectSchema([]string{"error"}, map[string]openAPISchema{
			"error": {Type: "string", Enum: []string{"Unauthorized"}},
		}),
		"RateLimited": objectSchema([]string{"error"}, map[string]openAPISchema{
			"error": {Type: "string", Enum: []string{"RateLimited"}},
		}),
		"NotFound": objectSchema([]string{"error", "message"}, map[string]openAPISchema{
			"error":   {Type: "string", Enum: []string{"NotFound"}},
			"message": stringSchema(UnmatchedRouteMessage),
		}),
		"Health": objectSchema([]string{"status", "version"}, map[string]openAPISchema{
			"status":  {Type: "string", Enum: []string{"ok"}},
			"version": stringSchema("Process version from the VERSION file."),
		}),
		"DependencyStatus": objectSchema([]string{"status"}, map[string]openAPISchema{
			"status": {Type: "string", Enum: []string{"ok", "error", "unavailable"}},
		}),
		"Email": objectSchema([]string{"email"}, map[string]openAPISchema{
			"email": stringSchema("Allowlisted session email."),
		}),
		"GoogleLoginRequest": objectSchema([]string{"credential"}, map[string]openAPISchema{
			"credential": stringSchema("Google ID token from Sign In With Google."),
		}),
		"FunctionalChange": objectSchema([]string{"status"}, map[string]openAPISchema{
			"status": stringSchema("running, done, or error."),
			"from":   stringSchema("Commodity id being replaced."),
			"to":     stringSchema("Commodity id being adopted."),
			"error":  stringSchema("Present when status is error."),
		}),
		"AppConfig": objectSchema([]string{"commodityId", "theme", "timezone", "postedJournalCount", "functionalChangeEstimatedMs", "functionalChangePollMs", "functionalChange"}, map[string]openAPISchema{
			"commodityId":                 {Type: "string", Nullable: true, Description: "Functional currency id. Null until the first currency is chosen."},
			"theme":                       {Type: "string", Enum: []string{"light", "dark"}},
			"timezone":                    stringSchema("IANA timezone used for civil month and year buckets."),
			"postedJournalCount":          integerSchema("Posted journal count used by the Settings restamp progress bar."),
			"functionalChangeEstimatedMs": integerSchema("Estimated restamp duration in milliseconds."),
			"functionalChangePollMs":      integerSchema("Suggested poll interval while a restamp job runs."),
			"functionalChange":            {Ref: "#/components/schemas/FunctionalChange", Nullable: true, Description: "Current restamp job, or null when none is stored."},
		}),
		"AppConfigWrite": objectSchema([]string{"commodityId", "theme"}, map[string]openAPISchema{
			"commodityId": stringSchema("Functional currency commodity id."),
			"theme":       {Type: "string", Enum: []string{"light", "dark"}},
			"timezone":    stringSchema("IANA timezone. Invalid values fail in SetLedgerTimezone."),
			"confirm":     booleanSchema("Required true to start a restamp when functional currency is already set to a different commodity."),
		}),
		"DefaultCurrency": objectSchema([]string{"commodityId"}, map[string]openAPISchema{
			"commodityId": stringSchema("Functional currency commodity id."),
		}),
		"DefaultCurrencyUnset": objectSchema([]string{"error", "message", "commodityId"}, map[string]openAPISchema{
			"error":       {Type: "string", Enum: []string{"FunctionalCurrencyNotSet"}},
			"message":     stringSchema("Functional currency is not set"),
			"commodityId": {Type: "string", Nullable: true},
		}),
		"DefaultCurrencyWrite": objectSchema([]string{"commodityId"}, map[string]openAPISchema{
			"commodityId": stringSchema("Functional currency commodity id."),
			"confirm":     booleanSchema("When true and a different currency is already set, starts the restamp job and returns 202."),
		}),
		"DefaultCurrencyCreated": objectSchema([]string{"commodityId", "transactionCostAccount"}, map[string]openAPISchema{
			"commodityId":            stringSchema("Functional currency that was set."),
			"transactionCostAccount": schemaRef("Account"),
			"capitalGainsAccount":    schemaRef("Account"),
		}),
		"Theme": objectSchema([]string{"theme"}, map[string]openAPISchema{
			"theme": {Type: "string", Enum: []string{"light", "dark"}},
		}),
		"ThemeWrite": objectSchema([]string{"theme"}, map[string]openAPISchema{
			"theme": {Type: "string", Enum: []string{"light", "dark"}},
		}),
		"Timezone": objectSchema([]string{"timezone"}, map[string]openAPISchema{
			"timezone": stringSchema("IANA timezone."),
		}),
		"TimezoneWrite": objectSchema([]string{"timezone"}, map[string]openAPISchema{
			"timezone": stringSchema("IANA timezone."),
		}),
		"Commodity": objectSchema([]string{"id", "code", "name", "minorUnits", "kind"}, map[string]openAPISchema{
			"id":         stringSchema("Commodity id. For currencies this is the ISO code."),
			"code":       stringSchema("Display code."),
			"name":       stringSchema("Display name."),
			"minorUnits": integerSchema("Decimal places. Amounts on the wire are integers in these units, encoded as strings."),
			"kind":       {Type: "string", Enum: []string{"currency", "security", "other"}},
		}),
		"CommodityList": objectSchema([]string{"commodities"}, map[string]openAPISchema{
			"commodities": arrayOf(schemaRef("Commodity")),
		}),
		"CommodityWrite": objectSchema([]string{"code", "name"}, map[string]openAPISchema{
			"code":       {Type: "string", MinLength: intPtr(2), MaxLength: intPtr(16), Description: "Commodity code. Length must be 2 to 16."},
			"name":       stringSchema("Display name. Required and non-empty."),
			"minorUnits": integerSchema("Decimal places."),
			"kind":       {Type: "string", Enum: []string{"currency", "security", "other"}},
		}),
		"CommodityCreated": objectSchema([]string{"commodity"}, map[string]openAPISchema{
			"commodity": schemaRef("Commodity"),
		}),
		"Account": objectSchema([]string{"id", "code", "name", "accountType", "parentId", "nativeCommodityId", "createdAt"}, map[string]openAPISchema{
			"id":                uuidSchema("Account id."),
			"code":              stringSchema("Account code."),
			"name":              stringSchema("Account name."),
			"accountType":       {Type: "string", Enum: []string{"asset", "liability", "equity", "income", "expense"}},
			"parentId":          {Type: "string", Format: "uuid", Nullable: true},
			"nativeCommodityId": stringSchema("Native commodity id."),
			"createdAt":         stringSchema("Creation timestamp."),
		}),
		"AccountList": objectSchema([]string{"accounts"}, map[string]openAPISchema{
			"accounts": arrayOf(schemaRef("Account")),
		}),
		"AccountResponse": objectSchema([]string{"account"}, map[string]openAPISchema{
			"account": schemaRef("Account"),
		}),
		"AccountWrite": objectSchema([]string{"name"}, map[string]openAPISchema{
			"code":                stringSchema("Account code. Empty lets the ledger assign one."),
			"name":                stringSchema("Account name. Required and non-empty after trim."),
			"accountType":         {Type: "string", Enum: []string{"asset", "liability", "equity", "income", "expense"}},
			"parentId":            {Type: "string", Nullable: true},
			"nativeCommodityId":   {Type: "string", Nullable: true},
			"openingBalanceMinor": {Type: "string", Pattern: `^-?\d+$`, Nullable: true, Description: "Optional opening balance in minor units. Empty string is ignored."},
			"hidden":              booleanSchema("Mongo presentation flag. Does not change ledger facts."),
			"liquid":              booleanSchema("Mongo presentation flag. Does not change ledger facts."),
		}),
		"AccountPatch": objectSchema(nil, map[string]openAPISchema{
			"name":              stringSchema("Replacement name."),
			"accountType":       {Type: "string", Enum: []string{"asset", "liability", "equity", "income", "expense"}},
			"nativeCommodityId": stringSchema("Replacement native commodity id."),
			"hidden":            booleanSchema("Replacement hidden flag."),
			"liquid":            booleanSchema("Replacement liquid flag."),
		}),
		"Balance": objectSchema([]string{"accountId", "commodityId", "minor"}, map[string]openAPISchema{
			"accountId":   stringSchema("Account id."),
			"commodityId": stringSchema("Commodity id of the native balance."),
			"minor":       minorAmountSchema("Signed balance in minor units."),
		}),
		"BalanceResponse": objectSchema([]string{"balance"}, map[string]openAPISchema{
			"balance": schemaRef("Balance"),
		}),
		"BalanceList": objectSchema([]string{"balances"}, map[string]openAPISchema{
			"balances": arrayOf(schemaRef("Balance")),
		}),
		"JournalCost": objectSchema([]string{"perUnitNumerator", "perUnitDenominator", "commodityId"}, map[string]openAPISchema{
			"perUnitNumerator":   minorAmountSchema("Cost per unit numerator."),
			"perUnitDenominator": minorAmountSchema("Cost per unit denominator."),
			"commodityId":        stringSchema("Cost commodity id."),
			"date":               nullableString("Optional cost date."),
			"label":              nullableString("Optional cost label."),
		}),
		"JournalPrice": objectSchema([]string{"perUnitNumerator", "perUnitDenominator", "commodityId"}, map[string]openAPISchema{
			"perUnitNumerator":   minorAmountSchema("Price per unit numerator."),
			"perUnitDenominator": minorAmountSchema("Price per unit denominator."),
			"commodityId":        stringSchema("Price commodity id."),
		}),
		"JournalPostingWrite": objectSchema([]string{"accountId", "unitsMinor", "commodityId"}, map[string]openAPISchema{
			"accountId":   uuidSchema("Posting account id."),
			"unitsMinor":  minorAmountSchema("Signed units in minor units."),
			"commodityId": stringSchema("Posting commodity id."),
			"cost":        schemaRef("JournalCost"),
			"price":       schemaRef("JournalPrice"),
			"memo":        nullableString("Optional posting memo."),
		}),
		"JournalWrite": objectSchema([]string{"effectiveDate", "postings"}, map[string]openAPISchema{
			"effectiveDate": isoDateSchema("Civil effective date."),
			"postedAt":      nullableString("Optional posted timestamp."),
			"description":   nullableString("Optional journal description."),
			"postings":      {Type: "array", MinItems: intPtr(2), Items: schemaPtr("JournalPostingWrite"), Description: "At least two postings."},
		}),
		"JournalUnits": objectSchema([]string{"minor", "commodityId"}, map[string]openAPISchema{
			"minor":       minorAmountSchema("Signed minor units."),
			"commodityId": stringSchema("Commodity id."),
		}),
		"JournalPosting": objectSchema([]string{"accountId", "units", "weight", "lineOrder", "memo"}, map[string]openAPISchema{
			"accountId": uuidSchema("Posting account id."),
			"units":     schemaRef("JournalUnits"),
			"weight":    schemaRef("JournalUnits"),
			"lineOrder": integerSchema("Zero-based posting order."),
			"memo":      nullableString("Posting memo."),
			"cost": objectSchema([]string{"perUnit", "commodityId", "date", "label"}, map[string]openAPISchema{
				"perUnit":     rational,
				"commodityId": stringSchema("Cost commodity id."),
				"date":        nullableString("Cost date."),
				"label":       nullableString("Cost label."),
			}),
			"price": objectSchema([]string{"perUnit", "commodityId"}, map[string]openAPISchema{
				"perUnit":     rational,
				"commodityId": stringSchema("Price commodity id."),
			}),
		}),
		"JournalEntry": objectSchema([]string{"id", "effectiveDate", "description", "status", "createdAt", "postedAt", "postings"}, map[string]openAPISchema{
			"id":            uuidSchema("Journal entry id."),
			"effectiveDate": isoDateSchema("UTC civil date derived from the stored effective date."),
			"description":   nullableString("Journal description."),
			"status":        {Type: "string", Enum: []string{"draft", "posted"}},
			"createdAt":     stringSchema("Creation timestamp."),
			"postedAt":      nullableString("Posted timestamp."),
			"postings":      arrayOf(schemaRef("JournalPosting")),
			"datetime":      stringSchema("Present on POST /api/v1/transaction. Copied from effectiveDate."),
		}),
		"JournalResponse": objectSchema([]string{"entry"}, map[string]openAPISchema{
			"entry": schemaRef("JournalEntry"),
		}),
		"JournalList": objectSchema([]string{"entries", "hasMore", "limit", "offset"}, map[string]openAPISchema{
			"entries": arrayOf(schemaRef("JournalEntry")),
			"hasMore": booleanSchema("True when more rows exist after this page."),
			"limit":   integerSchema("Page size after clamping to 1..200. Default 50."),
			"offset":  integerSchema("Row offset after clamping at 0."),
		}),
		"TransactionWrite": objectSchema([]string{"creditAccountId", "debitAccountId", "creditAmountMinor"}, map[string]openAPISchema{
			"creditAccountId":   uuidSchema("Account credited."),
			"debitAccountId":    uuidSchema("Account debited. Must differ from creditAccountId."),
			"creditAmountMinor": positiveMinorString("Positive credit amount in minor units."),
			"debitAmountMinor":  {Type: "string", Pattern: `^\d+$`, Nullable: true, Description: "Optional positive debit amount. Empty string is ignored."},
			"datetime":          nullableString("Optional transaction datetime."),
			"description":       nullableString("Optional description."),
		}),
		"TransactionCreated": objectSchema([]string{"entry", "transactionCostMinor"}, map[string]openAPISchema{
			"entry":                schemaRef("JournalEntry"),
			"transactionCostMinor": stringSchema("Booked transaction-cost amount in minor units, as a string."),
		}),
		"TransactionPatch": objectSchema(nil, map[string]openAPISchema{
			"datetime":    nullableString("Replacement datetime."),
			"description": nullableString("Replacement description."),
		}),
		"Gone": objectSchema([]string{"error", "message"}, map[string]openAPISchema{
			"error":   {Type: "string", Enum: []string{"Gone"}},
			"message": stringSchema("POST /api/exchanges is disabled; use POST /api/v1/transaction"),
		}),
		"Price": objectSchema([]string{"baseCommodityId", "quoteCommodityId", "price", "observedAt", "source"}, map[string]openAPISchema{
			"baseCommodityId":  stringSchema("Base commodity id."),
			"quoteCommodityId": stringSchema("Quote commodity id."),
			"price":            rational,
			"observedAt":       stringSchema("Observation timestamp or date."),
			"source":           stringSchema("Price source, for example ecb."),
		}),
		"PriceList": objectSchema([]string{"prices"}, map[string]openAPISchema{
			"prices": arrayOf(schemaRef("Price")),
		}),
		"ValuedBalance": objectSchema([]string{"accountId", "accountType", "reportingMinor", "reportingCommodityId", "native"}, map[string]openAPISchema{
			"accountId":            stringSchema("Account id."),
			"accountType":          {Type: "string", Enum: []string{"asset", "liability", "equity", "income", "expense"}},
			"reportingMinor":       minorAmountSchema("Balance valued in functional currency minor units."),
			"reportingCommodityId": stringSchema("Functional currency id."),
			"native":               schemaRef("Balance"),
		}),
		"NetWorthReport": objectSchema([]string{"reportingCommodityId", "asOf", "assets", "liabilities", "totalAssetsMinor", "totalLiabilitiesMinor", "netWorthMinor"}, map[string]openAPISchema{
			"reportingCommodityId":  stringSchema("Functional currency id."),
			"asOf":                  stringSchema("Valuation timestamp."),
			"assets":                arrayOf(schemaRef("ValuedBalance")),
			"liabilities":           arrayOf(schemaRef("ValuedBalance")),
			"totalAssetsMinor":      minorAmountSchema("Total assets in functional minor units."),
			"totalLiabilitiesMinor": minorAmountSchema("Total liabilities in functional minor units."),
			"netWorthMinor":         minorAmountSchema("Net worth in functional minor units."),
		}),
		"NetWorthResponse": objectSchema([]string{"report"}, map[string]openAPISchema{
			"report": schemaRef("NetWorthReport"),
		}),
		"FxRate": objectSchema([]string{"fromCommodityId", "toCommodityId", "rateNumerator", "rateDenominator", "observedDate", "asOfDate"}, map[string]openAPISchema{
			"fromCommodityId": stringSchema("Source commodity id."),
			"toCommodityId":   stringSchema("Target commodity id."),
			"rateNumerator":   minorAmountSchema("Cross-rate numerator."),
			"rateDenominator": minorAmountSchema("Cross-rate denominator."),
			"observedDate":    stringSchema("ECB observation date."),
			"asOfDate":        stringSchema("Date the quote was requested for."),
		}),
		"Retranslation": objectSchema([]string{"retranslationMinor", "netWorthMinor", "incomeExpenseMinor", "reportingCommodityId"}, map[string]openAPISchema{
			"retranslationMinor":   minorAmountSchema("Pending retranslation in functional minor units."),
			"netWorthMinor":        minorAmountSchema("Net worth in functional minor units."),
			"incomeExpenseMinor":   minorAmountSchema("Income minus expense in functional minor units."),
			"reportingCommodityId": stringSchema("Functional currency id."),
		}),
		"RetranslationWrite": objectSchema(nil, map[string]openAPISchema{
			"datetime":    nullableString("Optional booking datetime."),
			"amountMinor": {Type: "string", Pattern: `^-?\d+$`, Nullable: true, Description: "Optional signed amount override. Empty string is ignored."},
		}),
		"RetranslationPosted": objectSchema([]string{"retranslationMinor", "netWorthMinor", "incomeExpenseMinor", "reportingCommodityId", "bookedMinor"}, map[string]openAPISchema{
			"retranslationMinor":   minorAmountSchema("Pending retranslation in functional minor units."),
			"netWorthMinor":        minorAmountSchema("Net worth in functional minor units."),
			"incomeExpenseMinor":   minorAmountSchema("Income minus expense in functional minor units."),
			"reportingCommodityId": stringSchema("Functional currency id."),
			"bookedMinor":          minorAmountSchema("Amount booked by this call. \"0\" when nothing was posted."),
			"entry":                schemaRef("JournalEntry"),
			"expenseAccount":       schemaRef("Account"),
			"offsetAccount":        schemaRef("Account"),
		}),
		"ViewAccount": objectSchema([]string{"id", "code", "name", "accountType", "parentId", "nativeCommodityId", "commodity", "balanceMinor", "isHidden", "isLiquid", "deletable", "createdAt"}, map[string]openAPISchema{
			"id":                uuidSchema("Account id."),
			"code":              stringSchema("Account code."),
			"name":              stringSchema("Account name."),
			"accountType":       {Type: "string", Enum: []string{"asset", "liability", "equity", "income", "expense"}},
			"parentId":          {Type: "string", Format: "uuid", Nullable: true},
			"nativeCommodityId": stringSchema("Native commodity id."),
			"commodity":         schemaRef("Commodity"),
			"balanceMinor":      minorAmountSchema("Native balance in minor units."),
			"isHidden":          booleanSchema("Presentation hidden flag."),
			"isLiquid":          booleanSchema("Presentation liquid flag."),
			"deletable":         booleanSchema("True when the account can be deleted."),
			"createdAt":         stringSchema("Creation timestamp."),
		}),
		"ViewAccountRef": objectSchema([]string{"id", "code", "name", "accountType", "commodity"}, map[string]openAPISchema{
			"id":          uuidSchema("Account id."),
			"code":        stringSchema("Account code."),
			"name":        stringSchema("Account name."),
			"accountType": {Type: "string", Enum: []string{"asset", "liability", "equity", "income", "expense"}},
			"commodity":   schemaRef("Commodity"),
		}),
		"ViewPosting": objectSchema([]string{"account", "unitsMinor", "commodity", "memo"}, map[string]openAPISchema{
			"account":    schemaRef("ViewAccountRef"),
			"unitsMinor": minorAmountSchema("Signed posting units."),
			"commodity":  schemaRef("Commodity"),
			"memo":       nullableString("Posting memo."),
		}),
		"ViewTransaction": objectSchema([]string{"id", "date", "description", "status", "category", "from", "to", "amountMinor", "commodity", "toAmountMinor", "toCommodity", "postings"}, map[string]openAPISchema{
			"id":            uuidSchema("Transaction id."),
			"date":          stringSchema("Transaction date."),
			"description":   nullableString("Description."),
			"status":        {Type: "string", Enum: []string{"draft", "posted"}},
			"category":      {Type: "string", Nullable: true, Enum: []string{"income", "expense", "capital_gains"}, Description: "Null when the transaction is not classified."},
			"from":          {Ref: "#/components/schemas/ViewAccountRef", Nullable: true},
			"to":            {Ref: "#/components/schemas/ViewAccountRef", Nullable: true},
			"amountMinor":   {Type: "string", Pattern: `^-?\d+$`, Nullable: true},
			"commodity":     {Ref: "#/components/schemas/Commodity", Nullable: true},
			"toAmountMinor": {Type: "string", Pattern: `^-?\d+$`, Nullable: true},
			"toCommodity":   {Ref: "#/components/schemas/Commodity", Nullable: true},
			"postings":      arrayOf(schemaRef("ViewPosting")),
		}),
		"ViewTransactionResponse": objectSchema([]string{"entry"}, map[string]openAPISchema{
			"entry": schemaRef("ViewTransaction"),
		}),
		"ViewHighlight": objectSchema([]string{"accountId", "name", "commodity", "amountMinor"}, map[string]openAPISchema{
			"accountId":   stringSchema("Account id."),
			"name":        stringSchema("Account name."),
			"commodity":   schemaRef("Commodity"),
			"amountMinor": minorAmountSchema("Highlight amount in minor units."),
		}),
		"ViewTransactionList": objectSchema([]string{"entries", "topExpenses", "topIncomes", "hasMore", "limit", "offset"}, map[string]openAPISchema{
			"entries":     arrayOf(schemaRef("ViewTransaction")),
			"topExpenses": arrayOf(schemaRef("ViewHighlight")),
			"topIncomes":  arrayOf(schemaRef("ViewHighlight")),
			"hasMore":     booleanSchema("True when more rows exist after this page."),
			"limit":       integerSchema("Page size after ledger clamping."),
			"offset":      integerSchema("Row offset after ledger clamping."),
		}),
		"ViewValuedBalance": objectSchema([]string{"accountId", "accountCode", "accountName", "accountType", "reportingMinor", "reportingCommodityId", "native"}, map[string]openAPISchema{
			"accountId":            stringSchema("Account id."),
			"accountCode":          stringSchema("Account code. Empty if the account is missing from the view list."),
			"accountName":          stringSchema("Account name. Empty if the account is missing from the view list."),
			"accountType":          {Type: "string", Enum: []string{"asset", "liability", "equity", "income", "expense"}},
			"reportingMinor":       minorAmountSchema("Balance valued in functional currency."),
			"reportingCommodityId": stringSchema("Functional currency id."),
			"native":               schemaRef("Balance"),
		}),
		"ViewPeriod": objectSchema([]string{"key", "label", "startDate", "endDate", "currencyId", "incomeMinor", "expenseMinor", "capitalGainsMinor", "effectMinor", "netSavingsMinor", "netWorthMinor", "factor", "good"}, map[string]openAPISchema{
			"key":               stringSchema("Period key, YYYY-MM or YYYY."),
			"label":             stringSchema("Display label."),
			"startDate":         isoDateSchema("Period start date."),
			"endDate":           isoDateSchema("Period end date."),
			"currencyId":        stringSchema("Functional currency id."),
			"incomeMinor":       minorAmountSchema("Income in functional minor units."),
			"expenseMinor":      minorAmountSchema("Expense in functional minor units."),
			"capitalGainsMinor": minorAmountSchema("Capital gains in functional minor units."),
			"effectMinor":       minorAmountSchema("Period effect in functional minor units."),
			"netSavingsMinor":   minorAmountSchema("Net savings in functional minor units."),
			"netWorthMinor":     minorAmountSchema("Net worth at period end."),
			"factor":            {Type: "number", Description: "Scale factor used by the period card."},
			"good":              booleanSchema("True when the period card is marked favorable."),
		}),
		"ViewDashboard": objectSchema([]string{"currency", "asOf", "timezone", "netWorthMinor", "totalAssetsMinor", "totalLiabilitiesMinor", "liquidMinor", "assets", "liabilities", "trend"}, map[string]openAPISchema{
			"currency":              schemaRef("Commodity"),
			"asOf":                  stringSchema("Valuation timestamp."),
			"timezone":              stringSchema("Ledger timezone."),
			"netWorthMinor":         minorAmountSchema("Net worth in functional minor units."),
			"totalAssetsMinor":      minorAmountSchema("Total assets in functional minor units."),
			"totalLiabilitiesMinor": minorAmountSchema("Total liabilities in functional minor units."),
			"liquidMinor":           minorAmountSchema("Liquid assets in functional minor units."),
			"assets":                arrayOf(schemaRef("ViewValuedBalance")),
			"liabilities":           arrayOf(schemaRef("ViewValuedBalance")),
			"trend":                 arrayOf(schemaRef("ViewPeriod")),
		}),
		"ViewAccounts": objectSchema([]string{"currency", "accounts"}, map[string]openAPISchema{
			"currency": {Ref: "#/components/schemas/Commodity", Nullable: true, Description: "Functional currency, or null when it is unset or missing from the catalog."},
			"accounts": arrayOf(schemaRef("ViewAccount")),
		}),
		"ViewMonths": objectSchema([]string{"currency", "timezone", "months"}, map[string]openAPISchema{
			"currency": schemaRef("Commodity"),
			"timezone": stringSchema("Ledger timezone."),
			"months":   arrayOf(schemaRef("ViewPeriod")),
		}),
		"ViewYears": objectSchema([]string{"currency", "timezone", "years"}, map[string]openAPISchema{
			"currency": schemaRef("Commodity"),
			"timezone": stringSchema("Ledger timezone."),
			"years":    arrayOf(schemaRef("ViewPeriod")),
		}),
		"ViewRetranslation": objectSchema([]string{"reportingCommodityId", "retranslationMinor", "netWorthMinor", "incomeExpenseMinor", "asOf"}, map[string]openAPISchema{
			"reportingCommodityId": stringSchema("Functional currency id."),
			"retranslationMinor":   minorAmountSchema("Pending retranslation in functional minor units."),
			"netWorthMinor":        minorAmountSchema("Net worth in functional minor units."),
			"incomeExpenseMinor":   minorAmountSchema("Income minus expense in functional minor units."),
			"asOf":                 stringSchema("Preview timestamp."),
		}),
		"OpenAPIDocument": objectSchema([]string{"openapi", "info", "paths"}, map[string]openAPISchema{
			"openapi": stringSchema("OpenAPI version, 3.0.3."),
			"info":    {Type: "object", Description: "Document title, version, and description."},
			"paths":   {Type: "object", Description: "One path item per registered route pattern."},
		}),
	}
}

func schemaPtr(name string) *openAPISchema {
	s := schemaRef(name)
	return &s
}

func journalListQuery() []openAPIParameter {
	return []openAPIParameter{
		queryParam("limit", "Page size. Non-integer values are ignored. The ledger clamps the result to 1..200 and defaults to 50.", false, integerSchema("Requested page size.")),
		queryParam("offset", "Row offset. Non-integer values are ignored. Negative values clamp to 0.", false, integerSchema("Requested offset.")),
		queryParam("account", "Filter to postings on this account id.", false, stringSchema("Account id.")),
		queryParam("from", "Inclusive start date filter.", false, stringSchema("Start date.")),
		queryParam("to", "Inclusive end date filter.", false, stringSchema("End date.")),
		queryParam("q", "Free-text search.", false, stringSchema("Search text.")),
	}
}

func openAPIContracts() map[string]openAPIContract {
	protectedRead := func(summary, desc, okName string) openAPIContract {
		return openAPIContract{
			Summary:     summary,
			Description: desc,
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("OK.", okName),
			}),
		}
	}

	return map[string]openAPIContract{
		"GET /api/health": {
			Summary:         "Process liveness",
			Description:     "Does not open CockroachDB. Stays 200 if the SQL proxy is refusing this instance.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("Process is up.", "Health"),
			},
		},
		"GET /api/openapi.json": {
			Summary:         "OpenAPI document",
			Description:     "Returns this OpenAPI document, generated from the live route table. Also committed at docs/openapi.json.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("The generated OpenAPI 3 document.", "OpenAPIDocument"),
			},
		},
		"GET /api/db/firestore": {
			Summary:         "Mongo ping (legacy path)",
			Description:     "Pings MongoDB. The path name is historical; GET /api/db/mongo is the same handler.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("Mongo answered the ping.", "DependencyStatus"),
				"503": jsonRefResponse("Mongo is unconfigured or the ping failed. status is unavailable or error.", "DependencyStatus"),
			},
		},
		"GET /api/db/mongo": {
			Summary:         "Mongo ping",
			Description:     "Same handler as GET /api/db/firestore.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("Mongo answered the ping.", "DependencyStatus"),
				"503": jsonRefResponse("Mongo is unconfigured or the ping failed. status is unavailable or error.", "DependencyStatus"),
			},
		},
		"POST /api/auth/google": {
			Summary:         "Exchange a Google ID token for a session cookie",
			Description:     "Verifies the token, checks the email allowlist, and sets the __session cookie.",
			SkipDomainError: true,
			RequestBody:     jsonBody(true, "Google credential.", schemaRef("GoogleLoginRequest")),
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("Session cookie set.", "Email"),
				"400": textResponse("Body is missing, invalid JSON, or credential is empty. Plain text \"invalid body\"."),
				"401": jsonErrorResponse("Token verification failed. Body is {\"error\":\"InvalidToken\"}.", "Error"),
				"403": jsonErrorResponse("Email is unverified or not allowlisted. Body is {\"error\":\"NotAllowed\"}.", "Error"),
				"500": textResponse("Session cookie could not be written."),
			},
		},
		"POST /api/auth/dev": {
			Summary:         "Local development login",
			Description:     "Issues a session for the primary allowlisted user. Registered always; returns 404 unless the process was started with DEV_LOGIN. Cross-site browser requests are rejected.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("Session cookie set.", "Email"),
				"403": textResponse("Sec-Fetch-Site is cross-site. Plain text \"forbidden\"."),
				"404": jsonRefResponse("DEV_LOGIN is off. Body matches an unmatched route and points at GET /api/openapi.json.", "NotFound"),
				"500": textResponse("No allowlisted user, or the session cookie could not be written."),
			},
		},
		"POST /api/auth/logout": {
			Summary:         "Clear the session cookie",
			Description:     "Public so an expired session can always be reset. Cross-site browser requests are rejected and the cookie is left alone.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"204": emptyResponse("Cookie cleared."),
				"403": textResponse("Sec-Fetch-Site is cross-site. Plain text \"forbidden\"."),
			},
		},
		"GET /api/auth/me": {
			Summary:         "Current session identity",
			Description:     "Used by the PWA boot: 401 means show the sign-in button.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("Authenticated email.", "Email"),
			},
		},
		"GET /api/config": protectedRead("Read app config", "Returns onboarding and restamp fields. commodityId is null until functional currency is chosen.", "AppConfig"),
		"PUT /api/config": {
			Summary:     "Write app config",
			Description: "Sets theme and timezone, then sets functional currency on first write. A later currency change requires confirm true and starts the restamp job. Success is always 200 with the current config, even while a restamp is running.",
			RequestBody: jsonBody(true, "commodityId is required. theme must be light or dark.", schemaRef("AppConfigWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Updated config.", "AppConfig"),
				"400": textResponse("Invalid JSON, missing commodityId, or theme is not light or dark."),
			}),
		},
		"GET /api/config/default-currency": {
			Summary:     "Read functional currency",
			Description: "409 when functional currency has not been set.",
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Functional currency id.", "DefaultCurrency"),
				"409": jsonRefResponse("Functional currency is not set.", "DefaultCurrencyUnset"),
			}),
		},
		"PUT /api/config/default-currency": {
			Summary:     "Set or change functional currency",
			Description: "First write returns 201. A confirmed change of an existing currency starts the restamp job and returns 202 with AppConfig. An unconfirmed change of an existing currency is rejected by the ledger.",
			RequestBody: jsonBody(true, "commodityId is required.", schemaRef("DefaultCurrencyWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"201": jsonRefResponse("Functional currency set for the first time.", "DefaultCurrencyCreated"),
				"202": jsonRefResponse("Restamp job started. Functional currency is still the previous commodity until the job finishes.", "AppConfig"),
				"400": textResponse("Invalid JSON or empty commodityId. Plain text \"invalid body\"."),
			}),
		},
		"GET /api/config/theme": protectedRead("Read UI theme", "Theme is stored in Mongo.", "Theme"),
		"PUT /api/config/theme": {
			Summary:     "Write UI theme",
			RequestBody: jsonBody(true, "theme must be light or dark.", schemaRef("ThemeWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Stored theme.", "Theme"),
				"400": textResponse("Invalid JSON, or theme is not light or dark."),
			}),
		},
		"GET /api/config/timezone": {
			Summary:         "Read ledger timezone",
			Description:     "Falls back to the default ledger timezone when none is stored.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"200": jsonRefResponse("IANA timezone.", "Timezone"),
			},
		},
		"PUT /api/config/timezone": {
			Summary:     "Write ledger timezone",
			RequestBody: jsonBody(true, "IANA timezone.", schemaRef("TimezoneWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Stored timezone.", "Timezone"),
				"400": mixedBadRequest("Invalid JSON is plain text. An unknown timezone is a domain InvalidSetting error."),
			}),
		},
		"GET /api/commodities": protectedRead("List commodities", "Empty until a currency is created. EUR is not seeded.", "CommodityList"),
		"POST /api/commodities": {
			Summary:     "Create a commodity",
			Description: "Currency codes outside the ECB allowlist return UnsupportedCurrency.",
			RequestBody: jsonBody(true, "code length must be 2 to 16 and name must be non-empty.", schemaRef("CommodityWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"201": jsonRefResponse("Commodity created.", "CommodityCreated"),
				"400": mixedBadRequest("Invalid JSON or commodity fields are plain text. Domain currency errors are JSON."),
			}),
		},
		"GET /api/accounts": protectedRead("List accounts", "Ledger accounts without view presentation flags.", "AccountList"),
		"POST /api/accounts": {
			Summary:     "Create an account",
			RequestBody: jsonBody(true, "name is required.", schemaRef("AccountWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"201": jsonRefResponse("Account created.", "AccountResponse"),
				"400": mixedBadRequest("Invalid JSON, empty name, or openingBalanceMinor is plain text. Domain account errors are JSON."),
			}),
		},
		"GET /api/accounts/{id}": {
			Summary:   "Read one account",
			PathNotes: map[string]openAPIParameter{"id": stringPath("Account id. This handler does not reject a non-UUID before lookup.")},
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Account.", "AccountResponse"),
				"404": jsonErrorResponse("No account for this id. Body is {\"error\":\"AccountNotFound\"}.", "Error"),
			}),
		},
		"PATCH /api/accounts/{id}": {
			Summary:     "Update an account",
			PathNotes:   map[string]openAPIParameter{"id": uuidPath("Account id. Non-UUID values return plain-text 400.")},
			RequestBody: jsonBody(true, "Any subset of name, accountType, nativeCommodityId, hidden, and liquid.", schemaRef("AccountPatch")),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Updated account.", "AccountResponse"),
				"400": mixedBadRequest("Non-UUID id or invalid JSON is plain text. Domain account errors are JSON."),
			}),
		},
		"DELETE /api/accounts/{id}": {
			Summary:   "Delete an account",
			PathNotes: map[string]openAPIParameter{"id": uuidPath("Account id. Non-UUID values return plain-text 400.")},
			Responses: withDomain(map[string]openAPIResp{
				"204": emptyResponse("Account deleted."),
				"400": textResponse("id is not a UUID. Plain text \"invalid id\"."),
			}),
		},
		"GET /api/accounts/{id}/balance": {
			Summary:   "Read one account balance",
			PathNotes: map[string]openAPIParameter{"id": stringPath("Account id.")},
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Native balance.", "BalanceResponse"),
			}),
		},
		"GET /api/journal-entries": {
			Summary:     "List journal entries",
			Description: "status defaults to all. Unknown status values are ignored and the default is kept.",
			Query:       append(journalListQuery(), queryParam("status", "posted, draft, or all. Other values are ignored.", false, openAPISchema{Type: "string", Enum: []string{"posted", "draft", "all"}, Default: "all"})),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Journal page.", "JournalList"),
			}),
		},
		"GET /api/journal-entries/{id}": {
			Summary:   "Read one journal entry",
			PathNotes: map[string]openAPIParameter{"id": stringPath("Journal entry id. This handler does not reject a non-UUID before lookup.")},
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Journal entry.", "JournalResponse"),
				"404": jsonErrorResponse("No journal entry for this id. Body is {\"error\":\"JournalEntryNotFound\"}.", "Error"),
			}),
		},
		"POST /api/journal-entries": {
			Summary:     "Post a journal entry",
			RequestBody: jsonBody(true, "effectiveDate must be YYYY-MM-DD and postings must contain at least two lines.", schemaRef("JournalWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"201": jsonRefResponse("Journal posted.", "JournalResponse"),
				"400": mixedBadRequest("Invalid JSON, date, or posting fields are plain text. Domain journal errors are JSON."),
			}),
		},
		"DELETE /api/journal-entries/{id}": {
			Summary:   "Delete a journal entry",
			PathNotes: map[string]openAPIParameter{"id": stringPath("Journal entry id.")},
			Responses: withDomain(map[string]openAPIResp{
				"204": emptyResponse("Journal entry deleted."),
			}),
		},
		"POST /api/exchanges": {
			Summary:         "Disabled exchange endpoint",
			Description:     "Always returns 410. Use POST /api/v1/transaction.",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"410": jsonRefResponse("Endpoint disabled.", "Gone"),
			},
		},
		"GET /api/balances": protectedRead("List account balances", "Native balances for every account.", "BalanceList"),
		"GET /api/prices":   protectedRead("List market prices", "Computes ECB crosses for catalog currencies against functional currency.", "PriceList"),
		"PUT /api/prices/{commodity}/{quote}": {
			Summary:     "Rejected market-price write",
			Description: "Currency market prices are computed from ECB and are not stored. The handler ignores the path values and any body, then returns InvalidPrice.",
			PathNotes: map[string]openAPIParameter{
				"commodity": stringPath("Base commodity id. Accepted by the route and ignored by the handler."),
				"quote":     stringPath("Quote commodity id. Accepted by the route and ignored by the handler."),
			},
			Responses: withDomain(map[string]openAPIResp{
				"400": jsonErrorResponse("Always InvalidPrice after functional currency is required.", "Error"),
			}),
		},
		"GET /api/net-worth": protectedRead("Compute net worth", "Assets, liabilities, and net worth in functional currency.", "NetWorthResponse"),
		"POST /api/v1/transaction": {
			Summary:     "Post a two-sided transaction",
			RequestBody: jsonBody(true, "creditAccountId, debitAccountId, and creditAmountMinor are required.", schemaRef("TransactionWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"201": jsonRefResponse("Transaction posted. entry includes datetime copied from effectiveDate.", "TransactionCreated"),
				"400": mixedBadRequest("Invalid JSON or field format is plain text. Domain transaction errors are JSON."),
			}),
		},
		"GET /api/v1/transaction/{id}": {
			Summary:   "Read one transaction view",
			PathNotes: map[string]openAPIParameter{"id": uuidPath("Transaction id.")},
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("View transaction wrapped in entry.", "ViewTransactionResponse"),
				"400": textResponse("id is not a UUID. Plain text \"invalid id\"."),
				"404": jsonErrorResponse("No journal entry for this id. Body is {\"error\":\"JournalEntryNotFound\"}.", "Error"),
			}),
		},
		"PATCH /api/v1/transaction/{id}": {
			Summary:     "Update transaction datetime or description",
			PathNotes:   map[string]openAPIParameter{"id": uuidPath("Transaction id.")},
			RequestBody: jsonBody(true, "datetime and description are optional.", schemaRef("TransactionPatch")),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Updated journal entry.", "JournalResponse"),
				"400": mixedBadRequest("Non-UUID id or invalid JSON is plain text. Domain errors are JSON."),
			}),
		},
		"DELETE /api/v1/transaction/{id}": {
			Summary:   "Delete a transaction",
			PathNotes: map[string]openAPIParameter{"id": uuidPath("Transaction id.")},
			Responses: withDomain(map[string]openAPIResp{
				"204": emptyResponse("Transaction deleted."),
				"400": textResponse("id is not a UUID. Plain text \"invalid id\"."),
			}),
		},
		"GET /api/v1/fx/rate": {
			Summary: "Quote an ECB cross rate",
			Query: []openAPIParameter{
				queryParam("from", "Source commodity or currency code. Required after trim.", true, stringSchema("Source code.")),
				queryParam("to", "Target commodity or currency code. Required after trim.", true, stringSchema("Target code.")),
				queryParam("date", "Optional as-of date. Empty uses the ledger default.", false, stringSchema("As-of date.")),
			},
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Cross rate.", "FxRate"),
				"400": mixedBadRequest("Missing from or to is plain text. Domain FX errors are JSON."),
			}),
		},
		"GET /api/v1/retranslate": protectedRead("Preview forex retranslation", "Read-only estimate. Does not include asOf; GET /api/v1/view/retranslation does.", "Retranslation"),
		"POST /api/v1/retranslate": {
			Summary:     "Book pending forex retranslation",
			Description: "An empty body is allowed. 200 means nothing was booked. 201 means a journal was posted and entry, expenseAccount, and optional offsetAccount are included.",
			RequestBody: jsonBody(false, "Optional datetime and amountMinor. An empty body is accepted.", schemaRef("RetranslationWrite")),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Preview returned and bookedMinor is 0.", "RetranslationPosted"),
				"201": jsonRefResponse("Retranslation journal posted.", "RetranslationPosted"),
				"400": mixedBadRequest("Invalid JSON or amountMinor is plain text. Domain errors are JSON."),
			}),
		},
		"GET /api/v1/view/dashboard": protectedRead("Dashboard view", "Net worth, liquid assets, valued balances, and trend, all in functional currency.", "ViewDashboard"),
		"GET /api/v1/view/accounts":  protectedRead("Accounts view", "Accounts with native balances and presentation flags.", "ViewAccounts"),
		"GET /api/v1/view/transactions": {
			Summary:     "Transactions view",
			Description: "Always lists posted journals. Query parsing ignores non-integer limit and offset.",
			Query:       journalListQuery(),
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Posted transactions plus top income and expense highlights.", "ViewTransactionList"),
			}),
		},
		"GET /api/v1/view/transactions/{id}": {
			Summary:     "One transaction view",
			Description: "Returns the ViewTransaction object directly, not wrapped in entry.",
			PathNotes:   map[string]openAPIParameter{"id": uuidPath("Transaction id.")},
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("View transaction.", "ViewTransaction"),
				"400": textResponse("id is not a UUID. Plain text \"invalid id\"."),
				"404": jsonErrorResponse("No journal entry for this id. Body is {\"error\":\"JournalEntryNotFound\"}.", "Error"),
			}),
		},
		"GET /api/v1/view/months": {
			Summary: "Month period cards",
			Query: []openAPIParameter{
				queryParam("year", "When set, keeps months whose key starts with this year plus a hyphen.", false, stringSchema("Year prefix, for example 2026.")),
			},
			Responses: withDomain(map[string]openAPIResp{
				"200": jsonRefResponse("Month cards.", "ViewMonths"),
			}),
		},
		"GET /api/v1/view/years":         protectedRead("Year period cards", "Year cards in functional currency.", "ViewYears"),
		"GET /api/v1/view/retranslation": protectedRead("Retranslation view", "Same preview as GET /api/v1/retranslate, plus asOf.", "ViewRetranslation"),
		"DELETE /api/v1/cache": {
			Summary:         "Clear the ledger cache",
			SkipDomainError: true,
			Responses: map[string]openAPIResp{
				"204": emptyResponse("Cache cleared."),
				"500": textResponse("Cache clear failed. Plain text \"internal error\"."),
			},
		},
	}
}
