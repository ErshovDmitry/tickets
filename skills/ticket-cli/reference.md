---
name: ticket-cli-reference
version: "1.32"
created: 2026-09-04
modified: 2026-12-31
type: reference
tags: [ticket, cli, help, reference]
description: "Verbatim `ticket help` output (RU) — full command reference. The version line is the `ticket version <ver>` placeholder; the verified build is recorded in the `SKILL.md` File History and is always available from `ticket version`."
---

# ticket help (verbatim)

Re-synced with the embedded RU template `internal/cli/templates/usage.ru.txt` on 2026-12-24 (T-0020 added the `show` line about escaping control characters in text output; T-0018 documented the `normalize` exit code 1 when any file is skipped for incomplete metadata); before that, on 2026-12-23 (T-0001 added the `ticket search` block: full-text search across main, archive and deleted/, filters, `--limit` truncation and the 7-field `--json` DTO); before that, on 2026-12-01 (T-0256 added the `stores migrate [--yes]` block: a dry run by default, the bare `--yes` switch, the per-file plan rows, the all-or-nothing conflict abort and the `backups/legacy-tickets-<ts>` archive); before that, on 2026-11-25 (T-0240 final pass: the exit-code paragraph now names `comment`/`section` alongside `set`/`edit` as refusing a deleted ticket, matching the `deletedGuard` all four commands share); before that on 2026-11-25 (T-0240 review pass 2 split the `comment --json` refusal promise: unknown fields are listed with the expected format/example, only invalid JSON or trailing garbage carry a byte position); before that on 2026-11-25 (T-0240 added the `comment` and `section set` blocks: the payload source contract, strict `--json`/`--schema`, protected sections, the heading guard and the exit-code list; T-0241 added the `show` block's `--section`/`--json` lines: three modes, the section name contract and the JSON field list); before that on 2026-11-24 (T-0237 corrected the `set` comment rule: a resolved source is copied byte for byte and exactly one trailing LF or CRLF is stripped, while any remaining CR or LF — `x\n\n`, a lone trailing CR, an embedded break — is refused; the earlier "a CR or LF in it is refused" wording was wrong); before that on 2026-11-22 (T-0226 reworded the `TICKET_LOCK_TIMEOUT` line from the wall-clock wait to the holder-stall budget: no holder progress for the configured value fails the command, a working holder extends the wait up to 12×); previously on 2026-11-21 (T-0215 documented the `set` comment source rules in the `set` block: a single comment argument is a source (`-` — stdin, `@<file>` — file content, `@@имя` — file named "@имя"), two or more arguments are joined with a space and used literally, the content is copied byte for byte (its CR/LF-refusal sentence was corrected by T-0237), and the lone-marker trade-off is stated); the previous re-sync was on 2026-11-16 (T-0189 W3 added the `list` `deleted` mode and the `deleted/` notes to `show`/`set`/`edit`/`archive`/`recover`/`normalize`, T-0188 added the `list` `--type`/`--priority` filters to the syntax line and the list block, T-0187 added the `ticket edit` block to the command list); the template itself was re-synced on 2026-11-11 (T-0162 documented the conservative single-file no-op in the `recover` block and made the exit-1 line name a single file with ANOTHER name; T-0159 added the `recover` block and the `recover` mention in the exit-code line; T-0109 added the `-d` input rules and the Details format rule; T-0094 added the `TICKET_LOCK_TIMEOUT` paragraph, T-0095 removed the migration section); T-0173 added the `update-check` block and exit code 3 to the exit-code line; `TICKET_LANG` default is RU. The first line below is `ticket version <ver>` — a placeholder, not part of the template: the build injects the real version via `-ldflags -X ticket/internal/cli.version=<ver>` (`dev` when built without `-ldflags`). The verified build this snapshot was checked against is recorded in the File History of `SKILL.md` (in words, with the check date), and the actual version is always available from `ticket version` of the installed binary.

Maintenance: regenerate with `go run ./cmd/ticket help` after code changes, then replace the injected first line with the `ticket version <ver>` placeholder.

```text
ticket version <ver>
ticket — тикеты проекта (файлы T-NNNN-<status>.md в <проект>/tickets/).

  ticket init
      создать структуру тикетов: tickets/, tickets/archive/ и tickets/deleted/ (идемпотентно); учитывает -C/--tickets-dir и $TICKETS_DIR (по умолчанию: <текущий каталог>/tickets)
  ticket new "<кратко>" [-t BUG|OPS|TD|ENH] [-p low|normal|high] [-d "<подробности>"] [-w кто] [-P <проект>]
      создать тикет (статус open), печатает путь к файлу;
      -P переопределяет проект (по умолчанию = basename родителя tickets/);
      предупреждение в stderr если проект встречается впервые
      -d принимает детали: обычный текст — буквально, @<файл> — содержимое файла, @@имя — файл с именем "@имя", - — stdin;
      @ без пути — ошибка: тикет не создаётся, сообщение локализовано;
      содержимое переносится байт в байт, пустой файл или stdin — пустое значение Details: в тикете показывается блок-формат Details (то же, что при -d ""); ограничения на размер нет;
      формат Details — нумерованный список, по одному пункту на строку: N. <что> — <файл:строка>; <решение>
  ticket list [active|open|wip|done|closed|archive|deleted|all] [-P <проект>] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--json] [--all-projects | --stores <имя,имя>]
      список тикетов; по умолчанию active (= open + wip);
      archive — закрытые тикеты, унесённые в архив;
      deleted — мягко удалённые тикеты в tickets/deleted/; все прочие режимы (active/open/wip/done/closed/archive/all) их скрывают, all по-прежнему только основной каталог;
      -P фильтрует по проекту (точное совпадение, регистр важен);
      --type/--priority фильтруют по типу и приоритету (точное совпадение, регистр важен), соединяются со статусом и -P по И;
      неверное значение --type/--priority — ошибка (код 1)
      колонка проекта отображается когда проекты в выводе различаются;
      --json выводит массив JSON (6 полей: number, status, type, priority, title, created); пусто = [];
      --all-projects — объединённый список: общий стор general, затем все проекты реестра (порядок JSON);
      --stores a,b — только названные сторы в заданном порядке; пустые, повторные и неизвестные имена — ошибка (код 1) до вывода;
      флаги взаимоисключаемы и не повторяются; они ЗАМЕНЯЮТ -C/$TICKETS_DIR/восходящий поиск, а не добавляют текущий стор;
      в многосторовом режиме каждая строка несёт колонку STORE (разрешённое имя стора, не поле Project тикета); номера не сортируются глобально и не дедуплицируются;
      --json с --all-projects/--stores несовместим (код 1); недоступный стор — предупреждение в stderr и пропуск (код 0)
  ticket search <термин…> [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [-P <проект>] [--status open|wip|done|closed] [--where main|archive|deleted] [--limit N] [--json]
      полнотекстовый поиск в основном каталоге, archive и deleted/;
      совпадение — без учёта регистра начало Unicode-слова по заголовку, summary, details, user-comments, comments, журналу и секциям other; должны совпасть все термины (И);
      search сам обновляет кэш .ticket-index.gob; если индекса нет или он недоступен или повреждён — откат на прямой скан;
      ошибка записи индекса печатает предупреждение в stderr и не меняет код возврата; по нечитаемым источникам поиск не идёт;
      хит печатает номер, статус, where, тип, заголовок, совпавшие секции и первую совпавшую строку; порядок хитов main → archive → deleted, затем по номеру;
      --where ограничивает расположения (повторяемый; по умолчанию все три); --type/--priority/-P/--status фильтруют хиты по И;
      --limit N ограничивает вывод (по умолчанию 50, 0 = без лимита); при обрезке в stderr печатается «показано N из M совпадений»;
      нет совпадений — код 0 (JSON печатает []); ошибки использования — код 1; предупреждения разбора и дубликаты номеров идут в stderr;
      --json выводит массив JSON (7 полей: number, status, where, type, title, sections, snippet); пусто = []
  ticket index rebuild|status|dump|watch
      rebuild пересобирает .ticket-index.gob по всем тикетам, печатает «индекс пересобран: N тикетов»; ошибка записи — код 1, старый индекс остаётся;
      status не пишет: печатает состояние ok|недоступен|повреждён, число тикетов, время сборки, формат, только чтение, ожидающие изменения и нечитаемые источники; всегда код 0;
      dump [--json] не пишет; с --json печатает массив с number, status, where, type, title, sections, snippet; недоступный или повреждённый индекс печатает [] и предупреждение в stderr;
      watch обновляет индекс по событиям файлов, пересканирует каждые 60 секунд (переполнение очереди событий тоже даёт полное пересканирование), печатает строки событий в stderr;
      отказ подписки — код 1, Ctrl+C — код 0; лок стора не удерживается
  ticket show <номер|имя-файла> [--section <имя>] [--json] [--project <имя>]
      показать тикет (ищет и в архиве, и в deleted/); неоднозначный номер — код 2 со всеми конфликтующими путями
      --section печатает только тело секции без заголовка (пустая/отсутствующая секция — код 0, пустой stdout; неизвестное имя — код 1)
      --json выводит один JSON-документ: number, status, type, priority, project, title, summary, created, who, details, user_comments, comments, journal[], unknown, unknown_encoding, warnings[]; статус берётся из имени файла
      режимы взаимоисключаемы; диагностика — только stderr; лишние позиционные аргументы — предупреждение (код 0) в plain и ошибка (код 1) в --section/--json;
      --project <имя> выбирает стор (general или запись реестра) и работает из любой текущей директории; только раздельная форма "--project имя", форма "--project=имя" отклоняется;
      неизвестный или переехавший/удалённый проект, пропущенное значение или повтор флага — код 1; -P остаётся фильтром/метаданными и стор не выбирает
      в текстовом выводе управляющие символы экранируются: C0 (кроме LF и TAB) и DEL — как \xNN, C1 и bidi/zero-width форматные руны — как \uNNNN, невалидный UTF-8 — побайтно; вывод --json не меняется
  ticket set <номер> <статус> ["комментарий"]
      сменить статус (сам переименует файл и допишет строку в журнал тикета);
      повторный set в тот же статус с комментарием допишет журнал
      (статус и имя файла не меняются), без комментария — ошибка;
      комментарий можно дать ОДНИМ аргументом: - — stdin, @<файл> — содержимое файла, @@имя — файл с именем "@имя";
      @ без пути как ОДИН аргумент комментария — ошибка (код 1), так же ошибка при отсутствующем файле и сбое чтения stdin — имя тикета, его байты и журнал не меняются;
      содержимое переносится байт в байт, и срезается ровно один завершающий LF или CRLF; любой другой CR или LF — второй завершающий LF, одиночный завершающий CR, перевод строки внутри текста — отклоняется (код 1), ничего не пишется;
      два или больше аргументов комментария соединяются пробелом и берутся буквально — ни файл, ни stdin не читаются;
      компромисс: одиночный "-" или "@..." никогда не будет буквальным комментарием, а два аргумента — не побайтовый выход (пробел вставляется);
      "-" читает stdin до конца ввода; на терминале ждёт EOF (Ctrl-D)
      перевод архивного тикета в open/wip возвращает его из архива в работу;
      deleted этим путём не назначается: явное имя статуса или тикет, чей файл лежит в deleted/, отклоняются — код 1, файл не меняется
  ticket edit <номер> [--title "<кратко>"] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--project <проект>]
      правка краткого описания/типа/приоритета/проекта тикета на месте (статус и имя файла не меняются);
      архивный тикет правится в archive/ без возврата в работу, --project меняет только метаданные;
      только раздельные пары "--флаг значение": форма "--флаг=значение" и короткие флаги отклоняются; повтор — последнее значение;
      явно переданное неизменённое значение отклоняет всю правку (код 1, ничего не записывается); успех тихий (код 0);
      тикет, чей файл лежит в deleted/, отклоняется (код 1, ничего не записывается)
  ticket comment <номер> [-] [--file <путь>] [--json] [--schema]
      добавить текстовый блок в секцию «Комментарии» (никогда не замена); источник payload — ровно один из - (stdin) или --file <путь>;
      нет источника или оба источника — ошибка использования (код 1), терминал не читается; --file читается побайтово, пустой файл читается как пустой payload;
      --json трактует payload как строгий JSON {"text":"<payload>"} (единственное поле): неизвестные поля — код 1 со списком полей/форматом/примером, невалидный JSON или мусор после объекта — код 1 с позицией/форматом/примером, без отката к plain;
      --schema печатает JSON Schema в stdout (код 0, без lookup и записи) и несовместим с источником;
      только раздельные пары "--флаг значение" после позиционного номера; строка payload — markdown-заголовок (1-6 '#' затем пробел или конец строки) — отклоняется (код 1) с номером строки;
      пустой payload отклоняется (код 1); успех тихий (код 0), parse-предупреждения в stderr; тикет в deleted/ отклоняется, неоднозначный номер — код 2 со всеми конфликтующими путями
  ticket section set <номер> <секция> [-] [--file <путь>] [--json]
      заменить тело редактируемой секции; <секция> — канонический CLI-токен (защищённое или неизвестное имя отклоняется, код 1, со списком редактируемых имён);
      источник payload — ровно один из - (stdin) или --file <путь>; нет источника или оба — ошибка использования (код 1), терминал не читается;
      --file читается побайтово (пустой файл очищает секцию); --json трактует payload как строгий JSON {"text":"<payload>"} (единственное поле), неизвестные поля или невалидный JSON — код 1, без отката к plain;
      пустой payload очищает секцию (пустое краткое описание рендерится как заголовок); строка payload — markdown-заголовок — отклоняется (код 1) с номером строки;
      только раздельные пары "--флаг значение" после позиционных; успех тихий (код 0), parse-предупреждения в stderr;
      тикет в deleted/ отклоняется (код 1), неоднозначный номер — код 2 со всеми конфликтующими путями
  ticket archive [<номер>]
      перенести закрытые тикеты (done/closed) в archive/;
      без номера — все закрытые, с номером — один указанный;
      удалённые тикеты игнорируются: ни переносятся в архив, ни восстанавливаются из него
  ticket recover <номер> <файл-новый> [--yes]
      восстановить тикет после прерванной смены статуса, оставившей два файла на один номер;
      <файл-новый> — базовое имя файла, который сохраняется (например T-0001-done.md), не путь;
      без --yes печатает сохраняемый и удаляемый файлы и спрашивает yes/no;
      без --yes и без терминала отказывает и ничего не меняет;
      удаляется только устаревший старый файл, сохраняемый файл не перезаписывается;
      повторный запуск после успешного восстановления и единственный файл с выбранным именем — консервативный успех без изменений;
      recover лишь проверяет наличие нужного файла: он не может доказать, что это ранее сохранённый файл, а не одинокий устаревший,
      поэтому код 0 значит «нужное имя уже на диске», а не «восстановление произошло»
      код 2 — номер не восстановить однозначно (три файла и более, расходящееся содержимое, одинаковый статус в именах);
      выбор старого файла, файла вне пары или единственного файла с другим именем — код 1, дерево не меняется;
      пара после прерывания с участием deleted/ восстанавливается по тем же правилам — сохранить удалённый файл можно, выбор устаревшего источника по-прежнему код 1
  ticket delete <номер|имя-файла> [--yes] [--force]
      мягко удалить тикет в deleted/ (тело, метаданные и журнал сохраняются; добавляется одна строка журнала о переходе в deleted);
      <номер|имя-файла> — один ref: номер или точное базовое имя (например T-0001-open.md), не путь;
      без --force удаляется только open-тикет в основном каталоге; --force покрывает и прочие статусы основного каталога, и архив;
      без --yes печатает путь кандидата и спрашивает yes/no; без --yes и без терминала отказывает и ничего не меняет;
      --yes пропускает вопрос, но не обходит guard; дубликат номера или одинаковое базовое имя в нескольких каталогах — код 2 со всеми конфликтующими путями;
      точное базовое имя выбирает один файл из дубликата номера; уже удалён, конфликт цели или не найден — код 1, дерево не меняется;
      повтор после успешного удаления — код 1 (уже удалён), а не успех без изменений; успех печатает путь удалённого файла
  ticket normalize [-P <проект>] [--dry-run]
      разово привести формально устаревшие файлы к канонической разметке;
      переписываются только файлы, байты которых отличаются от канонических: имя и статус не меняются,
      журнал не дополняется (отдельной журнальной строки о миграции нет);
      -P ограничивает прогон одним проектом (точное совпадение, регистр важен);
      --dry-run печатает пути, которые были бы переписаны, и не переписывает файлы тикетов (открытие стора всё равно удаляет осиротевшие .tmp завершившихся писателей);
      файлы, которые команда не берётся чинить, пропускаются с предупреждением (старые метки «- Статус:», неполные метаданные);
      если хотя бы один файл пропущен из-за неполных метаданных, прогон завершается кодом 1 (остальные файлы всё равно нормализуются);
      удалённые тикеты тоже переписываются на месте (порядок обхода: main, затем archive, затем deleted)
  ticket update-check
      есть ли новый релиз на GitHub? (явная проверка; никогда автоматически); кэш на пользователя (24 ч), повтор не чаще чем раз в 1 ч; безопасна офлайн: сбой не блокирует другие команды
  ticket projects
      реестр проектов: таблица PROJECT PATH EXISTS TICKETS STALE DESCRIPTION (general первой, затем порядок JSON; устаревшие записи не скрываются);
      отсутствующий/переехавший проект — диагностика, не ошибка (код 0); битый реестр — локализованная ошибка (код 1)
  ticket projects add <имя> <путь> [--description "<текст>"] [--reason "<текст>"]
      добавить запись и её аудит-запись; путь сохраняется как есть (без раскрытия ~ и $VAR, без автоматического clean) и должен быть абсолютным; имя обрезается по краям, должно быть уникальным, не может быть "general", а его каталог не должен совпадать ни с другой записью (идентичность каталога, не строковый префикс), ни со встроенным стором general (код 1); --description опционален и берётся буквально; --reason здесь опционален (локализованное значение по умолчанию); битый реестр или сбой записи — код 1
  ticket projects edit <имя> [--path "<путь>"] [--description "<текст>"] --reason "<текст>"
      переписать только те поля, что названы флагами: --reason обязателен (нет или пусто после TrimSpace — код 1), и нужен хотя бы один из --path/--description (код 1); неизвестное имя (код 1) или правка, не меняющая ни одного поля (код 1), оставляют файл нетронутым; created_at сохраняется (пусто для записи v1), updated_at получает новую метку; флаги только раздельные — слитная форма --flag=<значение> это неизвестный флаг (код 1), повтор флага оставляет последнее значение
  ticket projects remove <имя> --reason "<текст>"
      удалить запись и дописать аудит-запись с её удалёнными полями; --reason обязателен (нет или пусто — код 1), неизвестное имя — код 1; любая запись сохраняет version 2 и заменяет файл через временный файл под ticket.json.lock; реестр v1 повышается при первой записи, а старые бинари version 2 не читают — сначала обновите бинарь, потом пишите
  ticket stores
      диагностика выбранного стора: строка selected=<проект|-> tier=<--tickets-dir|TICKETS_DIR|scan|registry|none> path=<...|->,
      затем general и записи реестра с exists/stale; неразрешённый обычный стор — диагностика (код 0), не ошибка
  ticket stores migrate [--yes]
      перенести стор до T-0249 (os.UserConfigDir()/tickets) в общий стор general, сохранив каждое имя файла, номер, статус и байты;
      по умолчанию — dry run: печатает по строке '  <имя> <new|present>' на переносимый тикет и итог, и ничего не пишет — ни каталога, ни лока, ни временного файла, ни бэкапа;
      --yes — булев флаг (склеенная форма --yes=true — ошибка использования) и применяет перенос: целевой стор создаётся при отсутствии, файлы публикуются ссылкой без замены,
      а старый каталог одним rename становится <config>/ticket/backups/legacy-tickets-<ts> (копия с проверкой и удалением — только если rename сообщил о переносе между дисками);
      одноимённый файл с другими байтами в целевом сторе отменяет весь перенос до первой записи (код 1, старый стор не тронут); совпадающие байты — «уже перенесено»;
      -C/--tickets-dir и $TICKETS_DIR игнорируются: источник и цель — глобальные пути; «переносить нечего» — код 0, повторный запуск ничего не делает
  ticket db ping
      режим D: проверка соединения с БД; печатает результат соединения в stdout и баннер окружения в stderr (код 0)
  ticket db status
      режим D: печатает состояние метки окружения и версию схемы (код 0 в любом состоянии метки, включая «метка не задана»; баннер — в stderr)
  ticket db init [--env PROD|TEST] [--reset]
      режим D: применить изменения схемы БД и записать метку окружения (по умолчанию TEST); нужен DSN роли-владельца (роль ticket_owner или её член) — из --db, ключа "db" в --config <path> или $TICKETS_DB_URL; default ticket_app не подходит;
      база, помеченная PROD по любому источнику (строка ticket.env_meta или параметр ticket.env_label), отклоняется до любых изменений (код 1), как и ошибка чтения метки; --env PROD на не-PROD базе разрешён;
      существующая схема ticket без --reset отклоняется (код 1); --reset сносит только её (DROP SCHEMA ticket CASCADE) и инициализирует заново;
      GPG-подписи встроенных миграций проверяются до любых изменений базы (сначала выполняются пробы метки и схемы только на чтение)
      --db/--config/--as принимаются и перед командой, и после подкоманды; --env только у init
  ticket-migrate [--db <dsn>] [--config <path>] [--prod] [--dry-run]
      отдельный бинарь: применяет встроенные миграции БД (сначала проверяются GPG-подписи) и печатает «ticket-migrate: applied N migration(s); schema version N»;
      --prod обязателен на базе с меткой PROD — без него запуск отказывает строкой «base is labelled PROD; pass --prod to apply migrations» (код 1);
      --dry-run ничего не меняет: печатает строку метки, «schema version N» или «no schema», затем «pending N <имя>», «signer <отпечаток>» и полный SQL каждой ожидающей миграции, либо «no pending migrations»

Глобальный флаг (перед командой, все команды):
  -C <путь>, --tickets-dir <путь>
      путь к самому каталогу тикетов (не к корню проекта); работает из любой текущей директории
  --verbose
      отладочный лог в stderr; TICKET_LOG=<путь> тоже включает лог и отправляет записи в этот файл (файл важнее флага);
      принимается только ДО имени команды; после help/version игнорируется; склеенная форма --verbose=x не распознаётся;
      stdout для записей лога никогда не используется; init игнорирует --verbose (логгер для init не создаётся)

Режим D (база данных, часть 1): `ticket db …` или стор-команда с DSN (--db <dsn>, ключ "db" в --config <path>, $TICKETS_DB_URL) переключают на PostgreSQL; команды вне поверхности стора (version, help, update-check, projects, stores, init, comment --schema) режим D не включают.
В режиме D файлы тикетов не открываются, не пишутся и не блокируются; стор-команда отвечает «режим D: команда ещё не реализована (часть 2)» и завершается кодом 1.
DSN (первое совпадение выигрывает): --db <dsn> → ключ "db" в --config <path> → $TICKETS_DB_URL → по умолчанию postgres://ticket_app@127.0.0.1:55432/tickets?sslmode=disable; пароль внутри --db отклоняется — используйте $TICKETS_DB_PASSWORD, $PGPASSWORD или ключ "db_password" в файле --config с правами 0600; для loopback допустим sslmode=disable, для сетевого хоста обязателен sslmode=verify-full.
--as <логин>: в части 1 его использует только db init — как аудит-поле set_by метки окружения (значение флага, без флага — "db init"); ключ "as" в --config <path> и $TICKETS_AS на db init не влияют; принципал команд данных появится в части 2+.
Коды выхода db-команд: 0 — успех (db status даёт 0 в любом состоянии метки); 1 — ошибка конфигурации, соединения, owner-DSN или метки, неизвестная подкоманда и любая стор-команда в режиме D.

Поиск каталога тикетов (первое совпадение выигрывает): -C/--tickets-dir → $TICKETS_DIR → восходящий поиск tickets/ от текущего каталога → реестр проектов (os.UserConfigDir()/ticket/ticket.json). Исключение: init использует <cwd>/tickets без восходящего поиска.

Блокировка каталога: TICKET_LOCK_TIMEOUT задаёт, сколько .lock может оставаться без признаков прогресса от держателя, прежде чем ticket вернёт ошибку (пока держатель работает, ожидание продлевается до 12× от заданного значения); значение — Go-длительность с обязательной единицей (30s, 2m, 500ms); пустое или невалидное значение молча даёт дефолт; 0 или меньше — одна попытка без ожидания; действует на new, set, edit и archive.

Коды выхода: 0 — успех; 1 — ошибка (неверные аргументы, тикет не найден, конфликт, ошибка ввода или хранилища, сбой проверки обновлений); 2 — неоднозначный номер тикета (команды show, set, edit, archive, new, recover, delete, comment, section): один номер принадлежит нескольким файлам — в stderr печатаются номер и конфликтующие файлы. Команда list при дубликатах печатает такое же предупреждение, но завершается с кодом 0; 3 — доступно обновление (команда update-check). Дубликаты номеров внутри `tickets/deleted/` подчиняются тем же правилам: `list` (в любом режиме) предупреждает и выходит с кодом 0, `show` выходит с кодом 2 со всеми конфликтующими путями, а `set`/`edit`/`comment`/`section` отказывают по удалённому тикету с кодом 1.

Статусы: open — новый; wip — в работе; done — исправлено; closed — отклонён/дубликат; deleted — мягко удалён (терминальный, read-only).
Типы: BUG — поломка; OPS — инцидент/обслуживание; TD — техдолг; ENH — улучшение.
Секреты (пароли, токены, ключи) в тикеты НЕ писать.
```

## File History & Known Issues

| Date | Issue | Fix Applied | Version |
|------|-------|-------------|---------|
| 2026-09-04 | Initial version | Captured verbatim help output | 1.0 |
| 2026-09-07 | Missing `-P` option, stale version, blank line | Regenerated after FIX 2+4 (T-0056) | 1.1 |
| 2026-09-09 | Stale vs v1.2.3: `list --json` (T-0081) missing | Regenerated from v1.2.3 help | 1.3 |
| 2026-10-27 | T-0094: `TICKET_LOCK_TIMEOUT` missing; T-0095: migration/sed section removed | Re-synced with `internal/cli/templates/usage.ru.txt` | 1.4 |
| 2026-10-29 | T-0109: `-d` input rules and the Details format rule missing in the help text | Re-synced with `internal/cli/templates/usage.ru.txt` | 1.5 |
| 2026-11-11 | T-0159: `ticket recover` missing from the help text | Re-synced with `internal/cli/templates/usage.ru.txt` (recover block, `recover` in the exit-code line) | 1.6 |
| 2026-11-11 | T-0162: the single-file no-op and the single-file-with-another-name exit 1 were undocumented | Re-synced with `internal/cli/templates/usage.ru.txt` (conservative no-op lines, `единственного файла с другим именем`) | 1.7 |
| 2026-11-16 | T-0188: the `list` `--type`/`--priority` filters were missing from the help text | Re-synced with `internal/cli/templates/usage.ru.txt` (list syntax line and the `--type`/`--priority` block) | 1.9 |
| 2026-11-16 | T-0187: `ticket edit` was missing from the help text | Re-synced with `internal/cli/templates/usage.ru.txt` (edit block) | 1.9 |
| 2026-11-16 | Merge of T-0188 and T-0187 | Rebase resolution: help text keeps both the `list` filters and the `edit` block; version bumped past both parents | 1.10 |
| 2026-11-21 | T-0215 (GitHub #35): the `set` comment source rules (single-argument `-`/`@file`/`@@name`, multi-argument literal join, CR/LF refusal) were missing from the help text | Re-synced with `internal/cli/templates/usage.ru.txt` (set block: one comment argument = a source, two or more = literal space-join, byte-exact copy, CR/LF refusal without mutation) | 1.12 |
| 2026-11-22 | T-0226: the `TICKET_LOCK_TIMEOUT` line was reworded (holder-stall budget instead of a wall-clock wait) | Re-synced with `internal/cli/templates/usage.ru.txt` (lock-timeout line); the version was not bumped in that commit | 1.13 |
| 2026-11-24 | T-0237: the `set` comment rule claimed a CR/LF is refused, but the binary strips exactly one trailing LF or CRLF and refuses only what remains | Re-synced with `internal/cli/templates/usage.ru.txt` (set block: byte-for-byte copy + one stripped trailing LF/CRLF, remaining CR/LF refused) | 1.15 |
| 2026-11-24 | The reference had drifted only in its metadata — the embedded help was already byte-identical to the binary built from HEAD | Verified the help block against `ticket help` from HEAD (`0712bb5`): identical; bumped the version, fixed `modified`, added the missed 2026-11-22 row | 1.14 |
| 2026-11-25 | T-0241: `show` gained `--section <name>` and `--json` (three mutually exclusive modes, the section name/alias contract, the JSON field list) | Re-synced with `internal/cli/templates/usage.ru.txt` (show block: syntax line + three mode lines) | 1.16 |
| 2026-11-25 | T-0240: the template gained the `comment` and `section set` blocks (payload source contract, strict `--json`/`--schema`, protected sections, heading guard, exit-code list) | Fence re-synced by T-0240 A2; this row credits the re-sync and refreshes the provenance prose; verified byte-identical to `ticket help` of the build `2.0.3-7-g240d10b` (minus the version line) | 1.17 |
| 2026-11-25 | T-0240 review pass 1: the `comment` block's "empty file is a valid empty payload" contradicted the exit-1 refusal and the ATX guard omitted the end-of-line case | Re-synced the fenced help with the corrected RU template (empty file read as an empty payload; heading guard "whitespace or end of line") | 1.18 |
| 2026-11-25 | T-0240 review pass 2: the `comment --json` line promised position/format/example for unknown fields, but the unknown-fields refusal carries no byte position | Re-synced the fenced help with the reworded RU template (unknown fields: field list/format/example; position only for invalid JSON/trailing garbage) | 1.19 |
| 2026-11-25 | T-0240 final pass (F5): the exit-code paragraph named only `set`/`edit` as refusing a deleted ticket, although `comment`/`section set` share the same `deletedGuard` | Re-synced the fenced help with the corrected RU template (the deleted-refusal phrase now names `set`/`edit`/`comment`/`section`); byte parity with `internal/cli/templates/usage.ru.txt` re-verified (`usage_registry_test`) | 1.20 |
| 2026-11-27 | Release v2.1.0 published (tag on commit `0bd2ce7`) | Re-verified the fence against the release: the body is byte-identical to `internal/cli/templates/usage.ru.txt` at `0bd2ce7` and to the actual `ticket help` of the published binary `ticket version 2.1.0` (version line excluded, `diff` exit 0); the fence itself left untouched; `modified` refreshed | 1.21 |
| 2026-11-30 | T-0249: the help gained the `projects`/`stores` blocks, the `list` `--all-projects`/`--stores` flags, the `show --project` selector and the registry tier in the tickets-dir discovery line | Fence re-synced with `internal/cli/templates/usage.ru.txt` by the T-0249 code wave; verified byte-identical (version line excluded) to the actual `ticket help` of the build `2.1.0-4-g16c1915` (`diff` exit 0); `modified` refreshed | 1.22 |
| 2026-12-01 | T-0255: the help gained the `projects add`/`projects edit`/`projects remove` blocks (the registry write commands with their audit records) | Fence re-synced with `internal/cli/templates/usage.ru.txt` by the T-0255 code wave; verified byte-identical (version line excluded) to the actual `ticket help` of the build `2.1.0-11-g91c73f0` (`diff` exit 0); `modified` refreshed | 1.23 |
| 2026-12-01 | T-0256: the help gained the `stores migrate [--yes]` block (dry run by default, bare `--yes`, per-file plan rows, all-or-nothing conflict abort, `backups/legacy-tickets-<ts>` archive) | Fence re-synced with `internal/cli/templates/usage.ru.txt`; verified byte-identical (version line excluded) to the actual `ticket help` of the build `2.1.0-17-g557a083` (`diff` exit 0); `modified` refreshed | 1.24 |
| 2026-12-23 | T-0026: `normalize --dry-run` help line claimed it performs no writes at all | Clarified to rewriting no ticket files while a store open still sweeps orphaned `.tmp` files of finished writers; re-synced with `internal/cli/templates/usage.ru.txt` | 1.27 |
| 2026-12-24 | T-0018: `normalize` help did not mention exit code 1 on an incomplete-meta skip | Added the exit-1 line to the `normalize` block and re-synced the fence with `internal/cli/templates/usage.ru.txt`; verified byte-identical (version line replaced by placeholder) to `TICKET_LANG=ru` `ticket help` of a local `./cmd/ticket` build | 1.28 |
| 2026-12-24 | T-0020: the help did not say that text output escapes control characters | Added the escaping line to the `show` block and re-synced the fence with `internal/cli/templates/usage.ru.txt`; verified byte-identical (version line replaced by placeholder) to `TICKET_LANG=ru` `ticket help` of a local `./cmd/ticket` build | 1.29 |
| 2026-12-28 | T-0044 (MVP-01, 05g): `search` switched to index word-prefix semantics and `other` sections, and `index rebuild\|status\|dump\|watch` was added | Re-synced the fence with `internal/cli/templates/usage.ru.txt`; verified byte-identical (version line replaced by placeholder) to `TICKET_LANG=ru` `ticket help` | 1.30 |
