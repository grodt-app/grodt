package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/imports"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
	"github.com/grodt-app/grodt/internal/screens"
)

// postImportPreview reads a broker's CSV file for one of the user's accounts, resolves its mapping (the request's, or
// the account's saved mapping, or the guess when the request sends none), plans its rows and answers the preview
// formatted in the user's locale.
func (s *Server) postImportPreview(w http.ResponseWriter, r *http.Request) error {
	var req api.ImportRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	account, accountID, err := s.importAccount(r, req)
	if err != nil {
		return err
	}
	table, err := readImportFile(req.File)
	if err != nil {
		return err
	}
	var mapping api.ImportMapping
	savedMappingUsed := false
	if req.Mapping != nil {
		mapping = normalizeMapping(*req.Mapping)
	} else {
		saved, err := imports.NewStore(s.db, s.now).Get(r.Context(), accountID)
		if err != nil {
			return err
		}
		savedMappingUsed = saved != nil
		mapping = normalizeMapping(imports.ResolveMapping(table, saved))
	}
	if fields := imports.CheckMapping(table, mapping); len(fields) > 0 {
		out := screens.Import(screens.ImportInput{Format: format.For(currentUser(r).Locale), Table: table,
			Mapping: mapping, MappingErrors: map[string]string(fields), Saved: savedMappingUsed})
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	ctx, err := s.importPlanContext(r.Context(), currentUser(r).ID, account, accountID)
	if err != nil {
		return err
	}
	plan := imports.Plan(table, mapping, ctx)
	out := screens.Import(screens.ImportInput{Format: format.For(currentUser(r).Locale), Table: table,
		Mapping: mapping, Plan: plan, Saved: savedMappingUsed})
	writeJSON(w, http.StatusOK, out)
	return nil
}

// postImport imports a broker's CSV file's ready rows into one of the user's accounts in one ledger write, skipping
// the rest, and then saves its mapping (the instrument entries the file used, merged into the saved ones). It refuses
// when nothing is ready. A repeat with a new Idempotency-Key finds the rows already in the ledger and writes nothing,
// counting them as duplicates.
func (s *Server) postImport(w http.ResponseWriter, r *http.Request) error {
	var req api.ImportRequest
	key, today, err := s.readCreate(w, r, &req)
	if err != nil {
		return err
	}
	if req.Mapping == nil {
		return invalidField("mapping", "Send a mapping.")
	}
	account, accountID, err := s.importAccount(r, req)
	if err != nil {
		return err
	}
	table, err := readImportFile(req.File)
	if err != nil {
		return err
	}
	mapping := normalizeMapping(*req.Mapping)
	if fields := imports.CheckMapping(table, mapping); len(fields) > 0 {
		return invalid(map[string]string(fields))
	}
	ctx, err := s.importPlanContext(r.Context(), currentUser(r).ID, account, accountID)
	if err != nil {
		return err
	}
	plan := imports.Plan(table, mapping, ctx)
	if plan.Counts.Ready == 0 {
		if plan.Counts.Duplicates > 0 {
			return invalidField("file", "Nothing in this file is new to import.")
		}
		return invalidField("file", "Nothing in this file can be imported.")
	}
	items, lines, err := importBatch(req, accountID, plan)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		if _, err := s.ledger.Import(r.Context(), currentUser(r).ID, today, key, api.TransactionBatch{Items: items}); err != nil {
			var itemErr *ledger.ItemError
			if errors.As(err, &itemErr) && itemErr.Index >= 0 && itemErr.Index < len(lines) {
				message := itemErr.Err.Error()
				if refusal, ok := ledger.RefusalOf(itemErr.Err); ok {
					message = refusal.Message
				}
				field := "rows." + strconv.Itoa(lines[itemErr.Index])
				return newError(http.StatusUnprocessableEntity, "validation_failed", message, map[string]string{field: message})
			}
			if err := ledgerError(err); err != nil {
				return err
			}
		}
		if s.fx != nil && s.jobs != nil {
			s.queueFX(r.Context())
		}
	}
	store := imports.NewStore(s.db, s.now)
	saved, err := store.Get(r.Context(), accountID)
	if err != nil {
		return err
	}
	merged := map[string]string{}
	if saved != nil {
		for k, v := range saved.Instruments {
			merged[k] = v
		}
	}
	for _, value := range imports.InstrumentValues(table, mapping) {
		if id := mapping.Instruments[value]; id != "" {
			merged[value] = id
		}
	}
	toSave := mapping
	toSave.Instruments = merged
	if err := store.Put(r.Context(), accountID, toSave); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, api.ImportAnswer{
		Imported: plan.Counts.Ready, Duplicates: plan.Counts.Duplicates,
		Skipped: plan.Counts.Problems, Ignored: plan.Counts.Ignored,
	})
	return nil
}

// importAccount loads the user's account and checks their portfolio when the request names one. Unknown or another
// user's account or portfolio is errNotFound.
func (s *Server) importAccount(r *http.Request, req api.ImportRequest) (api.Account, uuid.UUID, error) {
	owner := currentUser(r).ID
	id, err := uuid.Parse(req.AccountID)
	if err != nil {
		return api.Account{}, uuid.UUID{}, errNotFound
	}
	account, err := places.Account(r.Context(), s.db, owner, id)
	if errors.Is(err, places.ErrNotFound) {
		return api.Account{}, uuid.UUID{}, errNotFound
	} else if err != nil {
		return api.Account{}, uuid.UUID{}, err
	}
	if req.PortfolioID != nil {
		portfolioID, err := uuid.Parse(*req.PortfolioID)
		if err != nil {
			return api.Account{}, uuid.UUID{}, errNotFound
		}
		own, err := places.OwnPortfolio(r.Context(), s.db, owner, portfolioID)
		if err != nil {
			return api.Account{}, uuid.UUID{}, err
		}
		if own == 0 {
			return api.Account{}, uuid.UUID{}, errNotFound
		}
	}
	return account, id, nil
}

