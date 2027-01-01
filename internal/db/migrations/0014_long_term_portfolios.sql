-- A portfolio is long-term or not: long-term money counts on Home (the total, the chart and year by year). It replaces
-- excluded_from_net_worth: an excluded portfolio becomes not long-term; nothing is left out of the total of everything
-- any more.
ALTER TABLE portfolios ADD COLUMN long_term INTEGER NOT NULL DEFAULT 1 CHECK (long_term IN (0, 1));
UPDATE portfolios SET long_term = 1 - excluded_from_net_worth;
ALTER TABLE portfolios DROP COLUMN excluded_from_net_worth;
