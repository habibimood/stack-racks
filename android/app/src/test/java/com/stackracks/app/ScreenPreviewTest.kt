package com.stackracks.app

import android.graphics.Bitmap
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onRoot
import com.stackracks.api.models.AccountType
import com.stackracks.api.models.CategoryTotal
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthBudgetPeriod
import com.stackracks.api.models.MonthBudgetTotals
import com.stackracks.api.models.MonthlyReport
import com.stackracks.api.models.Recurring
import com.stackracks.api.models.ReportTotals
import com.stackracks.api.models.TagRef
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.dashboard.DashboardScreen
import com.stackracks.app.ui.dashboard.DashboardUiState
import com.stackracks.app.ui.theme.StackRacksTheme
import com.stackracks.app.ui.transactions.TransactionsScreen
import com.stackracks.app.ui.transactions.TransactionsUiState
import java.io.File
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * Renders screens with made-up data to PNG files in app/build/previews, to look at the layout
 * without a phone. Not a pass/fail check beyond "it draws".
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(qualifiers = "w400dp-h1600dp-xxhdpi")
class ScreenPreviewTest {
    @get:Rule val compose = createComposeRule()

    private fun save(name: String) {
        val dir = File("build/previews").apply { mkdirs() }
        File(dir, "$name.png").outputStream().use {
            compose.onRoot().captureToImage().asAndroidBitmap().compress(Bitmap.CompressFormat.PNG, 100, it)
        }
    }

    /** The app's Scaffold paints the background; previews need the same. */
    @Composable
    private fun Themed(dark: Boolean, content: @Composable () -> Unit) = StackRacksTheme(dark = dark) {
        Surface(color = MaterialTheme.colorScheme.background, content = content)
    }

    private val food = category(1, "Food & Drink").copy(color = "#f59e0b", icon = "restaurant")
    private val rent = category(2, "Rent").copy(color = "#6366f1", icon = "home")
    private val gas = category(3, "Gas").copy(color = "#ef4444", icon = "local_gas_station")

    private fun dashboard() = DashboardUiState(
        month = "2026-11",
        settings = Load.Ready(settings("Sam")),
        accounts = Load.Ready(listOf(account(1, "Checking", AccountType.checking, 523_410), account(2, "Card", AccountType.credit_card, -84_217))),
        budget = Load.Ready(
            MonthBudget(
                month = "2026-11", alertPercent = 80, period = MonthBudgetPeriod(MonthBudgetPeriod.Status.current, 30, 25), topOver = emptyList(),
                categories = listOf(budgetLine(rent, 150_000, 150_000), budgetLine(food, 48_000, 40_000), budgetLine(gas, 9_000, null)),
                totals = MonthBudgetTotals(budgetedCents = 190_000, spentCents = 207_000, spentInBudgetedCents = 198_000, remainingCents = -8_000, unbudgetedSpendingCents = 9_000, projectedInBudgetedCents = 0),
            ),
        ),
        report = Load.Ready(
            MonthlyReport(
                month = "2026-11", accountId = null, totals = ReportTotals(500_000, 207_000, 293_000, 0, 0, 293_000),
                spendingByCategory = listOf(CategoryTotal(rent, 150_000, 1), CategoryTotal(food, 48_000, 12), CategoryTotal(gas, 9_000, 3)),
                incomeByCategory = emptyList(), accounts = emptyList(), topMerchants = emptyList(), trend = emptyList(),
            ),
        ),
        recurring = Load.Ready(
            Recurring(
                month = "2026-11", today = "2026-11-25", bills = listOf(bill("a", "2026-11-20", "Phone"), bill("b", "2026-12-01", "Streaming")),
                calendar = emptyList(), dismissed = emptyList(), monthlyCents = 3_000, yearlyCents = 36_000, paidCents = 0, dueCents = 3_000,
            ),
        ),
    )

    @Test fun dashboardLight() {
        compose.setContent { Themed(false) { DashboardScreen(dashboard(), PaddingValues(), onRefresh = {}) } }
        save("dashboard-light")
    }

    @Test fun dashboardDark() {
        compose.setContent { Themed(true) { DashboardScreen(dashboard(), PaddingValues(), onRefresh = {}) } }
        save("dashboard-dark")
    }

    @Test fun transactions() {
        val state = TransactionsUiState(
            month = "2026-11",
            transactions = Load.Ready(
                listOf(
                    txn(1, -1_250, "2026-11-24", merchantName = "Corner Cafe", category = food, notes = "Coffee with Sam"),
                    txn(2, 250_000, "2026-11-15", name = "PAYROLL DEPOSIT", category = category(4, "Income", com.stackracks.api.models.CategoryKind.income).copy(icon = "payments")).copy(flow = com.stackracks.api.models.Transaction.Flow.income),
                    txn(3, -4_210, "2026-11-12", merchantName = "Gas Station", category = gas, tag = TagRef(1, "Road Trip")),
                    txn(4, 1_999, "2026-11-10", merchantName = "Shoe Store", category = food),
                ),
            ),
            categories = listOf(food, rent, gas),
            accountNames = mapOf(1L to "Checking ••0000"),
        )
        compose.setContent {
            Themed(false) {
                TransactionsScreen(state, PaddingValues(), com.stackracks.app.ui.transactions.TransactionsActions())
            }
        }
        save("transactions-light")
    }

    private fun reports(view: com.stackracks.api.models.ReportView) = com.stackracks.app.ui.reports.ReportsUiState(
        month = "2026-11",
        savedView = com.stackracks.api.models.ReportView.pie,
        chosenView = view,
        report = dashboard().report,
        budget = (dashboard().budget as Load.Ready).value,
    )

