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
import com.stackracks.app.server.ApiException
import com.stackracks.app.server.AuthRepository
import com.stackracks.app.server.PasswordVault
import com.stackracks.app.server.PendingEnrollment
import com.stackracks.app.server.UnlockResult
import com.stackracks.app.server.userMessage
import com.stackracks.app.server.SessionState
import com.stackracks.app.server.SessionStore
import com.stackracks.app.server.SettingsRepository
import com.stackracks.app.ui.budget.BudgetRoute
import com.stackracks.app.ui.budget.BuilderRoute
import com.stackracks.app.ui.budget.RecurringRoute
import com.stackracks.app.ui.components.BackButton
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.FloatingNavBar
import com.stackracks.app.ui.components.InitialAvatar
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.NavItem
import com.stackracks.app.ui.components.PageHeader
import com.stackracks.app.ui.dashboard.DashboardRoute
import com.stackracks.app.ui.dashboard.HomeLink
import com.stackracks.app.ui.goals.GoalsRoute
import com.stackracks.app.ui.login.LoginRoute
import com.stackracks.app.ui.login.LoginViewModel
import com.stackracks.app.ui.login.UnlockScreen
import com.stackracks.app.ui.reports.ReportLink
import com.stackracks.app.ui.reports.ReportsRoute
import com.stackracks.app.ui.settings.AccountsRoute
import com.stackracks.app.ui.settings.CategoriesRoute
import com.stackracks.app.ui.settings.CategoryKindRoute
import com.stackracks.app.ui.settings.ProfileRoute
import com.stackracks.app.ui.settings.RulesRoute
import com.stackracks.app.ui.settings.TagsRoute
import com.stackracks.app.notify.NotificationEffects
import com.stackracks.app.notify.OpenTarget
import com.stackracks.app.ui.settings.SettingsScreen
import com.stackracks.app.ui.transactions.TransactionsRoute
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * The fingerprint gate (step 7a). [locked] is true from app start until the owner unlocks with a
 * fingerprint (or logs in with the password); it isn't set again until the app starts over.
 */
data class GateState(
    val locked: Boolean = true,
    /** The owner chose to type the password instead. */
    val usePassword: Boolean = false,
    val unlocking: Boolean = false,
    val error: String? = null,
    /** Shown on the login screen, e.g. why the saved password is gone. */
    val notice: String? = null,
)

