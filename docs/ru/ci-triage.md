# CI-триаж

Эта процедура разделяет два совершенно разных случая за красным прогоном GitHub Actions: capacity-отмену (платформа забрала job до его запуска) и настоящее падение теста. Различие определяется по данным job на уровне attempt, а не по статусу прогона, потому что прогон с capacity-отменёнными job сам сообщает `conclusion: failure`. Далее процедура говорит, что делать: перезапустить упавшие job или чинить код.

## Признаки capacity-отмены

Job отменён платформой, а не тестовым набором, когда присутствуют все три job-level признака:

- `conclusion` равен `cancelled`;
- `runner_name` пуст — раннер не назначался вообще;
- `len(steps)` равен `0` — job не начал ни одного шага.

Время в очереди (около 902 с по натурному замеру T-0196) — только справочный ориентир, а не обязательный признак: в фикстурных данных T-0196 у infrastructure-cancel `queue = 0`.

Поскольку сам прогон заканчивается с `conclusion: failure`, фильтр по `runs?status=cancelled` бесполезен — прогон изначально не сообщает `cancelled`.

## Отличие от падения теста

Настоящее падение теста отличается по всем осям:

- `conclusion` равен `failure`;
- `runner_name` непуст — раннер был назначен, job стартовал;
- шаги присутствуют, а в логе упавшего шага видно упавшую проверку или упавшую сборку.

Действие здесь — чинить код. Перезапускать job не нужно: то же самое падение повторится.

## Исторические fail-fast-каскады

