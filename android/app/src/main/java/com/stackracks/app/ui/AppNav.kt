package com.stackracks.app.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.navigation.NavController
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.stackracks.api.models.Settings
import com.stackracks.app.server.AuthRepository
import com.stackracks.app.server.SessionState
import com.stackracks.app.server.SessionStore
import com.stackracks.app.server.SettingsRepository
import com.stackracks.app.ui.budget.BudgetRoute
import com.stackracks.app.ui.budget.BuilderRoute
import com.stackracks.app.ui.budget.RecurringRoute
import com.stackracks.app.ui.components.BackButton
import com.stackracks.app.ui.components.FloatingNavBar
import com.stackracks.app.ui.components.InitialAvatar
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.NavItem
import com.stackracks.app.ui.components.PageHeader
import com.stackracks.app.ui.dashboard.DashboardRoute
import com.stackracks.app.ui.dashboard.HomeLink
import com.stackracks.app.ui.goals.GoalsRoute
import com.stackracks.app.ui.login.LoginRoute
import com.stackracks.app.ui.reports.ReportLink
import com.stackracks.app.ui.reports.ReportsRoute
import com.stackracks.app.ui.settings.AccountsRoute
import com.stackracks.app.ui.settings.CategoriesRoute
import com.stackracks.app.ui.settings.CategoryKindRoute
import com.stackracks.app.ui.settings.ProfileRoute
import com.stackracks.app.ui.settings.RulesRoute
import com.stackracks.app.ui.settings.TagsRoute
import com.stackracks.app.ui.settings.SettingsScreen
import com.stackracks.app.ui.transactions.TransactionsRoute
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

@HiltViewModel
class AppViewModel @Inject constructor(
    session: SessionStore,
    private val auth: AuthRepository,
    private val settingsRepo: SettingsRepository,
    val reportLink: ReportLink,
) : ViewModel() {
    val session: StateFlow<SessionState> = session.state
    val settings: StateFlow<Settings?> = settingsRepo.settings

    /** Loads the settings for the header's initial; a failure just shows the person icon. */
    fun loadSettings() {
        viewModelScope.launch { runCatching { settingsRepo.load() } }
    }

    fun signedOut() = settingsRepo.clear()

    fun logout() {
        viewModelScope.launch { auth.logout() }
    }
}

object Routes {
    const val BUDGET = "budget"
    const val GOALS = "goals"
    const val HOME = "home"
    const val TRANSACTIONS = "transactions"
    const val REPORTS = "reports"
    const val BUDGET_BUILDER = "budget/builder"
    const val RECURRING = "budget/recurring"
    const val SETTINGS = "settings"
    const val PROFILE = "settings/profile"
    const val ACCOUNTS = "settings/accounts"
    const val CATEGORIES = "settings/categories"
    const val CATEGORY_KIND = "settings/categories/{kind}"
    const val RULES = "settings/rules"
    const val TAGS = "settings/tags"

    fun categoryKind(kind: String) = "settings/categories/$kind"
}

/** The nav bar, left to right (owner, 2026-11-26). */
val TABS = listOf(
    NavItem(Routes.BUDGET, "Budget", "account_balance_wallet"),
    NavItem(Routes.GOALS, "Goals", "savings"),
    NavItem(Routes.HOME, "Home", "home"),
    NavItem(Routes.TRANSACTIONS, "Transactions", "receipt_long"),
    NavItem(Routes.REPORTS, "Reports", "pie_chart"),
)

/** The header for a page: its nav-bar name, or the sub-page's own name. */
fun titleFor(route: String?, kind: String? = null): String = when (route) {
    Routes.BUDGET_BUILDER -> "Budget builder"
    Routes.RECURRING -> "Recurring"
    Routes.SETTINGS -> "Settings"
    Routes.PROFILE -> "Profile"
    Routes.ACCOUNTS -> "Accounts"
    Routes.CATEGORIES -> "Categories"
    Routes.CATEGORY_KIND -> when (kind) {
        "income" -> "Income"
        "transfer" -> "Transfers"
        else -> "Expenses"
    }
    Routes.RULES -> "Rules"
    Routes.TAGS -> "Tags"
    else -> TABS.firstOrNull { it.route == route }?.label ?: "Home"
}

