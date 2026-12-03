package com.stackracks.app.notify

import com.stackracks.api.models.Alert
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatMonth
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.YearMonth
import java.time.format.DateTimeFormatter
import java.time.format.TextStyle
import java.util.Locale

// What each notification says and opens. The server decides what deserves an alert
// (GET /alerts, CLAUDE.md rule 6); this only picks the words and the page.

/** The kinds of notification, each with its own switch on Profile and Android channel. */
enum class NotifyType(val channelId: String, val label: String, val detail: String) {
    MonthlyReport("monthly_report", "Monthly report", "On the 1st, when last month's report is ready"),
    Budget("budget", "Budget alerts", "When a category reaches your alert percent, and when it goes over"),
    Bills("bills", "Bills", "Two days before a bill is due, and when one looks late"),
    Banks("banks", "Bank connections", "When a bank needs you to log in again"),
    Synced("synced", "New transactions", "When your banks sync, with how many new transactions posted"),
}

/** The page a notification opens. */
enum class OpenTarget { Reports, Budget, Recurring, Accounts, Transactions }

data class Message(val title: String, val body: String)

fun typeOf(kind: Alert.Kind): NotifyType? = when (kind) {
    Alert.Kind.budget_near, Alert.Kind.budget_reached -> NotifyType.Budget
    Alert.Kind.bill_due, Alert.Kind.bill_late -> NotifyType.Bills
    Alert.Kind.bank_login -> NotifyType.Banks
    Alert.Kind.sync_complete -> NotifyType.Synced
    Alert.Kind.unknown_default_open_api -> null
}

fun targetOf(type: NotifyType): OpenTarget = when (type) {
    NotifyType.MonthlyReport -> OpenTarget.Reports
    NotifyType.Budget -> OpenTarget.Budget
    NotifyType.Bills -> OpenTarget.Recurring
    NotifyType.Banks -> OpenTarget.Accounts
    NotifyType.Synced -> OpenTarget.Transactions
}

private val SHORT_DAY = DateTimeFormatter.ofPattern("MMM d", Locale.US)

/** "today", "tomorrow", "Thursday" (within a week), else "Dec 4". */
fun dueWhen(date: LocalDate, today: LocalDate): String = when (val days = date.toEpochDay() - today.toEpochDay()) {
    0L -> "today"
    1L -> "tomorrow"
    in 2L..6L -> date.dayOfWeek.getDisplayName(TextStyle.FULL, Locale.US)
    else -> date.format(SHORT_DAY)
}

/** The words for an alert; null for kinds this app version doesn't know. */
fun alertMessage(a: Alert, today: LocalDate): Message? = when (a.kind) {
    Alert.Kind.budget_near -> Message(
        "${a.name} is at ${a.percent ?: 0}% of its budget",
        "${formatCents(a.amountCents)} of ${formatCents(a.budgetedCents ?: 0)} spent this month.",
    )
    Alert.Kind.budget_reached -> {
        val budget = a.budgetedCents ?: 0
        val over = a.amountCents - budget
        Message(
            if (over > 0) "${a.name} is ${formatCents(over)} over budget" else "${a.name} has used its whole budget",
            "${formatCents(a.amountCents)} of ${formatCents(budget)} spent this month.",
        )
    }
    Alert.Kind.bill_due -> {
        val date = a.date?.let(LocalDate::parse) ?: today
        Message("${a.name} (${formatCents(a.amountCents)}) is due ${dueWhen(date, today)}", "Expected ${date.format(SHORT_DAY)}.")
    }
    Alert.Kind.bill_late -> {
        val date = a.date?.let(LocalDate::parse)
        Message("${a.name} looks late", "Expected ${date?.format(SHORT_DAY) ?: "earlier"} (${formatCents(a.amountCents)}); no payment has shown up yet.")
    }
    Alert.Kind.bank_login -> Message("${a.name} needs you to log in again", "Syncing has stopped until you do. Tap to open Accounts.")
    Alert.Kind.sync_complete -> Message("Your accounts synced", syncBody(a.transactionCount ?: 0))
    Alert.Kind.unknown_default_open_api -> null
}

/** "No new transactions.", "1 new transaction posted.", "12 new transactions posted." */
fun syncBody(count: Long): String = when (count) {
    0L -> "No new transactions."
    1L -> "1 new transaction posted. Tap to see it."
    else -> "$count new transactions posted. Tap to see them."
}

/** The monthly report notification for [month] (the month that just ended). */
fun monthlyReportMessage(month: String): Message {
    val name = YearMonth.parse(month).month.getDisplayName(TextStyle.FULL, Locale.US)
    return Message("Your $name report is ready", "See where your money went in ${formatMonth(month)}.")
}

/** The month a report on [today] covers: the one before. */
fun reportMonth(today: LocalDate): String = YearMonth.from(today).minusMonths(1).toString()

/** When the monthly report notification fires: 9:00 on the 1st. */
val REPORT_TIME: LocalTime = LocalTime.of(9, 0)

/** The next 9:00 on the 1st strictly after [now]. */
fun nextReportTime(now: LocalDateTime): LocalDateTime {
    val thisMonth = YearMonth.from(now).atDay(1).atTime(REPORT_TIME)
    return if (now.isBefore(thisMonth)) thisMonth else YearMonth.from(now).plusMonths(1).atDay(1).atTime(REPORT_TIME)
}

/**
 * The alerts to notify now: a known, switched-on kind whose key hasn't been shown.
 * [shown] holds keys already notified.
 */
fun newAlerts(alerts: List<Alert>, shown: Set<String>, enabled: Set<NotifyType>): List<Alert> =
    alerts.filter { a -> a.key !in shown && typeOf(a.kind)?.let { it in enabled } == true }

/** How long a shown key is remembered (so an alert that comes back months later isn't repeated forever). */
const val KEEP_SHOWN_DAYS = 62L

/**
 * Shown keys, stored as "epochDay|key": adds [added] on [today] and drops entries older than
 * [KEEP_SHOWN_DAYS].
 */
fun updateShown(stored: Set<String>, added: Collection<String>, today: LocalDate): Set<String> {
    val cutoff = today.toEpochDay() - KEEP_SHOWN_DAYS
    val kept = stored.filter { it.substringBefore('|').toLongOrNull()?.let { d -> d >= cutoff } == true }
    return (kept + added.map { "${today.toEpochDay()}|$it" }).toSet()
}

fun shownKeys(stored: Set<String>): Set<String> = stored.map { it.substringAfter('|') }.toSet()
