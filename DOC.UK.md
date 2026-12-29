# mistral - довідник

Повний довідник пакета `mistral`: клієнт, спільна модель `goloop/ai`, chat
completions (інтерфейс і нативний), стрімінг, embeddings і моделі.

Англійська версія: **[DOC.md](DOC.md)**.

## Зміст

- [Ментальна модель](#ментальна-модель)
- [Створення клієнта](#створення-клієнта)
- [Generate і Stream](#generate-і-stream)
- [Структурований вивід](#структурований-вивід)
- [Пошук на боці провайдера](#пошук-на-боці-провайдера)
- [Здатності й відмови на рівні моделі](#здатності-й-відмови-на-рівні-моделі)
- [Нативні chat completions](#нативні-chat-completions)
- [Інструменти, зображення й system-промпти](#інструменти-зображення-й-system-промпти)
- [Embeddings](#embeddings)
- [Моделі](#моделі)
- [Опції та помилки](#опції-та-помилки)

## Ментальна модель

`mistral.Client` реалізує `ai.Client` - провайдер-незалежний контракт із
`github.com/goloop/ai`. Спільні `Generate` і `Stream` покривають спільну основу
(чат із інструментами, зображеннями й стрімінгом), тож код проти інтерфейсу
працює з будь-яким провайдером.

Специфіка провайдера - у нативних методах: повний `ChatCompletion`, embeddings і
перелік моделей. Формат обміну - сумісний із chat completions.

```go
import (
	"github.com/goloop/ai"
	"github.com/goloop/mistral"
)
```

## Створення клієнта

```go
c := mistral.New(os.Getenv("MISTRAL_API_KEY"))

c = mistral.New(apiKey, mistral.WithTimeout(30*time.Second))
```

Base URL за замовчуванням `https://api.mistral.ai/v1`. Наведіть `WithBaseURL` на
будь-який сумісний ендпоінт, щоб перевикористати клієнт.

## Generate і Stream

```go
resp, err := c.Generate(ctx, &ai.Request{
	Model:    mistral.ModelLargeLatest,
	System:   "You are concise.",
	Messages: []ai.Message{ai.UserText("Name three primary colors.")},
})
resp.Text()
resp.ToolCalls()
resp.Usage
```

`Stream` повертає `iter.Seq2[ai.Chunk, error]`: текстові дельти чанками з `Text`,
завершений виклик інструмента - чанком із `ToolCall`, фінальний чанк - `Done` і
`Usage`.

## Структурований вивід

`ai.Request.Format` лягає на власний `response_format` провайдера, тож запит на JSON
провайдер **дотримує**, а не просто «чує»:

```go
resp, err := c.Generate(ctx, &ai.Request{
	Model:    "the-model",
	Messages: []ai.Message{ai.UserText("Склади SEO-поля для цієї статті.")},
	Format: &ai.Format{
		Type:   ai.FormatJSONSchema,
		Name:   "seo",
		Schema: schema,
	},
})

var seo SEO
err = resp.JSON(&seo)
```

`ai.FormatJSON` іде як `{"type":"json_object"}`, а `ai.FormatJSONSchema` - як
`{"type":"json_schema", ...}`. У простому JSON-режимі до system-промпта ще
додається `ai.Format.Instruction()`: цей wire-формат відбиває `json_object`,
якщо в повідомленнях ніде немає слова «json». Ваш власний system-промпт
лишається, інструкція йде після нього; схемний режим промпт не чіпає.


`ai.Response.Format` дорівнює `ai.FormatNative`: цей провайдер дотримує кожну
форму, яку приймає. Які моделі підтримують схемний режим - справа провайдера;
таблиці можливостей тут немає, тож про непідтримувану пару скаже він сам.

## Нативні chat completions

Для опцій, специфічних для провайдера, будуйте `ChatRequest` і викликайте
`ChatCompletion` чи `ChatCompletionStream`:

```go
resp, err := c.ChatCompletion(ctx, &mistral.ChatRequest{
	Model:          mistral.ModelLargeLatest,
	Messages:       []mistral.ChatMessage{{Role: "user", Content: "as JSON"}},
	ResponseFormat: json.RawMessage(`{"type":"json_object"}`),
})
```

Запит несе лише параметри, які має цей API. `Seed` надсилається як
`random_seed`. Параметрів `user` і `stream_options` API не має, тому поля `User`
та `StreamOptions` застарілі й не надсилаються; стрім повідомляє usage в
останньому чанку без додаткового запиту. Поки модель із міркуванням думає,
вміст дельти надходить списком чанків: текстові чанки зʼєднуються в
`Delta.Content` та `ai.Chunk.Text`, а міркування до відповіді не потрапляє.
Запит, що не пройшов валідацію (422), дає `ai.APIError`, повідомлення якого
перелічує кожну проблему з її місцем.

## Інструменти, зображення й system-промпти

Інструменти, зображення й system-промпти використовують спільні типи `ai`:
`ai.Tool`, `ai.Image`, `ai.ToolResult` і повідомлення `RoleSystem` або поле
`System`. Результати інструментів надсилаються назад повідомленнями `RoleTool`,
де `ai.ToolResult.ID` збігається з `ai.ToolUse.ID`. Вбудовані байти зображення
надсилаються як base64 data URI (потрібна vision-модель, напр. `ModelPixtral`).

## Embeddings

```go
vecs, err := c.Embed(ctx, mistral.ModelEmbed, "hello", "world")
resp, err := c.Embeddings(ctx, &mistral.EmbeddingRequest{
	Model: mistral.ModelEmbed, Input: []string{"hello"},
})
```

## Моделі

```go
models, err := c.Models(ctx)
m, err := c.GetModel(ctx, mistral.ModelLargeLatest)
```

## Пошук на боці провайдера

`ai.Request.Hosted` отримує `ai.ErrNoHosted` ще до відправлення запиту.

Пошук цього провайдера належить його ендпоїнтам conversations і agents, а не
ендпоїнту chat, яким говорить цей пакет. Причину дає його ж документація:
chat-відповідь не несе посилань, а саме посилання роблять знайдену відповідь
перевірною.

Ця відмова - задокументована поведінка, а не мовчазна прогалина: відповідь, яку
дали без замовленого пошуку, виглядає точно так само, як та, що з пошуком, тож
голосна помилка - єдиний спосіб їх розрізнити. Якщо відповідь усе одно потрібна,
повторіть запит без `Hosted`.

## Здатності й відмови на рівні моделі

Драйвер реалізує `ai.Capable` і звітує відсутність hosted-здатностей - ту саму
відповідь, яку `ai.Request.Hosted` тут і так отримує, тепер доступну до
виклику, а не лише помилкою після. Conformance-тест пінить збіг цих двох.

Відмова, яку провайдер звітує лише 400-кою («ця модель не видасть такий
формат»), тепер приходить загорнутою в `ai.ErrNoFormat`, тож один `errors.Is`
заміняє матчинг англійської прози в тексті помилки; власний `ai.APIError`
провайдера лишається досяжним через `errors.As`. Загортання свідомо вузьке:
лише 400, лише формат, про який запит справді просив, лише помилка, що називає
рівно це поле.

## Опції та помилки

Опції: `WithBaseURL`, `WithHTTPClient`, `WithTimeout`, `WithMaxRetries`,
`WithHeader`.

Невдала відповідь стає `*ai.APIError` зі `Status`, `Type`, `Code`, `Message` і
сирим тілом:

```go
var apiErr *ai.APIError
if errors.As(err, &apiErr) && apiErr.Status == http.StatusTooManyRequests {
	// backoff
}
```

Запити без моделі чи повідомлень падають до мережі з `ai.ErrNoModel` або
`ai.ErrNoMessages`.

## Реліз v1.1.5

Native chat та stream повертають ai.ErrNoRequest для nil-запиту.

## Поведінка запиту

`Embed` повертає по непорожньому вектору на кожен вхід у початковому порядку. Неповна відповідь і хибний або повторний індекс повертають помилку.
