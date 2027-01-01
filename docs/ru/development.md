# Разработка

Сборка `ticket` из исходников, кросс-компиляция под все поддерживаемые цели и проверки, которые обязаны пройти перед коммитом.

## Требования

- Go >= 1.26.
- Единственная внешняя зависимость — `golang.org/x/sys`, нужна для блокировки файлов на Windows.
- Сборка с `CGO_ENABLED=0` — на выходе статический бинарник с нулём runtime-зависимостей.

## Сборка из исходников

Версия бинаря — из git-тега (фолбэк `dev`). 🔴 Гейт сборки: дерево ДОЛЖНО быть чистым (`git status --porcelain` пуст) — НЕ собирать из грязного дерева. VER считать от ЯВНОГО SHA собираемого коммита, не от угаданного HEAD: `git describe` может назвать чужой коммит, и `ticket version` перестанет идентифицировать собранный код. Задайте переменные один раз перед сборкой:

```bash
SHA=$(git rev-parse HEAD)
VER=$(git describe --tags --always "$SHA" 2>/dev/null | sed 's/^v//'); VER=${VER:-dev}
```

Текущая платформа:

```bash
CGO_ENABLED=0 go build -ldflags "-X ticket/internal/cli.version=$VER" -o ~/bin/ticket ./cmd/ticket
```

Установка в `PATH` и подготовка проекта: [installation.md](installation.md).

### Кросс-компиляция

Везде `CGO_ENABLED=0`, формат `GOOS=... GOARCH=... go build -o dist/<имя> ./cmd/ticket`:

| Цель | Команда |
|------|---------|
| linux/amd64 | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-linux-amd64 ./cmd/ticket` |
| linux/arm64 | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-linux-arm64 ./cmd/ticket` |
| windows/amd64 | `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket.exe ./cmd/ticket` |
| windows/arm64 | `CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-windows-arm64.exe ./cmd/ticket` |
| darwin/amd64 | `CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-darwin-amd64 ./cmd/ticket` |
| darwin/arm64 | `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-darwin-arm64 ./cmd/ticket` |

> ⚠️ На ФС без поддержки hardlinks (FAT/exFAT, частый случай на съёмных носителях под Windows) команды `set` и `archive` падают с ошибкой `link`. Это fail-safe: данные не теряются. Держите `tickets/` на NTFS или POSIX-ФС с поддержкой hardlinks.

## Гигиена

Обязательно чисто перед коммитом и зелёно перед отметкой done:

```bash
gofmt -l . && go vet ./...      # обязательно чисто перед коммитом
go test ./...                   # обязательно зелёное перед отметкой done
go install github.com/securego/gosec/v2/cmd/gosec@v2.30.0   # установка gosec (версия как в CI)
"$(go env GOPATH)/bin/gosec" -exclude-rules='internal/store/tmpfile\.go$:G304,G302;internal/store/store_lock\.go$:G304,G302;internal/store/safeopen_open_unix\.go$:G304;internal/store/probe\.go$:G304;internal/lock/lock\.go$:G304;internal/store/archive\.go$:G301;internal/cli/cmd_init\.go$:G301;internal/store/safeopen\.go$:G104;internal/cli/log\.go$:G304;internal/releasecheck/cache\.go$:G304' ./...   # обязательно: Issues: 0; исключения как в .github/workflows/ci.yml (job Lint)
go install honnef.co/go/tools/cmd/staticcheck@v0.8.1   # установка staticcheck (версия как в CI)
"$(go env GOPATH)/bin/staticcheck" ./...   # обязательно чисто, без исключений — как CI job Lint; вызов по абсолютному пути (причина та же, что у gosec)
```

## Code gates

`scripts/code-gates` — локальная копия гейта качества code-gates в репозитории и единственный источник истины для него (перенесена из `~/.local/bin/code-gates` 2026-12-24 по решению владельца); установленный `~/.local/bin/code-gates` не используется и не правится. Запуск: `python3 scripts/code-gates [--diff] [--base REF] [--no-tests] [--mutation]`; `--diff` проверяет статические гейты только по изменённым файлам, `--diff --base REF` добавляет файлы, изменённые между merge-base(`REF`, `HEAD`) и `HEAD`; `--base` без `--diff` отклоняется. Пороги: файл 400 строк (warn 300), функция 80 строк / CCN 25 (warn 50/15), комментарии только `WHY:` или `TODO` со ссылкой на тикет, CRAP ≤ 30, секреты — gitleaks; гейт `CRAP[go]` считается по `go test -coverprofile` и lizard. Правки инструмента идут обычным PR.