15 отменённых job исторического окна распадаются на две группы: 6 capacity-отмен (раннер не назначался) и 9 fail-fast-соседей (job отменялись из-за падения соседнего job той же матрицы, пока действовал `fail-fast: true`, до PR #30).

После `fail-fast: false` (ci.yml, PR #30) отмены соседей исчезли. С тех пор отменённый job подозревается на capacity только при наличии job-level признаков (пустой `runner_name` и ноль шагов).

## Что делать

Перезапускать только упавшие job затронутого прогона:

```bash
gh run rerun <run-id> --failed
```

Штатный путь — ci-retry.yml stage 2, и он уже включён: stage 1 (dry-run, только отчёт, `DRY_RUN_DEFAULT="true"`) завершён и принят (T-0205), а stage 2 (live) пришёл в PR #47 (merge-коммит 7d99c84 от 2026-11-21) с `DRY_RUN_DEFAULT="false"` (`.github/workflows/ci-retry.yml:38`). На автоматическом событии `workflow_run` по завершении CI `DRY_RUN` = `DRY_RUN_DEFAULT` = "false", поэтому capacity-отменённые job реально перезапускаются (`gh run rerun --job`, условие строго `[ "$DRY_RUN" = "false" ]`, ci-retry.yml:235). Ручной запуск (`workflow_dispatch`) по умолчанию — dry-run отчёт (input `dry_run`, `default: true`, ci-retry.yml:25-28) без мутаций; live rerun только при явном `dry_run=false` (ci-retry.yml:87). Реальные падения НИКОГДА не перезапускаются: если в attempt есть job с conclusion `failure`/`timed_out` — attempt пропускается целиком (ci-retry.yml:148-158), а кандидатом capacity-отмены считается только job с `conclusion=cancelled`, пустым `runner_name`, нулём steps и ожиданием в очереди ≥ 870 с (ci-retry.yml:165-172). Обрабатывается только workflow «CI» (`.github/workflows/ci.yml`), иначе — skip (ci-retry.yml:111-113); при `attempt >= 3` (`MAX_RUN_ATTEMPTS`) — эскалация с ошибкой и exit 1, даже в dry-run, но только пока есть кандидаты (`candidates > 0`) (ci-retry.yml:199-219); attempt без кандидатов рапортует `nothing to retry` и выходит с кодом 0 при любом номере attempt, включая cap (ci-retry.yml:191-198, T-0037).

## Еженедельная процедура

Раз в неделю запускаем скрипт метрик:

```bash
bash scripts/ci-metrics.sh --days 30 --cache ~/.cache/ticket-ci-metrics
```

Вывод состоит из следующих блоков:

- перцентили очереди `p50`/`p95`/`max` по каждой операционной системе за последние 30 дней;
- отдельный блок macOS за последние 14 дней (`p95` и число job) — очередь macOS самая медленная, и с ней связан порог тревоги;
- сводка отменённых job: infrastructure-отмены (`runner_name` пуст, ноль шагов) против прочих отмен;
- доля перезапусков: PR-прогоны с rerun в процентах от всех PR-прогонов окна;
- вердикт: `OK`, `ALARM`, `INCOMPLETE`, `NO_DATA` или `ERROR`, у каждого свой маркер.

`INCOMPLETE` означает неполные данные (пагинация, см. T-0204), `NO_DATA` — в окне не было ни одного job.

Коды возврата: `0` — только `OK`; `1` — `ALARM`, `INCOMPLETE`, `NO_DATA` или `ERROR`; `2` — некорректные аргументы.

При `ALARM`: открыть тикет и рассмотреть rerun-политику и self-hosted runner.

Механика данных: данные job берутся только по attempt, через `/actions/runs/<id>/attempts/<n>/jobs`; время в очереди — `started_at − created_at`, job с `started_at < created_at` (переиспользованные) исключаются; сырой кэш лежит вне репозитория.

## Пороги тревоги

Пороги — решение советника по тикету T-0203, дословно:

> ≥3 infrastructure-cancel ИЛИ >10 % PR-прогонов с rerun за 30 дней ИЛИ p95 macOS > 15 мин при ≥30 job за 14 дней

Скрипт хранит их как именованные константы: CANCEL_MIN=3, RERUN_PCT=10, MACOS_P95_MAX_SEC=900, MACOS_MIN_JOBS=30, MACOS_DAYS=14. Каждую константу можно переопределить флагом.

## Планирование и честность про cron

Метрики CI идут по расписанию: `.github/workflows/ci-metrics.yml` запускается каждый понедельник в 03:00 UTC (cron `0 3 * * 1`) и вызывает тот же скрипт с `--days 30`; отчёт попадает в job summary прогона. Канал уведомления — штатный канал GitHub для упавшего прогона (письмо о красном прогоне; доставка этого письма зависит от настроек уведомлений владельца репозитория — Settings → Notifications); интеграций Telegram/Gotify/webhook и `issues: write` нет, webhook-секрета не существует. ALARM не заворачивается в успех: скрипт возвращает 1, прогон красный намеренно (T-0209; принятый риск — запись (d) реестра). Дефолтные права workflow в репозитории — read-only (T-0211), поэтому workflow объявляет `contents: read` и `actions: read` явно. Событие schedule срабатывает только с default-ветки, может задерживаться в начале часа, а scheduled-прогоны отключаются после 60 дней без активности в репозитории. Первый scheduled-прогон ожидается красным: infrastructure-cancel выше порога (константы T-0203 не меняются). Ручной запуск остаётся и выполняется по этой процедуре:

```bash
bash scripts/ci-metrics.sh --days 30 --cache ~/.cache/ticket-ci-metrics
```

## Оговорка про stage 2

ci-retry stage 2 уже включён (PR #47), поэтому метрика `rerun%` уже считает и автоматические rerun'ы, а не только ручные. Скрипт печатает эту оговорку в своём выводе.

## Security audit: обновление zizmor и пересмотр baseline

Джоба `security` в `.github/workflows/ci.yml` аудирует все три workflow
закреплённым zizmor. Красный прогон Security audit означает НОВЫЙ finding
(всё из задокументированного baseline игнорируется и остаётся зелёным).
Порядок триажа:

1. **Решение о версии.** Прочитать changelog/release notes upstream для
   новой версии zizmor. Бамп — отдельный осознанный commit, никогда не в
   связке с другими изменениями.
2. **Ассет.** Скачать release-ассет по точному URL и сверить `sha256sum` с
   полем `digest` из `gh api repos/zizmorcore/zizmor/releases/latest`
   (или со страницы релиза).
3. **Аттестация.** Убедиться, что релиз несёт Sigstore-аттестацию от
   workflow `release-binaries.yml`:
   `gh attestation verify <asset> --repo zizmorcore/zizmor`.
4. **Вендоринг (offline-путь, LOCK).** Обновить вендоренные файлы
   `.github/zizmor/bundle.json` и `.github/zizmor/trusted_root.jsonl`
   под локом wiki. Bundle выбирать ПО ПРЕДИКАТУ — запись с
   `SLSA provenance/v1` (например, `gh api
   repos/zizmorcore/zizmor/attestations/<digest>`), не по индексу массива;
   trusted root — через `gh attestation trusted-root`. Затем проверка
   OFFLINE с изоляцией креденшелов (пустой конфиг-каталог, токены сняты):
   `env -u GH_TOKEN -u GITHUB_TOKEN GH_CONFIG_DIR=<пустой>
   gh attestation verify <asset> --bundle .github/zizmor/bundle.json
   --custom-trusted-root .github/zizmor/trusted_root.jsonl
   --repo zizmorcore/zizmor
   --signer-workflow zizmorcore/zizmor/.github/workflows/release-binaries.yml
   --source-ref refs/tags/vX.Y.Z`.
   Ожидание: exit 0 для подлинного ассета, 1 для подпорченного, 1 для
   bundle от другого подписанта — проверить все три.
5. **ДО.** Прогнать аудит на всех трёх workflow с ТЕКУЩИМ конфигом и зафиксировать
   числа (`ZIZMOR_CONFIG=.github/zizmor.yml ./zizmor --persona auditor
   --offline .github/workflows/ci.yml .github/workflows/ci-retry.yml
   .github/workflows/ci-metrics.yml`, плюс
   прогон без конфига).
6. **Закрепка одним commit.** Обновить URL+SHA-256 ассета в `ci.yml`, хэши
   вендоренных файлов в `ci.yml`, ignore-записи (позиции ПЕРЕИЗМЕРИТЬ, не
   копировать) в `.github/zizmor.yml` и строку журнала аудита в
   `docs/security-accepted-risks.md` (+ RU-зеркало) — ОДНИМ commit.
7. **ПОСЛЕ.** Повторный прогон аудита: ожидается «No findings to report» со
   счётчиком ignored, равным размеру baseline, exit 0 и зелёная джоба
   Security audit в CI. Числа ДО/ПОСЛЕ — в отчёт.

Реестр принятых рисков (`docs/ru/security-accepted-risks.md`) определяет,
какие findings могут оставаться в baseline и когда следующий пересмотр
(любой бамп версии/digest, любая правка workflow, любой новый
privileged-контур CI либо 90 дней — что раньше).

## Заметка о локальном доме

Отслеживаемым каноническим домом этой процедуры является эта пара документов: `docs/ci-triage.md` (EN) и `docs/ru/ci-triage.md` (RU). Волна добавляет в локальный, игнорируемый git `AGENTS_ARCHITECTURE.md` (боевое дерево) раздел-указатель со ссылкой на `docs/ci-triage.md` — полный текст там не дублируется.
