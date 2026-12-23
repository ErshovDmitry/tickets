# Mutation-тестирование

## Установка

Пин версии объявлен в `GREMLINS_VERSION` каждого скрипта-раннера — `scripts/mutation.sh` и `scripts/mutation-gate.sh` — и оба сейчас пинят одну и ту же версию gremlins `v0.10.1` (синхронно, потому что `--diff` в v0.6.0 пропускал пути подпакетов). Константы `GREMLINS_VERSION` и `INSTALL_CMD` каждого скрипта — источник правды для этого скрипта, а команды установки ниже взяты из `./scripts/mutation.sh --help`:

```bash
./scripts/mutation.sh --help
```

Help печатает обе install-команды, собранные из `GREMLINS_VERSION` и `INSTALL_CMD`: для случая, когда `GOBIN` не задан **или пуст**, — установка в `./.cache/gobin`, а для случая, когда `GOBIN` задан **и непуст**, — установка в `$GOBIN`.

Ставить gremlins нужно в тот каталог, откуда скрипт его запускает; запускаются команды из корня репозитория (скрипт сам переходит туда и ищет бинарь относительно корня). `GOBIN` обязан быть абсолютным путём, иначе `go install` отказывается: `cannot install, GOBIN must be an absolute path`.

Если `GOBIN` не задан **или пуст** — скрипт читает `./.cache/gobin/gremlins`. Если `GOBIN` задан **и непуст** — скрипт читает `$GOBIN/gremlins`, поэтому ставить надо именно туда (в этом случае `GOBIN` тоже должен быть абсолютным). `PATH` и `$(go env GOPATH)/bin` не ищутся.

Почему gremlins: `go-mutesting` паникует в `go/types` на go1.26.10, `ooze` v0.2.0 — ложные killed (`go:embed`+symlink, T-0136).

## ⚠️ Предупреждение

Мутации идут В РАБОЧЕМ дереве. Грязное дерево и параллельный запуск запрещены: скрипт откажется (лок `./.cache/mutation.lock`).

## Запуск

```bash
./scripts/mutation.sh
```

Коды: 0 — успех, 1 — ошибка, 2 — неверные аргументы; INT/TERM — 130/143. Дефолты: скоуп `internal/lock`, `--workers 2`, `--timeout-coefficient 20`.

Для pull request есть также дифф-скоупный гейт `./scripts/mutation-gate.sh --base <rev>` (CI-джоба `Mutation`): он мутирует только пакеты с изменёнными прод-файлами Go и падает при выживших мутантах, неверных аргументах, ошибках окружения или когда для изменённого прод-кода не сгенерировалось ни одного мутанта (`NO-MUTANTS`, код 3 — не pass). Коды выхода и поведение в CI описаны в [development.md](development.md#мутационный-гейт).

## Сводка

После прогона печатается блок `== Mutation summary ==` (`scripts/mutation.sh:252-262`); все числа берутся из JSON-отчёта gremlins.

- `Total` = `Killed + Lived`. Это знаменатель Efficacy (`Killed / Total`), а не «все мутанты».
- `Not covered`, `Timed out` и `Not viable` печатаются отдельными строками и в `Total` НЕ входят.
- Сумма учтённых скриптом статусов: `Total + Not covered + Timed out + Not viable`. `SKIPPED` и `RUNNABLE`, которые gremlins тоже выдаёт, скрипт не считает.
- `Timed out` — не одно поле JSON: скрипт считает вхождения статусов `"TIMED OUT"` и `"RUN TIMED OUT"` в `files[].mutations[]` (gremlins v0.10 считает таймауты прогона отдельно от таймаутов мутантов; строки статусов объявлены в gremlins `internal/mutator/mutator.go`).
- Скриптовый `Total` ≠ `mutants_total` из JSON: `mutants_total` считает все сгенерированные мутанты (`internal/report/report.go`), включая статусы, которые сводка не печатает, — `ERRORED` (`mutants_errored`) и `FLAKY` (`mutants_flaky`), а также `SKIPPED`/`RUNNABLE`. Поэтому `mutants_total = Total + Timed out + Not covered + Not viable` верно, только пока `SKIPPED`, `RUNNABLE`, `ERRORED` и `FLAKY` равны нулю (`internal/report/internal/structure.go`).