Гейт комментариев в этом репозитории отключён (`COMMENTS_GATE = False`, T-0006): правило «комментарий только WHY:/TODO» относится к новому коду профиля dev, а не к Go-конвенции документации; включение — одна константа.

Теперь `scripts/code-gates` — тонкий launcher (без расширения, поэтому вне `CODE_EXT` самого гейта) над пакетом `scripts/code_gates/`, разбитым по ответственности: `core.py` (константы, `Row`, запуск процессов и обход файлов), `gates.py` (размер, функции, комментарии, секреты, границы), `tools.py` (линтеры и тесты по стекам), `crap.py` (гейты CRAP), `mutation.py` (мутационные гейты и парсеры раннеров), `cli.py` (разбор аргументов, порядок гейтов, отчёт). CLI, коды возврата и вывод не изменились; `.py`-модули — обычный код под порогами самого гейта (каждый модуль ≤ 400 строк, функции ≤ 80 строк / CCN ≤ 25) (T-0038).

Пакет покрыт unit-тестами в `scripts/tests/`: `test_code_gates.py` и `test_code_gates_units.py` — CLI и отчёт, `*_units.py` — чистые функции, `*_calls_units.py` — точные аргументы внешних команд, тексты строк отчёта и границы порогов; `scripts/tests/gate_loader.py` грузит пакет через `importlib`, не трогая `sys.path`. Покрытие — 100 % операторов (825 из 825), CRAP всех функций ниже порога 30 (при полном покрытии CRAP равен CCN, максимум в пакете — 12). Unit-тесты проверяют чистые функции напрямую, а гейты, вызывающие инструменты, — с подменёнными границами процессов, поэтому непокрытых операторов нет; непроверенным остаётся только реальное поведение самих внешних инструментов (`lizard`, `gitleaks`, `lint-imports`, `radon`, `coverage`, `go test -coverprofile`, `cargo llvm-cov`, `lcov`, `cmake`, `ctest`, `clang-tidy`, `cargo clippy`, `gofmt`, `ruff`, `shellcheck`, `eslint`, `pytest`, `npm test`, `cargo-mutants`, `gremlins`, `mutmut`, `mull-runner`) — для этого нужны сами инструменты, компиляторы и сеть, и проверяется это запуском самого гейта и в CI (T-0038).

### Мутационное тестирование (mutmut)

Конфигурация `mutmut` для `scripts/code_gates` лежит в `setup.cfg` (`[mutmut]`: `source_paths = scripts/code_gates`, `also_copy` для `scripts/tests` и `scripts/code-gates`, выбор тестов `scripts/tests`); артефакты пишутся в `mutants/`, который в `.gitignore`. Запуск — из корня репозитория, mutmut 3.10.0 (`pipx install mutmut`):

```bash
~/.local/bin/mutmut run        # полный прогон по пакету
~/.local/bin/mutmut results    # всё, что не убито
```

Последний полный прогон с нуля (без кэшированных статусов): 3425 мутантов примерно за 3 минуты — 3391 убито, 34 выжило, 0 таймаутов, 0 без тестов; в прогоне ревью r2 по тому же пакету до этих тестов было 1708 выживших и 47 мутантов без тестов. В CI мутационный гейт по Python НЕ запускается — это ручной прогон перед крупными правками пакета, а Go-код покрывает дифф-скоупный `scripts/mutation-gate.sh` в джобе `Mutation`; перепроверка только выживших имён (`mutmut run <имена…>`) занимает около минуты.

Все 34 выживших — эквивалентные мутанты: чтобы убить такого, пришлось бы менять поведение, а не добавлять тест:

