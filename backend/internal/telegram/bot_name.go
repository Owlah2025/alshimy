package telegram

// BotName is an expression for a row of site_settings: the bot's name in links, or
// NULL. There is one only when the admins allow Telegram and the worker, which alone
// has the bot's token, got the name from Telegram (spec 006, FR-030).
const BotName = `CASE WHEN answers_by_telegram THEN
	(SELECT NULLIF(detail->>'username', '') FROM service_checks WHERE name = 'telegram') END`
