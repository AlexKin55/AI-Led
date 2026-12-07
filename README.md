# led_gen — неоновый генератор для прозрачного LED-постера

Консольная утилита на **Go** для Linux: принимает текст или голосовое сообщение,
формирует неоновый баннер под физическое разрешение прозрачного LED-экрана
**256×128 px** и сохраняет:

- `output/banner.png` — кадр ровно 256×128;
- `output/preview_4x.png` — увеличенное превью 1024×512 с сеткой пикселей;
- `output/banner.mp4` — 5-секундный H.264-ролик с «дыханием» неона.

Фон вокруг текста и иконки — строго `RGB(0, 0, 0)`, чтобы светодиоды в этих
точках были полностью выключены и стекло оставалось прозрачным.

## Запуск

При старте программе нужен только путь к JSON-файлу со всеми параметрами.
По умолчанию берётся `config/config.json`:

```bash
# сборка
go build -o build/led_gen ./cmd/led_gen
# или
make build

# запуск с config/config.json
./build/led_gen

# запуск с другим конфигом
./build/led_gen config/my.json
./build/led_gen --config config/my.json
```

После запуска в каталоге `render.out_dir` появятся `banner.png`,
`preview_4x.png` и (если включено) `banner.mp4`.

### Скрипты для ПК

В каталоге `scripts/` есть два небольших Python 3-скрипта:

```bash
# только сборка
python3 scripts/build.py

# сборка + запуск с config/config.json
python3 scripts/test_on_pc.py

# то же самое: можно передать файл или каталог config/
python3 scripts/test_on_pc.py config
python3 scripts/test_on_pc.py config/config.json

# запуск уже собранного бинарника без пересборки
python3 scripts/test_on_pc.py config/config.json --no-build

# только сборка, без остановки и запуска
python3 scripts/test_on_pc.py config/config.json --build-only
```

`test_on_pc.py` собирает бинарник, затем ищет уже запущенные экземпляры
`build/led_gen`. Если они есть, скрипт отправляет им `SIGTERM`, ждёт до
`--stop-timeout` секунд (по умолчанию 5), при необходимости делает `SIGKILL`
и только после этого запускает свежесобранный бинарник из `build/`.

Выбранный JSON передаётся в `led_gen` как единственный аргумент, поэтому на
текущем ПК запускается ровно тот же пайплайн, что и в production.

## Конфигурация

Все параметры программы, включая ключи Yandex Cloud, находятся в
`config/config.json`. Кроме пути к этому файлу, других аргументов и переменных
окружения нет.

```json
{
  "text_file": "input/text.txt",
  "audio": "",
  "offline": true,
  "yandex": {
    "folder_id": "",
    "api_key": "",
    "http_timeout": "60s",
    "stt": {
      "endpoint": "https://stt.api.cloud.yandex.net/speech/v1/stt:recognize",
      "language": "ru-RU"
    },
    "gpt": {
      "endpoint": "https://llm.api.cloud.yandex.net/foundationModels/v1/completion",
      "model": "gpt://{folder_id}/yandexgpt/latest",
      "temperature": 0.3,
      "max_tokens": "1000"
    },
    "art": {
      "endpoint": "https://llm.api.cloud.yandex.net/foundationModels/v1/imageGenerationAsync",
      "model": "art://{folder_id}/yandex-art/latest",
      "operation_endpoint": "https://operation.api.cloud.yandex.net/operations/{operation_id}",
      "aspect_width": 1,
      "aspect_height": 1,
      "poll_interval": "1.5s",
      "timeout": "30s"
    }
  },
  "render": { "...": "размеры, шрифт, цвета, glow, офлайн-макет" },
  "video": { "...": "fps, длительность, ffmpeg, H.264" },
  "prompts": { "...": "system/user_template для YandexGPT и art_prefix/art_template для YandexART" }
}
```

### Входные данные

Сам текст оффера в конфиге не хранится. Источник описания задаётся полями:

- `text_file` — путь к обычному UTF-8 текстовому файлу с описанием оффера;
- `audio` — путь к `.ogg` / `.mp3` / `.wav` для SpeechKit STT.

По умолчанию используется `input/text.txt`:

```text
Сделай акцию: кофе и круассан за 350 рублей
```

Путь в `text_file` и `audio` отсчитывается от рабочего каталога, из которого
запускается `led_gen` (скрипты запускают его из корня проекта). Текст из файла
читается целиком, начальный BOM и пробелы по краям отбрасываются.

Приоритет источников:

1. Если задан `text_file` — используется он.
2. Если `text_file` не задан, но задан `audio` — выполняется распознавание речи.
3. Если не задано ни то, ни другое — ошибка конфигурации.

То есть при одновременно заданных `text_file` и `audio` аудио игнорируется.
Аудио без `text_file` несовместимо с `"offline": true`.

### Облачный и офлайн-режимы

- `"offline": true` — без обращения к Yandex Cloud: заголовок и подзаголовок
  строятся эвристикой, иконка рисуется процедурно. Удобно для проверки рендера
  и видео. Ключи Yandex при этом не нужны.
- `"offline": false` — полный пайплайн: SpeechKit (если задан `audio`),
  YandexGPT, YandexART. Нужно заполнить `yandex.folder_id` и
  `yandex.api_key`.

Для облачного режима сервисному аккаунту нужны роли:

- `ai.speechkit-stt.user`
- `ai.languageModels.user`
- `ai.imageGeneration.user`

### Основные параметры `render`