| Модуль | Мутанты | Почему выживают |
|--------|---------|-----------------|
| `cli.py` | `collect_rows` 4 | начальное `failure = ""` никогда не читается: в ветке `--diff` оно переприсваивается, а вне её единственное чтение закрыто условием `args.diff` |
| `gates.py` | `allowed_secret_digest` 4, 6, 10 | мутированное значение по умолчанию в `item.get("File", …)` всё равно даёт `False` — ранний выход либо `OSError` на несуществующем пути |
| `gates.py` | `allowed_secret_digest` 38 | `"UTF-8"` — тот же кодек, что `"utf-8"` |
| `gates.py` | `code_leaks` 10, 17, 19, 23 | мутированные значения по умолчанию стоят во втором условии, которое первое уже отфильтровало; `Path("XXXX").suffix == ""` фильтр не меняет |
| `gates.py` | `comment_body_line` 25, 26, 31, 32 | обе ветви тернарника эквивалентны: после `lstrip("/*")` первый символ не `*`, а `lstrip(None)` срезает то же, что и `.strip()` |
| `gates.py` | `comment_violations` 3, 5, 28 | `None` вместо `False` ложен во всех использованиях |
| `crap.py` | `go_crap_bad` 15, 17; `lcov_crap_bad` 15, 17; `python_crap_bad` 21, 23, 25, 27 | мутированные значения по умолчанию в `.get` недостижимы: непустой `key` приходит из `pick` по тому же отображению, поэтому он там всегда есть (`python_crap_bad` 25, 27 мутируют дефолт внешнего `report.get("files", …)`, который вычисляется только когда `key` уже найден в этом отображении) |
| `crap.py` | `go_crap_bad` 13; `lcov_crap_bad` 13; `python_crap_bad` 19 | guard `if key else` снят, но `key` равен `None` ровно тогда, когда `pick` не нашёл совпадения, а `.get(None, …)` возвращает тот же дефолт, что и ветка `else`, — пустой список/словарь блоков, после чего функция пропускает запись через `continue` |
| `crap.py` | `parse_lcov` 2 | `current = ""` ложно так же, как `None` |
| `crap.py` | `python_crap_bad` 53 | `lineno` по умолчанию 1 вместо 0: нумерация строк покрытия начинается с 1, поэтому диапазоны `0..end` и `1..end` совпадают |
| `crap.py` | `python_crap_bad` 81 | `complexity` по умолчанию 2 вместо 1: `crap(1, 0) = 2` и `crap(2, 0) = 6`, оба ниже `CRAP_LIMIT` 30 |
| `tools.py` | `cpp_status` 9, 10, 11, 12 | мутированные ключи `configure-failed` и `build-failed` проваливаются в `.get(status, FAIL)` — тот же `FAIL` |

## Детектор гонок

`go test -race ./...` прогоняет весь набор тестов под детектором гонок Go. Нужен cgo (`CGO_ENABLED=1` и C-компилятор), прогон в несколько раз медленнее обычного `go test ./...`:

```bash
go test -race ./...
```

В CI это отдельная джоба `Race` (`.github/workflows/ci.yml`, `ubuntu-latest`, кэш сборки отключён) — инструментированный прогон не замедляет три ноги сборки. Если в логе шага есть отчёт `WARNING: DATA RACE`, это настоящая гонка данных: воспроизведите её локально командой выше и правьте код — перезапуск джобы лишь повторит ту же гонку. Красная джоба `Race` без такого отчёта — обычное падение теста, таймаут или сбой инфраструктуры: разбирайте её по `docs/ci-triage.md`.

## Фаззинг парсеров

У каждого из перечисленных ниже парсеров есть фазз-цель; новый или изменённый парсер получает цель в том же изменении: `FuzzParseFilename`, `FuzzParseSectionName` и `FuzzParseHeader` в `internal/domain`, `FuzzParseVersion` в `internal/releasecheck`.

Обычный `go test ./...` прогоняет только seed-корпус и всё, что лежит в `testdata/fuzz/<FuzzName>/` — это миллисекунды, новые входы он НЕ ищет. Поиск — отдельный ограниченный по времени прогон:

```bash
go test -run=^$ -fuzz=FuzzParseHeader -fuzztime=60s ./internal/domain
go test -run=^$ -fuzz=FuzzParseVersion -fuzztime=60s ./internal/releasecheck
```