@HiltViewModel
class AppViewModel @Inject constructor(
    private val sessionStore: SessionStore,
    private val auth: AuthRepository,
    private val settingsRepo: SettingsRepository,
    private val vault: PasswordVault,
    private val pending: PendingEnrollment,
    val reportLink: ReportLink,
) : ViewModel() {
    val session: StateFlow<SessionState> = sessionStore.state
    val settings: StateFlow<Settings?> = settingsRepo.settings
    val saved: StateFlow<Boolean?> = vault.saved

    /** A password typed at login that could be saved for fingerprint sign-in. */
    val offer: StateFlow<Boolean> = pending.password.map { it != null }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

    private val _gate = MutableStateFlow(GateState())
    val gate: StateFlow<GateState> = _gate.asStateFlow()

    /** Loads the settings for the header's initial; a failure just shows the person icon. */
    fun loadSettings() {
        viewModelScope.launch { runCatching { settingsRepo.load() } }
    }

    fun signedOut() = settingsRepo.clear()

    /** Logging out also forgets the saved password: the next login needs it typed. */
    fun logout() {
        pending.take()
        _gate.update { GateState(locked = false) }
        viewModelScope.launch {
            vault.clear()
            auth.logout()
        }
    }

    /**
     * Signs out every device. The server has to hear it (unlike a plain logout), so a failure
     * is reported and this phone stays signed in.
     */
    suspend fun logoutEverywhere(): String? = try {
        auth.logoutAll()
        pending.take()
        vault.clear()
        _gate.update { GateState(locked = false) }
        null
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        e.userMessage()
    }

    /** Asks for a fingerprint, then opens the app (logging in again if the session ended). */
    fun unlock() {
        if (_gate.value.unlocking) return
        _gate.update { it.copy(unlocking = true, error = null) }
        viewModelScope.launch {
            when (val r = vault.unlock()) {
                is UnlockResult.Unlocked -> signInWith(r.password)
                UnlockResult.Cancelled -> _gate.update { it.copy(unlocking = false) }
                UnlockResult.Invalidated -> _gate.update {
                    it.copy(unlocking = false, usePassword = true, notice = "The fingerprints or faces on this phone changed, so log in with your password.")
                }
                is UnlockResult.Failed -> _gate.update { it.copy(unlocking = false, error = r.message) }
            }
        }
    }

    private suspend fun signInWith(password: String) {
        if (sessionStore.current.signedIn) {
            _gate.update { it.copy(locked = false, unlocking = false) }
            return
        }
        try {
            auth.login(sessionStore.current.serverUrl, password)
            _gate.update { it.copy(locked = false, unlocking = false) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: ApiException) {
            if (e.status == 401) {
                vault.clear()
                _gate.update { it.copy(unlocking = false, usePassword = true, notice = "Your password changed. Log in with the new one.") }
            } else {
                _gate.update { it.copy(unlocking = false, error = "Error: " + e.userMessage()) }
            }
        } catch (e: IOException) {
            _gate.update { it.copy(unlocking = false, error = LoginViewModel.UNREACHABLE) }
        }
    }

    fun usePassword() = _gate.update { it.copy(usePassword = true, error = null) }

    /** Saves the typed password behind a fingerprint check. */
    fun acceptOffer() {
        val password = pending.take() ?: return
        viewModelScope.launch {
            if (vault.save(password)) _gate.update { GateState(locked = false) }
        }
    }

    fun declineOffer() {
        pending.take()
    }

    /** A typed login opens the app; the lock only applies from the next start. */
    fun loggedInWithPassword() = _gate.update { it.copy(locked = false, notice = null) }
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
    val saved by viewModel.saved.collectAsStateWithLifecycle()
    val gate by viewModel.gate.collectAsStateWithLifecycle()
    val offer by viewModel.offer.collectAsStateWithLifecycle()
    LaunchedEffect(session.signedIn) {
        if (session.signedIn) viewModel.loadSettings() else viewModel.signedOut()
    }
    LaunchedEffect(offer) { if (offer) viewModel.loggedInWithPassword() }
    when {
        !session.loaded || saved == null -> Box(Modifier.fillMaxSize()) { LoadingState() }
        saved == true && !gate.usePassword && (gate.locked || !session.signedIn) ->
            UnlockScreen(gate, onUnlock = viewModel::unlock, onUsePassword = viewModel::usePassword)
        !session.signedIn -> LoginRoute(notice = gate.notice)
        else -> {
            SignedIn(name = settings?.displayName, reportLink = viewModel.reportLink, canAskNotifications = !offer, onLogout = viewModel::logout, onLogoutEverywhere = viewModel::logoutEverywhere)
            if (offer) {
                ConfirmDialog(
                    title = "Sign in with your fingerprint next time?",
                    text = "Your password is saved on this phone, locked by your fingerprint, face, or screen lock. Logging out deletes it.",
                    confirmLabel = "Turn on",
                    destructive = false,
                    onConfirm = viewModel::acceptOffer,
                    onDismiss = viewModel::declineOffer,
                )
            }
        }
    }
}

@Composable
private fun SignedIn(name: String?, reportLink: ReportLink, canAskNotifications: Boolean, onLogout: () -> Unit, onLogoutEverywhere: suspend () -> String?) {
    val nav = rememberNavController()
    NotificationEffects(canAskNotifications, onOpen = { open ->
        when (open.target) {
            OpenTarget.Reports -> {
                open.month?.let(reportLink::openMonth)
                nav.switchTab(Routes.REPORTS)
            }
            OpenTarget.Budget -> nav.switchTab(Routes.BUDGET)
            OpenTarget.Recurring -> nav.navigate(Routes.RECURRING) { launchSingleTop = true }
            OpenTarget.Accounts -> nav.navigate(Routes.ACCOUNTS) { launchSingleTop = true }
            OpenTarget.Transactions -> nav.switchTab(Routes.TRANSACTIONS)
        }
    })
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
                    onLogoutEverywhere = onLogoutEverywhere,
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
