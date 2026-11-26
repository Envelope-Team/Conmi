# Документация Conmi

Это техническая документация проекта. Обзор и быстрый старт — в [корневом README](../README.md), правила коммитов — в [CONTRIBUTING](../CONTRIBUTING.md), сообщения об уязвимостях — в [SECURITY](../SECURITY.md), история изменений — в [CHANGELOG](../CHANGELOG.md).

## С чего начать

| Вы хотите… | Читайте |
|---|---|
| Понять, как устроен проект целиком | [Архитектура](architecture.md) |
| Запустить проект локально и прогнать тесты | [Разработка](development.md) |
| Выкатить изменения на сервер, в Cloudflare или выпустить сборку | [Развёртывание](deployment.md) |
| Узнать, от чего защищён Conmi и как обращаться с секретами | [Безопасность](security.md) |
| Разобраться, какие данные где хранятся и сколько | [Данные и хранение](data.md) |

## Компоненты

| Компонент | Документ |
|---|---|
| Windows: Conmi Live, Browser Guard, Strict | [windows.md](windows.md) |
| Android-клиент | [android.md](android.md) |
| API заданий и чатов (`api.pleta.org`) | [api-chat.md](api-chat.md) |
| Сайт поддержки и снятие ограничений | [support.md](support.md) |
| Платёжный gRPC-сервер | [payments-grpc.md](payments-grpc.md) |

## Документы внутри компонентов

Здесь собраны пошаговые инструкции для пользователей и испытателей. Они дополняют техническую документацию:

- [`windows/README.md`](../windows/README.md) — запуск и использование Windows Live;
- [`windows/Live/Strict/README.md`](../windows/Live/Strict/README.md) — испытание строгого режима в виртуальной машине;
- [`windows/Live/VERIFICATION.md`](../windows/Live/VERIFICATION.md) — что и как проверено на Windows;
- [`android/README.md`](../android/README.md) — устройство Android-клиента и проверка на телефонах;
- [`android/chat-server/README.md`](../android/chat-server/README.md) — переменные окружения API;
- [`support/README.md`](../support/README.md) и [`support/public/README.md`](../support/public/README.md) — публикация поддержки;
- [`gRPC/README.md`](../gRPC/README.md) — запуск платёжного сервера.

## Как поддерживать документацию

- Изменили поведение — обновите документ в том же pull request. Коммит документации: `docs(<область>): ...`.
- Таблицы API в `api-chat.md`, `support.md` и `payments-grpc.md` описывают текущий код. Если меняется формат запроса или ответа, правьте их вместе с кодом.
- Не вставляйте в документацию настоящие пароли, токены, адреса кошельков и персональные данные — только примеры вида `<токен>`.
