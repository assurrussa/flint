package panelweb

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/locale"
)

const (
	panelLocaleHeader    = "X-Flint-Locale"
	NoticeFlash          = "notification"
	DisplayNameUpdated   = "Display name updated."
	CheckFieldsCode      = "check_fields"
	CheckFieldsMessage   = "Check the submitted fields."
	unknownMutation      = "The result could not be confirmed. Check the record before retrying."
	RefreshFailed        = "Could not refresh the list."
	deletedStaleList     = "Record deleted. Could not refresh the list."
	bulkTrashedStaleList = "Selected records moved to trash. Could not refresh the list."
	unknownAppearance    = "Could not confirm the save. Check the current project appearance before retrying."
	unknownLanguage      = "Could not confirm the language change."
	LanguageSyncFailed   = "Language saved. Could not update the panel."
	unknownMode          = "Could not confirm the color mode change."
)

type Notification struct {
	Type    string `json:"type"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

type noticeLocaleKey struct{}

type noticeLocalesKey struct{}

type noticeMessagesKey struct{}

type serverSessionKey struct{}

// WithServerSession marks a request with Flint's standalone server-side session.
func WithServerSession(r *web.Request) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), serverSessionKey{}, true))
}

// HasServerSession reports whether Flint's separate session middleware ran.
func HasServerSession(r *web.Request) bool {
	active, _ := r.Context().Value(serverSessionKey{}).(bool)
	return active
}

func WithNoticeLocale(r *web.Request, language string) *web.Request {
	ctx := context.WithValue(r.Context(), noticeLocaleKey{}, language)
	if language != "" {
		ctx = lang.WithLocale(ctx, language)
	}
	return r.WithContext(ctx)
}

// WithSupportedLocalesContext attaches the panel's configured locale codes to ctx.
func WithSupportedLocalesContext(ctx context.Context, locales []string) context.Context {
	if len(locales) == 0 {
		return ctx
	}
	return context.WithValue(ctx, noticeLocalesKey{}, locales)
}

// WithSupportedLocales attaches the panel's configured locale codes so
// descriptor and navigation localization can populate all active languages.
func WithSupportedLocales(r *web.Request, locales []string) *web.Request {
	if len(locales) == 0 {
		return r
	}
	return r.WithContext(WithSupportedLocalesContext(r.Context(), locales))
}

// SupportedLocales returns the configured panel locale codes on ctx, if any.
func SupportedLocales(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	locales, _ := ctx.Value(noticeLocalesKey{}).([]string)
	return locales
}

// WithNoticeMessages attaches custom translation overrides for server notices on this request.
func WithNoticeMessages(r *web.Request, messages map[string]string) *web.Request {
	if len(messages) == 0 {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), noticeMessagesKey{}, messages))
}

func noticeMessages(ctx context.Context) map[string]string {
	messages, _ := ctx.Value(noticeMessagesKey{}).(map[string]string)
	return messages
}

// ContextLocale reads the presentation language carried into a transaction.
func ContextLocale(ctx context.Context) string {
	if language, ok := ctx.Value(noticeLocaleKey{}).(string); ok && language != "" {
		return language
	}
	if language := safeLangLocale(ctx); language != "" {
		return language
	}
	return "en"
}

func NoticeLocale(r *web.Request) string {
	if language, ok := r.Context().Value(noticeLocaleKey{}).(string); ok && language != "" {
		return language
	}
	if candidate := strings.TrimSpace(r.Header.Get(panelLocaleHeader)); isValidLocaleHeader(candidate) {
		return candidate
	}
	return "en"
}

func isValidLocaleHeader(code string) bool {
	if code == "" || len(code) > 32 {
		return false
	}
	parts := strings.Split(code, "-")
	if len(parts) > 4 || len(parts[0]) < 2 || len(parts[0]) > 8 {
		return false
	}
	for i := range len(parts[0]) {
		c := parts[0][i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	for _, sub := range parts[1:] {
		if sub == "" || len(sub) > 8 {
			return false
		}
		for i := range len(sub) {
			c := sub[i]
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
				return false
			}
		}
	}
	return true
}

func IsInertiaForm(r *web.Request) bool {
	return r.Header.Get("X-Inertia") == "true" && r.Header.Get("X-Flint-Form") == "1" && SupportsInertiaForms(r)
}

func SupportsInertiaForms(r *web.Request) bool {
	// Conflict snapshots can exceed the capacity of a browser session cookie.
	return r.HasSession() && (HasServerSession(r) || config.From(r).Session.Driver != "cookie")
}

func FlashNotice(r *web.Request, notice *Notification) bool {
	if !r.HasSession() || !accesscheck.AllowsMutation(r.Context()) {
		return false
	}
	inertia.Flash(r, NoticeFlash, notice)
	return true
}

func PanelRejection(r *web.Request, status int, message string) *web.Response {
	if !r.ExpectsJSON() || r.Header.Get("X-Inertia") != "" {
		return web.Abort(status)
	}
	return web.JSON(MutationError{
		Message: http.StatusText(status), Notification: Notice(r, "error", message),
	}).WithStatus(status)
}

func Notice(r *web.Request, kind, message string, params ...string) *Notification {
	return localizedNoticeInContext(r.Context(), NoticeLocale(r), noticeMessages(r.Context()), kind, message, params...)
}

func localizedNoticeInContext(
	ctx context.Context, language string, custom map[string]string, kind, message string, params ...string,
) *Notification {
	title := noticeTitles[kind]
	title = translateNoticeTextInContext(ctx, language, custom, title)
	message = translateNoticeTextInContext(ctx, language, custom, message)
	if len(params) != 0 {
		message = strings.NewReplacer(params...).Replace(message)
	}
	return &Notification{Type: kind, Title: title, Message: message}
}

func translateNoticeTextInContext(ctx context.Context, language string, custom map[string]string, text string) string {
	if translated, ok := custom[text]; ok {
		return translated
	}
	if ctx != nil && text != "" {
		lookupCtx := ctx
		if language != "" {
			lookupCtx = lang.WithLocale(ctx, language)
		}
		if translated := safeLangGet(lookupCtx, text); translated != "" && translated != text {
			return translated
		}
	}
	if locale.Base(language) == "ru" {
		return translatedNotice(text)
	}
	return text
}

func FeedbackMessagesProp(language, revision string) *inertia.Prop {
	return FeedbackMessagesPropWith(language, revision, nil)
}

// FeedbackMessagesPropWith builds the once-prop feedback catalog with optional custom translations.
func FeedbackMessagesPropWith(language, revision string, custom map[string]string) *inertia.Prop {
	return inertia.Once(func(ctx context.Context) (any, error) {
		return feedbackMessagesInContext(ctx, language, custom), nil
	}).As("flint.feedbackMessages." + language + "." + revision)
}

// These notices describe what the browser knows when the action has no usable
// response, or when only the reread after a confirmed deletion fails.
func FeedbackMessages(language string) map[string]*Notification {
	return FeedbackMessagesWith(language, nil)
}

// FeedbackMessagesWith builds fallback client notifications with optional custom translations.
func FeedbackMessagesWith(language string, custom map[string]string) map[string]*Notification {
	return feedbackMessagesInContext(context.Background(), language, custom)
}

func feedbackMessagesInContext(ctx context.Context, language string, custom map[string]string) map[string]*Notification {
	messages := make(map[string]*Notification)
	for _, message := range []string{
		unknownMutation, RefreshFailed, unknownAppearance, unknownLanguage, unknownMode,
		"The operation could not be completed.", "Sign in to continue.", "Your session expired. Sign in again before retrying.",
		"Access denied.", "The record is no longer available.",
		"This page expired. Reload it before retrying.",
	} {
		messages[message] = localizedNoticeInContext(ctx, language, custom, "error", message)
	}
	for _, message := range []string{deletedStaleList, bulkTrashedStaleList, "Record updated. Could not refresh the list."} {
		messages[message] = localizedNoticeInContext(ctx, language, custom, "warning", message)
	}
	return messages
}

var noticeTitles = map[string]string{
	"success": "Success", "info": "Information", "warning": "Warning", "error": "Error",
}

func translatedNotice(message string) string {
	if translated, ok := russianNotices[message]; ok {
		return translated
	}
	return message
}

var russianNotices = map[string]string{
	"Success": "Успешно", "Information": "Информация", "Warning": "Внимание", "Error": "Ошибка",
	"Data refreshed.":   "Данные обновлены.",
	"Record created.":   "Запись создана.",
	"Record updated.":   "Запись обновлена.",
	"Records attached.": "Записи привязаны.",
	"Record detached.":  "Запись отвязана.",
	"Record updated. Could not refresh the list.": "Запись обновлена. Не удалось обновить список.",
	"Record deleted.":                                       "Запись удалена.",
	"Record moved to trash.":                                "Запись перемещена в корзину.",
	"Restored records: {count}.":                            "Восстановлено записей: {count}.",
	"Select records from the current page.":                 "Выберите записи на текущей странице.",
	"The selection changed. No records were restored.":      "Список выбранных записей изменился. Ни одна запись не восстановлена.",
	"Records restored. Could not refresh the list.":         "Записи восстановлены. Не удалось обновить список.",
	"Select valid records.":                                 "Выберите подходящие записи.",
	"This action is no longer available. Refresh the list.": "Действие больше недоступно. Обновите список.",
	"Selected records updated.":                             "Выбранные записи обновлены.",
	"Selected records updated. Could not refresh the list.": "Выбранные записи обновлены. Не удалось обновить список.",
	"The selection changed. No records were updated.":       "Список выбранных записей изменился. Ни одна запись не обновлена.",
	"Record restored.":                                      "Запись восстановлена.",
	"Record changed":                                        "Запись изменилась",
	"This record changed since you opened it.":              "Запись изменилась с момента открытия.",
	"The record changed. Review it before deleting.":        "Запись изменилась. Проверьте её перед удалением.",
	"The record is no longer available.":                    "Запись больше недоступна.",
	CheckFieldsMessage:                                      "Проверьте введённые данные.",

	"Remove this image from the post text before detaching it.": "Сначала уберите изображение из текста публикации.",

	"Check the highlighted field.":                         "Проверьте выделенное поле.",
	"Check the highlighted fields ({count}).":              "Проверьте выделенные поля ({count}).",
	"Check the filters and page number.":                   "Проверьте фильтры и номер страницы.",
	"The export is too large. Narrow the filters.":         "Файл слишком большой. Уточните фильтры и повторите экспорт.",
	"No records are available. Refresh your selection.":    "Нет доступных записей, обновите выбор.",
	"The list changed. Refresh your selection.":            "Список изменился. Обновите выбор.",
	"A delete request cannot contain field values.":        "Запрос на удаление не должен содержать значения полей.",
	"Invalid panel request.":                               "Некорректный запрос панели.",
	"The panel request is too large.":                      "Запрос панели слишком большой.",
	"The operation could not be completed.":                "Не удалось выполнить действие.",
	"This page expired. Reload it before retrying.":        "Страница устарела. Обновите её перед повторной попыткой.",
	"The form expired. Try again with the new form.":       "Форма устарела. Повторите действие в новой форме.",
	"Access denied.":                                       "Доступ запрещён.",
	"Sign in to continue.":                                 "Войдите, чтобы продолжить.",
	"Your session expired. Sign in again before retrying.": "Сеанс истёк. Войдите снова перед повторной попыткой.",
	"Server Error":                                        "Ошибка сервера",
	LanguageSyncFailed:                                    "Язык сохранён. Не удалось обновить панель.",
	"Could not update the panel language.":                "Не удалось обновить язык панели.",
	"Choose English or Russian.":                          "Выберите английский или русский язык.",
	"Choose a supported language.":                        "Выберите поддерживаемый язык.",
	"Sign in to save your appearance.":                    "Войдите, чтобы сохранить оформление.",
	"You cannot change the project appearance.":           "У вас нет прав на изменение оформления проекта.",
	DisplayNameUpdated:                                    "Имя обновлено.",
	"Project appearance saved.":                           "Оформление проекта сохранено.",
	"The project appearance changed since you opened it.": "Оформление проекта изменилось с момента открытия.",

	"Invalid import file or column mapping.":    "Проверьте файл и сопоставление столбцов.",
	"The import exceeds the configured limits.": "Файл превышает установленные ограничения импорта.",

	unknownMutation:   "Результат не подтверждён. Проверьте запись перед повторной попыткой.",
	RefreshFailed:     "Не удалось обновить список.",
	deletedStaleList:  "Запись удалена. Не удалось обновить список.",
	unknownAppearance: "Сохранение не подтверждено. Проверьте оформление проекта перед повторной попыткой.",
	unknownLanguage:   "Сохранение языка не подтверждено. Обновите страницу перед повторной попыткой.",
	unknownMode:       "Сохранение цветового режима не подтверждено. Обновите страницу перед повторной попыткой.",

	"Moved to trash: {count}.":                               "Перемещено в корзину: {count}.",
	"The selection changed. No records were moved to trash.": "Выбор устарел. Ни одна запись не перемещена в корзину.",
	bulkTrashedStaleList:                                     "Выбранные записи в корзине. Не удалось обновить список.",
	"Updated records: {count}.":                              "Обновлено записей: {count}.",
	"One or more records changed since they were opened.":    "Одна или несколько записей изменились с момента открытия.",
	"Review the changes again before saving.":                "Проверьте изменения заново перед сохранением.",
	"Check the submitted batch edit records and fields.":     "Проверьте переданные записи и поля пакетного редактирования.",
	"Staff profile updated.":                                 "Профиль сотрудника обновлён.",
	"This staff profile changed since you opened it.":        "Профиль сотрудника изменился с момента открытия.",
	"Gallery saved.":                                         "Галерея сохранена.",
	"This gallery changed since you opened it.":              "Галерея изменилась с момента открытия.",
	"This profile changed since you opened it.":              "Профиль изменился с момента открытия.",
}
