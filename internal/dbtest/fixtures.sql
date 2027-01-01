-- The fixtures dbtest.Seed loads: two users with their places, two equities, and January 2026's rates and quotes.
-- A test that logs in sets a password with auth.SetPassword, or makes its own user: these hashes are placeholders.

INSERT INTO users (id, username, password_hash, home_currency, time_zone, locale) VALUES
	('00000000-0000-7000-8000-000000000001', 'Adam', 'not-a-real-hash', 'EUR', 'Europe/Budapest', 'en-GB'),
	('00000000-0000-7000-8000-000000000002', 'Eve', 'not-a-real-hash', 'EUR', 'Europe/Budapest', 'en-GB');

INSERT INTO brokerages (id, owner_id, name, name_key) VALUES
	('00000000-0000-7000-8000-000000000003', '00000000-0000-7000-8000-000000000001', 'Erste', 'erste'),
	('00000000-0000-7000-8000-000000000008', '00000000-0000-7000-8000-000000000002', 'Revolut', 'revolut');

INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES
	('00000000-0000-7000-8000-000000000004', '00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000003', 'Main', 'main', 'EUR'),
	('00000000-0000-7000-8000-000000000005', '00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000003', 'Dollars', 'dollars', 'USD'),
	('00000000-0000-7000-8000-000000000009', '00000000-0000-7000-8000-000000000002', '00000000-0000-7000-8000-000000000008', 'Everyday', 'everyday', 'EUR');

INSERT INTO portfolios (id, owner_id, name, name_key, currency, position) VALUES
	('00000000-0000-7000-8000-000000000006', '00000000-0000-7000-8000-000000000001', 'Growth', 'growth', 'EUR', 1),
	('00000000-0000-7000-8000-000000000007', '00000000-0000-7000-8000-000000000001', 'Income', 'income', 'EUR', 2),
	('00000000-0000-7000-8000-000000000010', '00000000-0000-7000-8000-000000000002', 'Savings', 'savings', 'EUR', 1);

INSERT INTO instruments (id, kind, symbol, exchange, name, currency) VALUES
	('00000000-0000-7000-8000-000000000011', 'equity', 'VWCE', 'XETR', 'Vanguard FTSE All-World', 'EUR'),
	('00000000-0000-7000-8000-000000000012', 'equity', 'AAPL', 'XNAS', 'Apple', 'USD');

INSERT INTO fx_currencies (currency, rev, fetched_from, fetched_to) VALUES
	('USD', 1, '2026-01-01', '2026-01-31'),
	('HUF', 1, '2026-01-01', '2026-01-31');

WITH RECURSIVE days(d) AS (
	SELECT '2026-01-01'
	UNION ALL SELECT date(d, '+1 day') FROM days WHERE d < '2026-01-31'
)
INSERT INTO fx_rates (currency, date, rate) SELECT 'USD', d, '1.1' FROM days;

WITH RECURSIVE days(d) AS (
	SELECT '2026-01-01'
	UNION ALL SELECT date(d, '+1 day') FROM days WHERE d < '2026-01-31'
)
INSERT INTO fx_rates (currency, date, rate) SELECT 'HUF', d, '400' FROM days;

WITH RECURSIVE days(d) AS (
	SELECT '2026-01-01'
	UNION ALL SELECT date(d, '+1 day') FROM days WHERE d < '2026-01-31'
)
INSERT INTO quotes (instrument_id, date, price, provider_id, fetched_at)
SELECT '00000000-0000-7000-8000-000000000011', d, '100.00', 'test.fake', '2026-02-01T00:00:00.000000Z'
FROM days WHERE strftime('%w', d) NOT IN ('0', '6');

WITH RECURSIVE days(d) AS (
	SELECT '2026-01-01'
	UNION ALL SELECT date(d, '+1 day') FROM days WHERE d < '2026-01-31'
)
INSERT INTO quotes (instrument_id, date, price, provider_id, fetched_at)
SELECT '00000000-0000-7000-8000-000000000012', d, '200.00', 'test.fake', '2026-02-01T00:00:00.000000Z'
FROM days WHERE strftime('%w', d) NOT IN ('0', '6');