/** Login until there's a session; then the signed-in app. Signing out drops all loaded data. */
@Composable
fun StackRacksApp(viewModel: AppViewModel = hiltViewModel()) {
    val session by viewModel.session.collectAsStateWithLifecycle()
    val settings by viewModel.settings.collectAsStateWithLifecycle()
    LaunchedEffect(session.signedIn) {
        if (session.signedIn) viewModel.loadSettings() else viewModel.signedOut()
    }
    when {
        !session.loaded -> Box(Modifier.fillMaxSize()) { LoadingState() }
        !session.signedIn -> LoginRoute()
        else -> SignedIn(name = settings?.displayName, reportLink = viewModel.reportLink, onLogout = viewModel::logout)
    }
}

@Composable
private fun SignedIn(name: String?, reportLink: ReportLink, onLogout: () -> Unit) {
    val nav = rememberNavController()
    val entry by nav.currentBackStackEntryAsState()
    val route = entry?.destination?.route
    val isTab = route == null || TABS.any { it.route == route }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = {
            PageHeader(
                title = titleFor(route, entry?.arguments?.getString("kind")),
                leading = {
                    if (isTab) InitialAvatar(name) { nav.navigate(Routes.SETTINGS) }
                    else BackButton { nav.popBackStack() }
                },
            )
        },
        bottomBar = {
            if (isTab) FloatingNavBar(TABS, selected = route ?: Routes.HOME, onSelect = { nav.switchTab(it.route) })
        },
    ) { padding ->
        NavHost(nav, startDestination = Routes.HOME) {
            composable(Routes.BUDGET) { entry ->
                // The builder sets this on save, so the month shows the new budgets.
                val changed by entry.savedStateHandle.getStateFlow(BUDGETS_CHANGED, false).collectAsStateWithLifecycle()
                BudgetRoute(
                    changed = changed,
                    onChangedSeen = { entry.savedStateHandle[BUDGETS_CHANGED] = false },
                    contentPadding = 
                    padding,
                    onBuilder = { nav.navigate(Routes.BUDGET_BUILDER) },
                    onRecurring = { nav.navigate(Routes.RECURRING) },
                    onGoals = { nav.switchTab(Routes.GOALS) },
                )
            }
            composable(Routes.BUDGET_BUILDER) {
                BuilderRoute(padding, onDone = { saved ->
                    if (saved) nav.previousBackStackEntry?.savedStateHandle?.set(BUDGETS_CHANGED, true)
                    nav.popBackStack()
                })
            }
            composable(Routes.GOALS) { GoalsRoute(padding) }
            composable(Routes.HOME) {
                DashboardRoute(padding, onOpen = { link ->
                    when (link) {
                        HomeLink.Budget -> nav.switchTab(Routes.BUDGET)
                        HomeLink.Reports -> nav.switchTab(Routes.REPORTS)
                        HomeLink.Recurring -> nav.navigate(Routes.RECURRING)
                    }
                })
            }
            composable(Routes.TRANSACTIONS) { TransactionsRoute(padding) }
            composable(Routes.REPORTS) { ReportsRoute(padding) }
            composable(Routes.RECURRING) { RecurringRoute(padding) }
            composable(Routes.SETTINGS) {
                SettingsScreen(
                    padding,
                    onProfile = { nav.navigate(Routes.PROFILE) },
                    onAccounts = { nav.navigate(Routes.ACCOUNTS) },
                    onCategories = { nav.navigate(Routes.CATEGORIES) },
                    onTags = { nav.navigate(Routes.TAGS) },
                    onRules = { nav.navigate(Routes.RULES) },
                    onLogout = onLogout,
                )
            }
            composable(Routes.PROFILE) { ProfileRoute(padding) }
            composable(Routes.ACCOUNTS) { AccountsRoute(padding) }
            composable(Routes.CATEGORIES) { CategoriesRoute(padding, onKind = { nav.navigate(Routes.categoryKind(it)) }) }
            composable(Routes.CATEGORY_KIND) { entry -> CategoryKindRoute(padding, entry.arguments?.getString("kind")) }
            composable(Routes.TAGS) {
                TagsRoute(padding, onOpenReport = { tag ->
                    reportLink.openTag(tag.id)
                    nav.switchTab(Routes.REPORTS)
                })
            }
            composable(Routes.RULES) { RulesRoute(padding) }
        }
    }
}

private const val BUDGETS_CHANGED = "budgets_changed"

/** Switches pages from the nav bar, keeping each page's scroll and state. */
fun NavController.switchTab(route: String) = navigate(route) {
    popUpTo(graph.findStartDestination().id) { saveState = true }
    launchSingleTop = true
    restoreState = true
}
