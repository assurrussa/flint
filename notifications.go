package flint

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

const (
	panelLocaleHeader  = "X-Flint-Locale"
	panelNoticeFlash   = "notification"
	checkFieldsCode    = "check_fields"
	checkFieldsMessage = "Check the submitted fields."
	unknownMutation    = "The result could not be confirmed. Check the record before retrying."
	refreshFailed      = "Could not refresh the list."
	deletedStaleList   = "Record deleted. Could not refresh the list."
	unknownAppearance  = "Could not confirm the save. Check the current project appearance before retrying."
	unknownLanguage    = "Could not confirm the language change."
	languageSyncFailed = "Language saved. Could not update the panel."
	unknownMode        = "Could not confirm the color mode change."
)

type notification struct {
	Type    string `json:"type"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

type noticeLocaleKey struct{}

func withNoticeLocale(r *web.Request, language string) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), noticeLocaleKey{}, language))
}

func noticeLocale(r *web.Request) string {
	if language, ok := r.Context().Value(noticeLocaleKey{}).(string); ok {
		return language
	}
	if r.Header.Get(panelLocaleHeader) == "ru" {
		return "ru"
	}
	return "en"
}

func isInertiaForm(r *web.Request) bool {
	return r.Header.Get("X-Inertia") == "true" && r.Header.Get("X-Flint-Form") == "1" && supportsInertiaForms(r)
}

func supportsInertiaForms(r *web.Request) bool {
	// Conflict snapshots can exceed the capacity of a browser session cookie.
	return r.HasSession() && config.From(r).Session.Driver != "cookie"
}

func flashPanelNotice(r *web.Request, notice *notification) {
	if r.HasSession() {
		inertia.Flash(r, panelNoticeFlash, notice)
	}
}

func panelRejection(r *web.Request, status int, message string) *web.Response {
	if !r.ExpectsJSON() || r.Header.Get("X-Inertia") != "" {
		return web.Abort(status)
	}
	return web.JSON(mutationError{
		Message: http.StatusText(status), Notification: panelNotice(r, "error", message),
	}).WithStatus(status)
}

func panelNotice(r *web.Request, kind, message string, params ...string) *notification {
	return localizedNotice(noticeLocale(r), kind, message, params...)
}

func localizedNotice(language, kind, message string, params ...string) *notification {
	title := noticeTitles[kind]
	if language == "ru" {
		title = translatedNotice(title)
		message = translatedNotice(message)
	}
	if len(params) != 0 {
		message = strings.NewReplacer(params...).Replace(message)
	}
	return &notification{Type: kind, Title: title, Message: message}
}

func feedbackMessagesProp(language, revision string) *inertia.Prop {
	return inertia.Once(func(context.Context) (any, error) {
		return feedbackMessages(language), nil
	}).As("flint.feedbackMessages." + language + "." + revision)
}

// These notices describe what the browser knows when the action has no usable
// response, or when only the reread after a confirmed deletion fails.
func feedbackMessages(language string) map[string]*notification {
	messages := make(map[string]*notification)
	for _, message := range []string{
		unknownMutation, refreshFailed, unknownAppearance, unknownLanguage, unknownMode,
		"The operation could not be completed.", "Sign in to continue.", "Your session expired. Sign in again before retrying.",
		"Access denied.", "The record is no longer available.",
	} {
		messages[message] = localizedNotice(language, "error", message)
	}
	messages[deletedStaleList] = localizedNotice(language, "warning", deletedStaleList)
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
	"System": "Системный", "Light": "Светлый", "Dark": "Тёмный",
	"Data refreshed.": "Данные обновлены.",
	"Record created.": "Запись создана.",
	"Record updated.": "Запись обновлена.",
	"Record deleted.": "Запись удалена.",
	"Record changed":  "Запись изменилась",
	"This record changed since you opened it.":             "Запись изменилась с момента открытия.",
	"The record changed. Review it before deleting.":       "Запись изменилась. Проверьте её перед удалением.",
	"The record is no longer available.":                   "Запись больше недоступна.",
	checkFieldsMessage:                                     "Проверьте введённые данные.",
	"Check the highlighted field.":                         "Проверьте выделенное поле.",
	"Check the highlighted fields ({count}).":              "Проверьте выделенные поля ({count}).",
	"Check the filters and page number.":                   "Проверьте фильтры и номер страницы.",
	"A delete request cannot contain field values.":        "Запрос на удаление не должен содержать значения полей.",
	"Invalid panel request.":                               "Некорректный запрос панели.",
	"The panel request is too large.":                      "Запрос панели слишком большой.",
	"The operation could not be completed.":                "Не удалось выполнить действие.",
	"Access denied.":                                       "Доступ запрещён.",
	"Sign in to continue.":                                 "Войдите, чтобы продолжить.",
	"Your session expired. Sign in again before retrying.": "Сеанс истёк. Войдите снова перед повторной попыткой.",
	"Server Error":                                         "Ошибка сервера",
	"Language saved.":                                      "Язык сохранён.",
	languageSyncFailed:                                     "Язык сохранён. Не удалось обновить панель.",
	"Could not update the panel language.":                 "Не удалось обновить язык панели.",
	"Choose English or Russian.":                           "Выберите английский или русский язык.",
	"Color mode saved: {mode}.":                            "Режим оформления сохранён: {mode}.",
	"Sign in to save your appearance.":                     "Войдите, чтобы сохранить оформление.",
	"You cannot change the project appearance.":            "У вас нет прав на изменение оформления проекта.",
	"Project appearance saved.":                            "Оформление проекта сохранено.",
	"The project appearance changed since you opened it.":  "Оформление проекта изменилось с момента открытия.",

	unknownMutation:   "Результат не подтверждён. Проверьте запись перед повторной попыткой.",
	refreshFailed:     "Не удалось обновить список.",
	deletedStaleList:  "Запись удалена. Не удалось обновить список.",
	unknownAppearance: "Сохранение не подтверждено. Проверьте оформление проекта перед повторной попыткой.",
	unknownLanguage:   "Сохранение языка не подтверждено. Обновите страницу перед повторной попыткой.",
	unknownMode:       "Сохранение цветового режима не подтверждено. Обновите страницу перед повторной попыткой.",
}