`-run=^$` отключает обычные тесты, `-fuzz` выбирает ровно одну цель в пакете, `-fuzztime` ограничивает прогон. Паника или нарушение инварианта — находка в прод-коде: Go сам записывает минимальный вход в `testdata/fuzz/<FuzzName>/`. Закоммитьте этот файл как регрессионный корпус и заведите тикет с входом и нарушенным инвариантом: запись держит набор тестов красным, пока парсер не исправлен, а инвариант ослаблять нельзя.

## Мутационный гейт

`./scripts/mutation-gate.sh --base <rev>` — дифф-скоупный мутационный гейт: от merge-base(`<rev>`, `HEAD`) до `HEAD` он находит изменённые прод-файлы Go со статусом AMCR (added, modified, copied, renamed; `*_test.go` исключены) и запускает gremlins `unleash --diff <merge-base>` по каталогам изменённых пакетов. Запуск — из корня репозитория на чистом дереве под локом `.cache/mutation.lock` (общим с `scripts/mutation.sh`); бинарь `gremlins` ищется в `$GOBIN` или `./.cache/gobin` (никогда в `PATH`), а его версия из build info сверяется с `GREMLINS_VERSION` до начала мутаций. На каждом выходе внесённые мутации откатываются.

Коды выхода:

- `0` — PASS (мутанты сгенерированы и все убиты) или явная строка `SKIP`, если в диффе нет прод-изменений Go (SKIP означает, что ничего не проверялось).
- `1` — FAIL: выжившие (`LIVED`) мутанты; скрипт печатает их в виде `file:line  mutator  LIVED`.
- `2` — неверные аргументы: отсутствующий, повторный или неразрешимый `--base`, неизвестные или лишние аргументы.
- `3` — NO-MUTANTS: прод-файлы Go изменены, но gremlins сгенерировал 0 мутантов. Это НЕ pass: gremlins v0.10.1 не мутирует конструкции вроде булевых присваиваний и унарного `!`, поэтому чистый дифф может дать ноль мутантов, а одни зелёные тесты это скроют.
- `4` — ошибка окружения или gremlins: запуск не из корня репо, грязное дерево, занятый лок, нет бинаря или не та версия, упавший прогон или отсутствующий отчёт.

В CI джоба `Mutation` (`.github/workflows/ci.yml`) запускается только на `pull_request` (`if: github.event_name == 'pull_request'`, на push, тегах и dispatch пропускается) и передаёт `github.event.pull_request.base.sha` через переменную окружения `BASE_SHA` как `--base "$BASE_SHA"`. Она делает checkout с `fetch-depth: 0` (merge-base нужна полная история), ставит gremlins по `GREMLINS_VERSION` из `scripts/mutation-gate.sh` в `.cache/gobin` (в `.gitignore`, поэтому дерево остаётся чистым) и использует Go `1.27.x` с отключённым кэшем сборки.

И `scripts/mutation-gate.sh`, и `scripts/mutation.sh` пинят gremlins на `v0.10.1`. Почему v0.10.1: у gremlins v0.6.0 `--diff` пути файлов в диффе repo-relative (`internal/paths/x.go`), а позиции токенов матчатся package-relative (`x.go`), поэтому мутанты в подпакетах молча пропускаются; в v0.10.1 матчинг исправлен. Самому gremlins v0.10.1 для сборки и запуска нужен Go >= 1.27, тогда как в `go.mod` пока Go 1.26 — собирайте gremlins тулчейном Go 1.27. Про обычный раннер без диффа и поля отчёта см. [mutation-testing.md](mutation-testing.md).

## CRAP-джоба (advisory)

`scripts/crap.sh` ранжирует прод-функции Go по CRAP = CC^2 * (1 - cov/100)^3 + CC: сложность из gocyclo v0.6.0, покрытие из `go test ./... -coverprofile`; в репозиторий скрипт ничего не пишет. Без `--threshold` он печатает отчёт и выходит с кодом 0. С `--threshold N` (целое >= 0; любое другое значение — код 2) он печатает блок `threshold: CRAP > N — M function(s) exceed` и выходит с кодом 1, как только хотя бы одна измеренная функция строго выше N, иначе — `threshold: CRAP > N — none exceed` и код 0.