// readImportFile reads the file with package imports, mapping its refusal to validation_failed on file.
func readImportFile(file string) (imports.Table, error) {
	table, err := imports.Read(file)
	if err == nil {
		return table, nil
	}
	var fields imports.Invalid
	if errors.As(err, &fields) {
		return imports.Table{}, invalid(map[string]string(fields))
	}
	return imports.Table{}, err
}

// normalizeMapping makes the mapping's maps non-nil.
func normalizeMapping(m api.ImportMapping) api.ImportMapping {
	if m.Types == nil {
		m.Types = map[string]string{}
	}
	if m.Instruments == nil {
		m.Instruments = map[string]string{}
	}
	return m
}

// importPlanContext loads what planning needs: the account's currency, the user's instruments and every existing
// transaction of the account.
func (s *Server) importPlanContext(ctx context.Context, owner uuid.UUID, account api.Account, accountID uuid.UUID) (imports.PlanContext, error) {
	instruments, err := s.ledger.Instruments(ctx, owner)
	if err != nil {
		return imports.PlanContext{}, err
	}
	ctxInstruments := make([]imports.Instrument, len(instruments))
	for i, ins := range instruments {
		ctxInstruments[i] = imports.Instrument{ID: ins.ID.String(), Symbol: ins.Symbol, Currency: ins.Currency}
	}
	var existing []imports.Existing
	cursor := ""
	for {
		page, next, err := s.ledger.List(ctx, owner, ledger.Filter{Scope: ledger.Scope{AccountID: &accountID}}, cursor, 200)
		if err != nil {
			return imports.PlanContext{}, err
		}
		for _, t := range page {
			ex := imports.Existing{Date: t.Date, Type: t.Type, Amount: t.Amount.Amount.String(), Currency: t.Amount.Currency}
			if t.InstrumentID != nil {
				ex.InstrumentID = t.InstrumentID.String()
			}
			if t.Quantity != nil {
				ex.Quantity = t.Quantity.String()
			}
			if t.TransferID != nil {
				ex.TransferID = t.TransferID.String()
			}
			existing = append(existing, ex)
		}
		if next == nil || *next == "" {
			break
		}
		cursor = *next
	}
	return imports.PlanContext{Currency: account.Currency, Instruments: ctxInstruments, Existing: existing}, nil
}

// importBatch turns a plan's ready items into the ledger batch items, with the file line of each item's first row.
func importBatch(req api.ImportRequest, accountID uuid.UUID, plan imports.Planned) (items []api.BatchItem, lines []int, err error) {
	account := accountID.String()
	for _, item := range plan.Items {
		switch item.Kind {
		case "buy", "sell":
			quantity, err := decimal.NewFromString(item.Quantity)
			if err != nil {
				return nil, nil, err
			}
			price, err := decimal.NewFromString(item.Price)
			if err != nil {
				return nil, nil, err
			}
			create := api.TransactionCreate{Type: item.Kind, AccountID: account, PortfolioID: req.PortfolioID,
				Date: item.Date, InstrumentID: new(item.InstrumentID), Quantity: &quantity, Price: &price,
				Settlement: new(plan.Settlement)}
			if item.Fee != "" {
				fee, err := decimal.NewFromString(item.Fee)
				if err != nil {
					return nil, nil, err
				}
				create.Fees = &fee
			}
			items = append(items, api.BatchItem{Transaction: &create})
		case "deposit", "withdrawal", "fee":
			amount, err := decimal.NewFromString(item.Amount)
			if err != nil {
				return nil, nil, err
			}
			create := api.TransactionCreate{Type: item.Kind, AccountID: account, PortfolioID: req.PortfolioID,
				Date: item.Date, Amount: &api.Money{Amount: amount, Currency: item.Currency}}
			items = append(items, api.BatchItem{Transaction: &create})
		case "income":
			amount, err := decimal.NewFromString(item.Amount)
			if err != nil {
				return nil, nil, err
			}
			create := api.TransactionCreate{Type: "income", AccountID: account, PortfolioID: req.PortfolioID,
				Date: item.Date, Amount: &api.Money{Amount: amount, Currency: item.Currency},
				Settlement: new(plan.Settlement)}
			if item.InstrumentID != "" {
				create.InstrumentID = new(item.InstrumentID)
			}
			items = append(items, api.BatchItem{Transaction: &create})
		case "exchange":
			outAmount, err := decimal.NewFromString(item.Amount)
			if err != nil {
				return nil, nil, err
			}
			inAmount, err := decimal.NewFromString(item.ToAmount)
			if err != nil {
				return nil, nil, err
			}
			place := api.Place{AccountID: account, PortfolioID: req.PortfolioID}
			transfer := api.TransferCreate{From: place, To: place, Date: item.Date,
				Amount:   &api.Money{Amount: outAmount, Currency: item.Currency},
				ToAmount: &api.Money{Amount: inAmount, Currency: item.ToCurrency}}
			items = append(items, api.BatchItem{Transfer: &transfer})
		default:
			continue
		}
		lines = append(lines, item.Line)
	}
	return items, lines, nil
}
