# Семейный банкинг на Go

SQLite хранит профили, счета и операции в файле. Балансы в базе выражены целым числом копеек. Списание, зачисление и запись в истории происходят в одной транзакции.

## Запуск

В PowerShell из корня проекта:

~~~powershell
cd backend
$env:FAMILY_ADMIN_PASSWORD = 'exam-local-demo'
go run .
~~~

В Bash из корня проекта:

~~~bash
cd backend
FAMILY_ADMIN_PASSWORD='exam-local-demo' go run .
~~~

Откройте [http://127.0.0.1:8080/admin](http://127.0.0.1:8080/admin) и войдите с логином **admin** и своим паролем из переменной окружения. Пароль в примере предназначен для локальной демонстрации.

## Модели и миграции

- [models.go](models.go) описывает детский профиль, карту, перевод и денежный запрос.
- [001_family.up.sql](migrations/001_family.up.sql) создаёт таблицы и задаёт начальный баланс родительской карты 2 000 BYN и Миши 30 BYN.
- [001_family.down.sql](migrations/001_family.down.sql) откатывает схему. Сервер автоматически применяет `up` при запуске, SQLite хранит номер версии в `PRAGMA user_version`.

Из папки `backend` можно отдельно проверить версию, применить миграцию и запустить тесты:

~~~powershell
go run . migrate status
go run . migrate up
go test ./...
~~~

Для проверки отката укажите отдельный файл через `FAMILY_DB_PATH`. Команда `go run . migrate down` удаляет таблицы и данные проекта из выбранной базы.

## Настройки

| Переменная | Значение |
| --- | --- |
| `FAMILY_DB_PATH` | `data/family.sqlite` по умолчанию |
| `FAMILY_ADDR` | `127.0.0.1:8080` по умолчанию |
| `FAMILY_ADMIN_USER` | `admin` по умолчанию |
| `FAMILY_ADMIN_PASSWORD` | Пароль админки. При пустом значении админка отвечает `503` |
| `FAMILY_CORS_ORIGIN` | Разрешённый адрес браузерного клиента, по умолчанию `http://localhost:5173` |
| `FAMILY_API_TOKEN` | Bearer-токен основного API. Обязателен для адреса вне loopback |
| `FAMILY_CHILD_TOKEN` и `FAMILY_PARENT_TOKEN` | Отдельные Bearer-токены создания и одобрения денежных запросов |

Для доступа извне используйте HTTPS перед сервером и задайте отдельный пароль и токены. При стандартном адресе локальный Vue-клиент может использовать основное API без токена. Демосайт GitHub Pages живёт отдельно от локального Go-сервера.

## HTTP API

| Метод и путь | Назначение |
| --- | --- |
| `GET /admin` | Админка с входом через HTTP Basic |
| `GET /api/family/state` | Балансы, карты и детские профили |
| `POST /api/family/child` | Создание профиля. Поля `name`, `age` |
| `POST /api/family/card` | Создание карты. Поле `design` |
| `POST /api/family/transfer` | Перевод. Поля `cardId`, `childId`, `amount` |
| `GET /api/family/transfers?childId=child-1` | До 100 последних переводов. Параметр `childId` необязателен |
| `POST /api/family/request` | Запрос с токеном ребёнка. Поля `childId`, `amount`, `reason` |
| `POST /api/family/request/approve` | Одобрение с токеном родителя. Поля `id`, `cardId`. Пустое тело выбирает последний ожидающий запрос |

Для совместимости перевод с телом `{"amount":10}` использует первую карту и профиль Миши. Для другого ребёнка передайте его `childId`. Некорректная сумма получает `400`, отсутствующая запись — `404`, недостаток средств — `422`, повторное одобрение по ID — `409`.

Пример из PowerShell:

~~~powershell
$base = 'http://127.0.0.1:8080/api/family'
$child = Invoke-RestMethod "$base/child" -Method Post -ContentType 'application/json' -Body (@{
  name = 'Катя'
  age = 12
} | ConvertTo-Json)
Invoke-RestMethod "$base/transfer" -Method Post -ContentType 'application/json' -Body (@{
  cardId = 1
  childId = $child.id
  amount = 10
} | ConvertTo-Json)
Invoke-RestMethod "$base/transfers?childId=$($child.id)"
~~~

На защите создайте ребёнка через админку, пополните его баланс, перезапустите сервер и найдите перевод в истории. Затем покажите миграцию и обработку успешного и ошибочного запроса в Postman или PowerShell.