В CI джоба `CRAP (advisory)` (`.github/workflows/ci.yml`) запускается только на `pull_request` (`if: github.event_name == 'pull_request'`) и выполняет `./scripts/crap.sh -n 800 --threshold 30` — полный ранкинг с порогом `> 30`. Джоба advisory: она не в required-checks, поэтому красный статус не блокирует merge, а `main` не гейтится (T-0036). Красную джобу разбирайте как обычную находку: покройте функцию тестами, упростите её или заведите тикет — порог в workflow ради зелёного чека не снижайте.

## Бенчмарки

Бенчмарки стора делятся на два уровня:

- `BenchmarkList` (`internal/store/benchmark_test.go`, n=100) — быстрый smoke-бенчмарк, запускается обычным `go test -bench . ./internal/store`.
- Тяжёлые бенчмарки на 10 000 тикетов в `internal/store/benchmark_10k_test.go` покрывают `List`, `scan`, поиск одного тикета (`FindShowAcross`, `FindExactShowAcross`, `Find`), `Search` (совпадение в main, все локации — 7 000 main + 2 500 archive + 500 deleted — и промах), `Duplicates` и параллельных читателей. Каждая фикстура создаётся примерно за 0,45 с (плюс удаление), а в CI они не запускаются, потому что `go test ./...` пропускает бенчмарки.

Запуск набора 10k:

```bash
export GOTOOLCHAIN=go1.26.11
go test -run '^$' -bench '10k' -benchmem ./internal/store
```

Для `BenchmarkSearch10k` передавайте `-benchtime=5s` или `-benchtime=10x`: один вызов `Search` занимает ~1,1 с, поэтому при дефолтном `-benchtime=1s` получается `N=1` с разбросом до ~12% между прогонами. `-benchtime=1x` — только smoke-проверка того, что фикстуры собираются и парсятся (10 000 тикетов, 0 warnings): его `ns/op` — один холодный сэмпл, а в wall-clock доминирует setup, поэтому цифры оттуда цитировать нельзя.

Рядом с любыми числами фиксируйте окружение: `go version`, модель CPU (печатается в строке `cpu:`), `GOMAXPROCS` (или `-cpu`) и файловую систему `$TMPDIR`, где `b.TempDir()` создаёт стор. На этом хосте tmpfs (`TMPDIR=/tmp`) быстрее btrfs в `$TMPDIR` (`List` примерно на 17% быстрее, setup фикстуры — в ~3 раза). Все числа сняты на тёплом page cache; холодный кэш не измеряется.

Для сравнения до/после запускайте минимум с `-count=5` в файлы и сравнивайте через `benchstat` (`go install golang.org/x/perf/cmd/benchstat@latest`), глядя одновременно на `ns/op`, `B/op` и `allocs/op` (`B/op` и `allocs/op` намного стабильнее `ns/op` на общей VM):

```bash
go test -run '^$' -bench '10k' -benchmem -count=5 ./internal/store > before.txt
go test -run '^$' -bench '10k' -benchmem -count=5 ./internal/store > after.txt
benchstat before.txt after.txt
```

Справочные числа этого хоста (2026-12-23, AMD Ryzen Embedded V1605B, 6 vCPU, go1.26.11, btrfs в `$TMPDIR`, тёплый page cache — справочно, не SLO): `List` 10k ≈ 298 мс/оп, 65,2 МБ/оп, 420k allocs/оп; `scan` ≈ 12,8 мс/оп; `FindShowAcross` ≈ 13 мс/оп; `Search` (main, 10k попаданий) ≈ 1,1 с/оп и ~265 МБ/оп; `Duplicates` ≈ 17 мс/оп; параллельный `List` ≈ 94 мс/оп.

## Worktree'ы агентов

Worktree'ы агентов живут вне `$TMPDIR` и вне дерева репозитория; на дев-машине принято `/nob/dmitry/.wt/<ticket>` (id тикета в нижнем регистре, например `/nob/dmitry/.wt/t0200`), создаётся из корня репозитория:

```bash
git worktree add /nob/dmitry/.wt/<ticket> -b <branch> origin/main
```