| Поле | Назначение |
|---|---|
| `width`, `height` | физический размер LED-экрана; для H.264 должны быть чётными |
| `out_dir` | каталог результатов |
| `font_path` | свой TTF с кириллицей; пусто — встроенный Montserrat ExtraBold |
| `banner_filename`, `preview_filename` | имена PNG-файлов |
| `preview_scale` | коэффициент увеличения превью |
| `grid_rgb`, `border_rgb` | цвета сетки и рамки превью |
| `default_accent` | неоновый цвет по умолчанию |
| `default_art_prompt` | промпт иконки, если LLM его не вернул |
| `min_accent_brightness` | минимальная яркость акцента; слишком тёмный цвет заменяется |
| `icon.*` | порог чёрного, контраст, размер иконки |
| `text.*` | цвет подзаголовка, минимальная ширина панели, отступы, зоны заголовка/подзаголовка, кегль, glow, финальный порог чёрного |
| `offline.*` | палитра, эвристика слов и геометрия процедурной иконки |

### Видео

| Поле | Назначение |
|---|---|
| `enabled` | кодировать ли MP4 |
| `filename` | имя выходного файла |
| `fps`, `duration` | частота кадров и длительность, например `"5s"` |
| `pulse_min`, `pulse_max` | диапазон пульсации яркости неона |
| `ffmpeg_path` | путь к `ffmpeg` (по умолчанию `ffmpeg` из `PATH`) |
| `input_pixel_format`, `codec`, `preset`, `crf`, `pixel_format`, `move_flags` | параметры кодирования H.264 |

### Промпты

- `prompts.system` — правила для YandexGPT (какой JSON вернуть).
- `prompts.user_template` — запрос к YandexGPT; должен содержать `{text}`.
  Туда подставляется текст из `text_file` или результат распознавания аудио.
- `prompts.art_prefix` — фиксированная тема/роль для генерации картинки.
  По умолчанию это дизайнер вывесок кафе.
- `prompts.art_template` — итоговый промпт для YandexART. Должен содержать
  `{art_prefix}`, `{art_prompt}` и `{text}`.

Пример: если `art_prompt` от YandexGPT — «ароматная чашка латте под дождём»,
а в `input/text.txt` — «Скидка 20% на латте, пока идёт дождь», то в YandexART
уйдёт промпт вида:

```text
Ты дизайнер вывесок в кафе, рисуй вывески строго по техзаданию клиента. ароматная чашка латте под дождём Техзадание клиента: Скидка 20% на латте, пока идёт дождь
```

Таким образом картинка генерируется как вывеска для кафе и учитывает описание
клиента из `text.txt`. Шаблон можно поменять в `config.json` (например,
оставить только `{art_prefix} {text}`).

## Пайплайн

1. **Чтение описания** — если задан `text_file`, текст оффера загружается из
   него. Если `text_file` пуст, используется `audio` через SpeechKit STT.
   API STT рассчитан на короткие сообщения (примерно до 1 МБ / 30 секунд).
2. **YandexGPT** — превращает запрос в строгий JSON:
   `headline`, `subline`, `accent_hex`, `art_prompt`.
3. **YandexART** (асинхронно) — генерирует квадратную неоновую иконку;
   операция опрашивается с интервалом `yandex.art.poll_interval`.
4. **Постобработка иконки** — пиксели ниже `render.icon.black_threshold`
   обнуляются, неон умножается на `render.icon.contrast`, иконка
   масштабируется в квадрат `height × height`.
5. **Рендер текста** — заголовок и подзаголовок автоматически вписываются в
   правую часть кадра, затем к тексту добавляется размытое неоновое гало.
6. **Финальная очистка** — все пиксели с яркостью ниже
   `render.text.final_black_threshold` принудительно становятся `RGB(0,0,0)`.
7. **Экспорт** — PNG, превью с сеткой и MP4: H.264, `yuv420p`, яркость неона
   плавно пульсирует между `video.pulse_min` и `video.pulse_max`.

## Требования

- Go **1.22+**
- `ffmpeg` в `PATH` (только если `video.enabled: true`)
- Аккаунт Yandex Cloud с API-ключом сервисного аккаунта
  (только для `"offline": false`)

## Структура проекта

```text
AI-Led/
├── cmd/led_gen/main.go          # точка входа: путь к config.json
├── config/config.json           # все параметры программы
├── input/text.txt               # текст оффера, путь задаётся в config.json
├── internal/
│   ├── banner/                  # спецификация, иконка, текст, glow, PNG/превью
│   ├── config/                  # загрузка и валидация JSON
│   ├── pipeline/                # оркестрация шагов
│   ├── video/                   # потоковая сборка MP4 через ffmpeg
│   └── yandex/                  # SpeechKit, YandexGPT, YandexART
├── assets/
│   ├── assets.go                # go:embed
│   ├── Montserrat-ExtraBold.ttf
│   └── OFL.txt                  # лицензия шрифта SIL OFL 1.1
├── scripts/
│   ├── build.py                 # сборка через Go
│   └── test_on_pc.py            # сборка + запуск с config.json
├── plan/plan.md
├── Makefile
├── go.mod
└── README.md
```

## Проверка

```bash
go test ./...
go build -o build/led_gen ./cmd/led_gen
./build/led_gen
```

Тесты проверяют загрузку и валидацию `config/config.json`, парсинг JSON от
LLM, HEX-цвета, fallback-макет, mock-сервер Yandex API и то, что в готовом
кадре нет «грязных» пикселей с яркостью ниже финального порога.

## Примечания

- Офлайн-режим использует эвристический заголовок/подзаголовок и процедурную
  неоновую «звезду». Это режим проверки рендера и видео, а не замена ИИ.
- Итоговый размер PNG и видео зависит от `render.width` и `render.height`;
  для H.264 обе стороны должны быть чётными.
- Шрифт Montserrat распространяется по лицензии SIL Open Font License 1.1,
  текст лицензии лежит в `assets/OFL.txt`.
