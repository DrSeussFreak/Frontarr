import Foundation

/// A day in the calendar and Missing lists: "Fri, Mar 6" this year, and with its year when it is another one: "Thu, Mar 6, 2025".
func dayText(_ day: Date, today: Date = .now, calendar: Calendar = .current, locale: Locale = .current) -> String {
    var style = Date.FormatStyle(locale: locale, calendar: calendar, timeZone: calendar.timeZone).weekday().month().day()
    if calendar.component(.year, from: day) != calendar.component(.year, from: today) { style = style.year() }
    return day.formatted(style)
}
