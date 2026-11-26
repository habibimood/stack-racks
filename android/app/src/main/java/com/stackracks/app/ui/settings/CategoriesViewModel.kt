package com.stackracks.app.ui.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Category
import com.stackracks.api.models.CategoryCreate
import com.stackracks.api.models.CategoryKind
import com.stackracks.api.models.CategoryUpdate
import com.stackracks.app.server.CategoryRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.DEFAULT_ICON
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

const val CATEGORY_NAME_MAX = 50

data class KindInfo(val kind: CategoryKind, val route: String, val title: String, val label: String, val description: String, val hint: String, val icon: String)

/** The three kinds, as Settings, Categories lists them (web categories.tsx). */
val KINDS = listOf(
    KindInfo(CategoryKind.expense, "expense", "Expenses", "Expense", "Count as spending in reports and budgets.", "Counts as spending and can have a budget.", "shopping_cart"),
    KindInfo(CategoryKind.income, "income", "Income", "Income", "Count as income.", "Counts as income.", "payments"),
    KindInfo(
        CategoryKind.transfer, "transfer", "Transfers", "Transfer",
        "Moves between your linked accounts don't count. Payments to unlinked cards and money sent to people count as spending.",
        "Moves between your linked accounts; not counted.", "swap_horiz",
    ),
)

fun kindInfo(route: String?) = KINDS.firstOrNull { it.route == route } ?: KINDS[0]

/** Creating ([category] null) or editing a category. A null [color] lets the server pick one. */
data class CategoryForm(
    val category: Category?,
    val name: String,
    val kind: CategoryKind,
    val color: String?,
    val icon: String,
    val saving: Boolean = false,
    val error: String? = null,
) {
    val builtIn: Boolean get() = category != null && !category.custom
    val trimmed: String get() = name.trim()

    companion object {
        fun new(kind: CategoryKind) = CategoryForm(null, "", kind, null, DEFAULT_ICON)
        fun of(c: Category) = CategoryForm(c, c.name, c.kind, c.color, c.icon)
    }
}

/** What to send for an edit, or null when nothing changed. */
fun categoryUpdate(f: CategoryForm): CategoryUpdate? {
    val c = f.category ?: return null
    val u = CategoryUpdate(
        name = f.trimmed.takeIf { it != c.name },
        kind = f.kind.takeIf { it != c.kind },
        color = f.color?.takeIf { it != c.color },
        icon = f.icon.takeIf { it != c.icon },
    )
    return u.takeIf { it != CategoryUpdate() }
}

data class CategoryDelete(val category: Category, val saving: Boolean = false, val error: String? = null)

data class CategoriesUiState(
    val categories: Load<List<Category>> = Load.Loading,
    val form: CategoryForm? = null,
    val deleting: CategoryDelete? = null,
    /** The row whose color or icon is being picked. */
    val colorFor: Category? = null,
    val iconFor: Category? = null,
    val saving: Long? = null,
    val error: String? = null,
) {
    fun of(kind: CategoryKind): List<Category> = (categories as? Load.Ready)?.value.orEmpty().filter { it.kind == kind }
}

@HiltViewModel
class CategoriesViewModel @Inject constructor(private val repo: CategoryRepository) : ViewModel() {
    private val _state = MutableStateFlow(CategoriesUiState())
    val state: StateFlow<CategoriesUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        viewModelScope.launch {
            val r = try {
                Load.Ready(repo.categories())
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(e.userMessage())
            }
            _state.update { if (r is Load.Failed && it.categories is Load.Ready) it else it.copy(categories = r) }
        }
    }

    fun retry() {
        _state.update { it.copy(categories = Load.Loading) }
        load()
    }

    private fun replace(updated: Category) = _state.update { s ->
        s.copy(categories = (s.categories as? Load.Ready)?.value?.map { if (it.id == updated.id) updated else it }?.let { Load.Ready(it) } ?: s.categories)
    }

    // Color and icon straight from a row

    fun pickColor(c: Category?) = _state.update { it.copy(colorFor = c) }
    fun pickIcon(c: Category?) = _state.update { it.copy(iconFor = c) }

    fun setColor(color: String) {
        val c = _state.value.colorFor ?: return
        _state.update { it.copy(colorFor = null) }
        if (!color.equals(c.color, ignoreCase = true)) quickUpdate(c, CategoryUpdate(color = color.lowercase()))
    }

    fun setIcon(icon: String) {
        val c = _state.value.iconFor ?: return
        _state.update { it.copy(iconFor = null) }
        if (icon != c.icon) quickUpdate(c, CategoryUpdate(icon = icon))
    }

    private fun quickUpdate(c: Category, change: CategoryUpdate) {
        _state.update { it.copy(saving = c.id, error = null) }
        viewModelScope.launch {
            try {
                replace(repo.update(c.id, change))
                _state.update { it.copy(saving = null) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(saving = null, error = e.userMessage()) }
            }
        }
    }

    // The form

    fun startNew(kind: CategoryKind) = _state.update { it.copy(form = CategoryForm.new(kind)) }
    fun startEdit(c: Category) = _state.update { it.copy(form = CategoryForm.of(c)) }
    fun updateForm(change: (CategoryForm) -> CategoryForm) = _state.update { s -> s.copy(form = s.form?.let { change(it).copy(error = null) }) }
    fun cancelForm() = _state.update { if (it.form?.saving == true) it else it.copy(form = null) }

    fun saveForm() {
        val f = _state.value.form ?: return
        if (f.saving || f.trimmed.isEmpty()) return
        val c = f.category
        if (c != null && categoryUpdate(f) == null) return _state.update { it.copy(form = null) }
        _state.update { it.copy(form = f.copy(saving = true)) }
        viewModelScope.launch {
            try {
                if (c == null) {
                    repo.create(CategoryCreate(f.trimmed, f.kind, f.color, icon = f.icon.takeIf { it != DEFAULT_ICON }))
                } else {
                    repo.update(c.id, categoryUpdate(f)!!)
                }
                _state.update { it.copy(form = null) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(form = s.form?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    // Delete (custom categories only; the server refuses one still in use)

    fun askDelete(c: Category) = _state.update { it.copy(deleting = CategoryDelete(c)) }
    fun cancelDelete() = _state.update { if (it.deleting?.saving == true) it else it.copy(deleting = null) }

    fun confirmDelete() {
        val d = _state.value.deleting ?: return
        if (d.saving) return
        _state.update { it.copy(deleting = d.copy(saving = true)) }
        viewModelScope.launch {
            try {
                repo.delete(d.category.id)
                _state.update { it.copy(deleting = null) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(deleting = s.deleting?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }
}