    @Test fun reportsPie() {
        compose.setContent { Themed(false) { com.stackracks.app.ui.reports.ReportsScreen(reports(com.stackracks.api.models.ReportView.pie), PaddingValues(), null) } }
        save("reports-pie")
    }

    @Test fun reportsTreemapDark() {
        compose.setContent { Themed(true) { com.stackracks.app.ui.reports.ReportsScreen(reports(com.stackracks.api.models.ReportView.treemap), PaddingValues(), null) } }
        save("reports-treemap-dark")
    }

    @Test fun goals() {
        val data = com.stackracks.api.models.Goals(
            month = "2026-11", balanceCents = 640_000,
            accounts = listOf(com.stackracks.api.models.SavingsAccount(5, "High-yield savings", 640_000, null)),
            goals = listOf(
                com.stackracks.api.models.Goal(1, "Emergency fund", 1_000_000, "2027-06", 1, null, 640_000, 360_000, 50_000, "2027-05", true),
                com.stackracks.api.models.Goal(2, "Trip", 300_000, null, 2, null, 0, 300_000, null, null, null),
            ),
            completed = listOf(com.stackracks.api.models.Goal(3, "Laptop", 150_000, null, 3, "2026-09-12T00:00:00Z", 150_000, 0, null, null, null)),
            thisMonth = com.stackracks.api.models.SavingsFlow("2026-11", 60_000, 20_000, 1_200, 40_000),
            history = listOf("2026-06" to 50_000L, "2026-07" to 30_000L, "2026-08" to -20_000L, "2026-09" to 45_000L, "2026-10" to 60_000L, "2026-11" to 40_000L)
                .map { (m, c) -> com.stackracks.api.models.SavingsFlow(m, maxOf(c, 0), maxOf(-c, 0), 0, c) },
            averageContributionCents = 28_333, neededThisMonthCents = 50_000,
        )
        compose.setContent { Themed(false) { com.stackracks.app.ui.goals.GoalsScreen(com.stackracks.app.ui.goals.GoalsUiState(goals = Load.Ready(data)), PaddingValues(), null) } }
        save("goals-light")
    }

    @Test fun budget() {
        val state = com.stackracks.app.ui.budget.BudgetUiState(
            month = "2026-11", today = "2026-11",
            budget = dashboard().budget, report = dashboard().report,
            history = Load.Ready(emptyList()), trend = dashboard().report,
        )
        compose.setContent { Themed(false) { com.stackracks.app.ui.budget.BudgetScreen(state, PaddingValues(), com.stackracks.app.ui.budget.BudgetActions(null)) } }
        save("budget-light")
    }

    @Test fun recurring() {
        val e = com.stackracks.api.models.BillEntry.Kind.bill
        val data = com.stackracks.api.models.Recurring(
            month = "2026-11", today = "2026-11-25",
            bills = listOf(bill("a", "2026-11-20", "Phone"), bill("b", "2026-12-01", "Streaming")),
            calendar = listOf(
                com.stackracks.api.models.BillEntry("2026-11-03", e, "b", "Streaming", 1_500, com.stackracks.api.models.BillEntry.Status.paid),
                com.stackracks.api.models.BillEntry("2026-11-14", com.stackracks.api.models.BillEntry.Kind.paycheck, "p", "Payroll", 250_000, com.stackracks.api.models.BillEntry.Status.paid),
                com.stackracks.api.models.BillEntry("2026-11-20", e, "a", "Phone", 1_500, com.stackracks.api.models.BillEntry.Status.late),
                com.stackracks.api.models.BillEntry("2026-11-28", com.stackracks.api.models.BillEntry.Kind.paycheck, "p", "Payroll", 250_000, com.stackracks.api.models.BillEntry.Status.due),
            ),
            dismissed = emptyList(), monthlyCents = 3_000, yearlyCents = 36_000, paidCents = 1_500, dueCents = 1_500,
        )
        val state = com.stackracks.app.ui.budget.RecurringUiState("2026-11", "2026-11", Load.Ready(data), ticked = setOf("a"))
        compose.setContent { Themed(false) { com.stackracks.app.ui.budget.RecurringScreen(state, PaddingValues(), null) } }
        save("recurring-light")
    }

    @Test fun chrome() {
        compose.setContent {
            androidx.compose.foundation.layout.Column {
                Themed(false) {
                    androidx.compose.foundation.layout.Column {
                        com.stackracks.app.ui.components.PageHeader("Home", leading = { com.stackracks.app.ui.components.InitialAvatar("Sam") {} })
                        com.stackracks.app.ui.components.FloatingNavBar(com.stackracks.app.ui.TABS, selected = "home", onSelect = {})
                    }
                }
                Themed(true) {
                    androidx.compose.foundation.layout.Column {
                        com.stackracks.app.ui.components.PageHeader("Transactions", leading = { com.stackracks.app.ui.components.InitialAvatar(null) {} })
                        com.stackracks.app.ui.components.FloatingNavBar(com.stackracks.app.ui.TABS, selected = "transactions", onSelect = {})
                    }
                }
                Themed(true) {
                    com.stackracks.app.ui.login.LoginScreen(com.stackracks.app.ui.login.LoginUiState(serverUrl = "http://127.0.0.1:8080", password = "x", error = "Error: Incorrect password"), {}, {}, {})
                }
            }
        }
        save("chrome-and-login")
    }

    @Test fun unlock() {
        compose.setContent {
            Themed(true) { com.stackracks.app.ui.login.UnlockScreen(com.stackracks.app.ui.GateState(error = "Error: Server is either turned off or unreachable"), {}, {}) }
        }
        save("unlock-dark")
    }
}
