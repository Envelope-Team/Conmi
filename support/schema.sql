CREATE TABLE IF NOT EXISTS tickets(id TEXT PRIMARY KEY,client TEXT NOT NULL,session TEXT NOT NULL,expires INTEGER NOT NULL, reader TEXT NOT NULL, device TEXT NOT NULL,state TEXT NOT NULL DEFAULT 'open');
CREATE TABLE IF NOT EXISTS messages(id INTEGER PRIMARY KEY,ticket TEXT NOT NULL,author TEXT NOT NULL,body TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS thread ON messages(ticket,id);
-- Счётчики ограничения частоты запросов: защита от спама обращениями и от
-- перебора пароля кабинета. key — SHA-256 от названия лимита и IP клиента (сам
-- IP не хранится), bucket — номер временного окна. Worker создаёт таблицу сам,
-- если её нет, здесь она описана для полноты схемы.
CREATE TABLE IF NOT EXISTS rate(key TEXT NOT NULL,bucket INTEGER NOT NULL,count INTEGER NOT NULL,expires INTEGER NOT NULL,PRIMARY KEY(key,bucket));
CREATE INDEX IF NOT EXISTS rate_expires ON rate(expires);
