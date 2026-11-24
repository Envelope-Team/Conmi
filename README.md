# Conmi

- windows — Windows Live, Browser Guard и экспериментальный Strict из Conmi-Period-Lite. Нужны Windows x64, Node.js 24 и .NET Framework. Запуск Start.cmd. Подробности и ограничения в windows/README.md.
- android — клиент 0.8, инструкция сборки и исходники сервера в android/chat-server. Проверка сервера из android командой node qa/chat.mjs.
- support — отдельный сайт поддержки, Cloudflare Worker, схема D1 и комплект расширения из архива поддержки. Инструкция в support/README.md.

Следующий этап Windows — клиент api.pleta.org для приглашений и чатов. Затем добровольная передача каталога программ и применение поддерживаемых условий после подтверждения. Код Browser Guard служит отдельному формату импорта.

## Первый push

Распакуйте архив, откройте PowerShell рядом с этим README и создайте пустой Private репозиторий conmi на GitHub.

    git init -b main
    git add .
    git status --short
    git commit -m "Import Conmi Windows, Android, API and support"
    git remote add origin https://github.com/YOUR-LOGIN/conmi.git
    git push -u origin main

Подставьте ваш логин. Рабочие ключи, пароли, базы и резервные копии хранятся отдельно от репозитория. Готовые установочные архивы можно прикреплять к GitHub Releases. Публикация исходников и обновление боевого сервера выполняются отдельно.