Причина — pi-lens 4.5.0: функция `computeProbeHomeDir()` из этого пакета создаёт каталог `.pi-lens-probe-home/` с логами проб прямо в worktree — в текущий каталог, если тот внутри `os.tmpdir()`, или в корень `.claude/worktrees/<x>/` для такой раскладки — поэтому worktree, созданный в `/tmp`, собирает мусор (936K на worktree, по сообщению в тикете), который засоряет `git status` и может быть захвачен в коммит через `git add -A`.

Эшелонированная защита: в `.gitignore` добавлен шаблон `**/.pi-lens-probe-home/` (в этом же PR), поэтому мусор не попадает в `git status` и не может быть добавлен в индекс при любой раскладке worktree'ов.

## Markdown lint

Документация проверяется линтером [markdownlint-cli2](https://github.com/DavidAnson/markdownlint-cli2); конфигурация — в `.markdownlint-cli2.jsonc`.

Что проверяется: структура и гигиена Markdown — пустые строки вокруг заголовков (MD022) и блоков кода (MD031), списки в окружении пустых строк (MD032), отсутствие inline-HTML там, где есть Markdown-конструкция (MD033), отсутствие «голых» URL (MD034), языковой тег у каждого fenced-блока (MD040).

Отключённые правила и почему:

- **MD013** (длина строки) — проза в `docs/` пишется длинными строками (сотни символов); перенос означал бы массовый рефлоу всех документов и выходит за рамки этой задачи.
- **MD060** (стиль колонок таблицы) — нарушения в нескольких таблицах, где смешаны компактный и выровненный стили колонок; приведение таблиц к единому виду — отдельная задача.

Скоуп: `tickets/**` полностью исключён конфигом — файлы тикетов локальные и не трекаются, поэтому ни CI, ни локальные прогоны их не линтуют. Также исключены: `docs_api/**`, `AGENTS.md`, `AGENTS_ARCHITECTURE.md`, `DEPLOY.md`, `node_modules/**`, `dist/**`, `internal/cli/testdata/golden-*.md` — побайтовые golden-фикстуры генератора исключены из lint-скоупа, их формат проверяет golden-тест.

Локальный запуск — используйте ту же версию markdownlint-cli2, что зафиксирована в `.github/workflows/ci.yml`:

```bash
npx --yes markdownlint-cli2@0.23.3 --no-globs $(git ls-files '*.md')
```

CI запускает `npx --yes markdownlint-cli2@0.23.3 "**/*.md"`, но в CI-чекауте нет нетрекаемого каталога `tickets/`, поэтому glob сводится ровно к трекаемым файлам — команда с `--no-globs` выше и есть CI-эквивалентный гейт.

Обычный запуск `markdownlint-cli2` (без `--no-globs`) использует globs конфига минус те же ignores — с исключённым `tickets/**` он больше не линтует файлы тикетов; команда с `--no-globs` выше проверяет только трекаемое содержимое репозитория.

## Windows smoke

Кросс-компилируйте `dist/ticket.exe` (windows/amd64, таблица выше) и прогоните `scripts/smoke-windows.ps1` на Windows-хосте (вручную по SSH):

```powershell
powershell -ExecutionPolicy Bypass -File scripts\smoke-windows.ps1
```

Скрипт работает целиком внутри временной песочницы — репозиторий и данные пользователя не затрагиваются. Код выхода 0 — все шаги прошли, 1 — хотя бы один упал. Семь шагов:

1. `new` — создаёт тикет и печатает путь к файлу;
2. `list` — показывает тикет;
3. `show` — печатает тело тикета;
4. `set` — переименовывает файл, обновляет строку статуса и журнал;
5. глобальный флаг `-C` / `--tickets-dir` из чужой рабочей директории;
6. override через переменную окружения `TICKETS_DIR`;
7. параллельный `new` ×5 — пять уникальных последовательных номеров через OS-лок.

## Бинарь `ticket-migrate` и подписи миграций

`ticket-migrate` — второй бинарь репозитория: он применяет встроенные миграции БД к существующей базе (см. [configuration.md](configuration.md)). Собирается и тестируется так же, как `ticket`:

```bash
go build ./cmd/ticket-migrate
go test ./cmd/ticket-migrate
```

У каждой миграции `internal/db/migrations/NNNN_name.sql` есть отсоединённая подпись `internal/db/migrations_sig/NNNN_name.sql.asc`, и оба бинаря отказываются применять миграции (`ticket db init`, `ticket-migrate`), если подпись отсутствует или не проверяется одним из встроенных доверенных ключей в `internal/db/trusted_keys/`; read-only команды `db ping` / `db status` и `--help` / `--version` подписи не проверяют. Нумерация должна оставаться без пропусков, а подпись без своей миграции роняет гейт. Гейт всего этого в CI — `go test ./internal/db -run TestEmbeddedMigrationsSigned`; он читает только встроенные файлы и стенда не требует.

Подписание новой миграции: отсоединённая подпись кладётся в `internal/db/migrations_sig/` под тем же именем файла плюс `.asc`, и проверяется до коммита:

```bash
gpg --detach-sign --armor --output internal/db/migrations_sig/NNNN_name.sql.asc internal/db/migrations/NNNN_name.sql
gpg --verify internal/db/migrations_sig/NNNN_name.sql.asc internal/db/migrations/NNNN_name.sql
```

Ключ подписи должен быть одним из встроенных доверенных ключей; приватные ключи и парольные фразы живут вне репозитория и никогда не коммитятся и не пишутся в документацию. `.gitattributes` пинит `*.sql` и `*.asc` в `text eol=lf`, поэтому подпись всегда делается поверх тех LF-байтов, которые встраивают бинари.

## Окружение PostgreSQL для разработки (MVP-02)

Режим D (база данных, часть 1) разрабатывается против локального стенда PostgreSQL 18 в `~/podman/pg_tickets/`. Это стенд разработки: никогда не направляйте `ticket db …` или тесты БД на боевые данные.

В каталоге лежат:

- `compose.yaml` — описание стенда: образ `docker.io/library/postgres:18`, проброс порта `127.0.0.1:55432:5432`, `PGDATA=/var/lib/postgresql/data/pgdata`, метод аутентификации `trust`;
- `up.sh` — создаёт или запускает контейнер `pg_tickets` и ждёт `pg_isready`;
- `down.sh` — останавливает и удаляет контейнер, данные сохраняются;
- `psql.sh` — `psql` внутри контейнера от `ticket_owner` к базе `tickets`;
- `reset.sh --yes` — удаляет контейнер и `data/`, затем запускает `up.sh`;
- `README.md` — собственные заметки стенда;
- `data/` — кластер на bind-mount (`data/pgdata`).

Аутентификация только для разработки: `trust` на loopback, поэтому любой локальный процесс подключается суперпользователем `ticket_owner` без пароля, а порт опубликован только на `127.0.0.1`. `reset.sh` отказывается удалять `data/` без маркера `data/.ticket-dev-env`, который пишет `up.sh`.

Используются две роли: `ticket_owner` владеет базами и нужен для миграций; `ticket_app` — прикладная роль, создаваемая миграцией `0003_rls.sql` (LOGIN, NOSUPERUSER, NOBYPASSRLS, `row_security = on`), и роль default DSN. Обе есть на стенде:

```bash
podman exec pg_tickets psql -U ticket_owner -d postgres -Atc "select rolname from pg_roles where rolname in ('ticket_owner','ticket_app')"
```

Тестам БД нужны стенд и две переменные окружения; без них каждый тест БД скипается:

```bash
export GOTOOLCHAIN=go1.26.11
export TICKETS_TEST_DB_ALLOW=1
export TICKETS_TEST_DB_DSN='postgres://ticket_owner@127.0.0.1:55432/tickets?sslmode=disable'
go test -p 1 ./internal/db/... ./internal/cli/...
```

- `TICKETS_TEST_DB_DSN` должен указывать на `127.0.0.1:55432` (`internal/db`) или loopback-хост (`internal/cli`) и нести пользователя-владельца. Тесты сами создают и удаляют базы `tickets_test_<pid>_<n>` через административную базу `postgres`; база, названная в DSN, не изменяется.
- `-p 1` обязателен: миграция `0003_rls.sql` меняет кластерную роль `ticket_app`, и два пакета, мигрирующих одновременно, падают с `ERROR: tuple concurrently updated (SQLSTATE XX000)`.
- Поднимите стенд до прогона и не запускайте `up.sh` или `reset.sh` во время работы тестов.

Конфигурация самого режима D: [configuration.md](configuration.md).
