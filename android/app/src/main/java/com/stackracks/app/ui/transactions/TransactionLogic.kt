package com.stackracks.app.ui.transactions

import com.stackracks.api.models.TagRef
import com.stackracks.api.models.Transaction
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

// Mirrors web/src/lib/transactions.ts and tags.ts: filtering what's loaded, and building the
// edit request so only what changed is sent.

const val NAME_MAX = 100
const val NOTES_MAX = 2000
const val TAG_NAME_MAX = 50

/** The category filter: everything, uncategorized only, or one category. */
sealed interface CategoryFilter {
    data object All : CategoryFilter
    data object None : CategoryFilter
    data class Only(val id: Long) : CategoryFilter
}

fun matchesCategory(t: Transaction, filter: CategoryFilter): Boolean = when (filter) {
    CategoryFilter.All -> true
    CategoryFilter.None -> t.category == null
    is CategoryFilter.Only -> t.category?.id == filter.id
}

/** Case-insensitive match on what the owner sees or typed: names, bank text, notes, tag. */
fun matchesSearch(t: Transaction, query: String): Boolean {
    val q = query.trim().lowercase()
    if (q.isEmpty()) return true
    return listOf(t.displayName, t.merchantName, t.name, t.description, t.notes, t.tag?.name)
        .any { it != null && q in it.lowercase() }
}

/** Newest first; ties by id so the order is stable. */
fun newestFirst(list: List<Transaction>): List<Transaction> =
    list.sortedWith(compareByDescending<Transaction> { it.date }.thenByDescending { it.id })

/** What the list shows as the title: the owner's name, else the merchant, else the bank's. */
fun titleOf(t: Transaction): String = t.displayName ?: t.merchantName ?: t.name

/** Spaces collapsed, as the server stores tag names. */
fun cleanTagName(name: String): String = name.trim().split(Regex("\\s+")).filter { it.isNotEmpty() }.joinToString(" ")

/** What the edit form holds. Blank name, notes, or tag clear them. */
data class TransactionDraft(
    val name: String,
    val categoryId: Long?,
    val createRule: Boolean,
    val tag: String,
    val notes: String,
) {
    companion object {
        fun of(t: Transaction) = TransactionDraft(
            name = t.displayName.orEmpty(),
            categoryId = t.category?.id,
            createRule = false,
            tag = t.tag?.name.orEmpty(),
            notes = t.notes.orEmpty(),
        )
    }
}

/**
 * The PATCH body for what changed, or null when nothing did. Like the web form: a category
 * is only set (never cleared) here, and a tag is matched by name ignoring case.
 */
fun updateBody(t: Transaction, d: TransactionDraft): JsonObject? {
    val body = buildJsonObject {
        if (d.categoryId != null && d.categoryId != t.category?.id) {
            put("category_id", JsonPrimitive(d.categoryId))
            if (d.createRule) put("create_rule", JsonPrimitive(true))
        }
        val notes = d.notes.trim().ifEmpty { null }
        if (notes != t.notes) put("notes", notes?.let(::JsonPrimitive) ?: JsonNull)
        val name = d.name.trim().ifEmpty { null }
        if (name != t.displayName) put("display_name", name?.let(::JsonPrimitive) ?: JsonNull)
        when (val change = tagChange(t.tag, d.tag)) {
            TagChange.None -> Unit
            TagChange.Remove -> put("tag_id", JsonNull)
            is TagChange.Set -> put("tag_name", JsonPrimitive(change.name))
        }
    }
    return body.takeIf { it.isNotEmpty() }
}

sealed interface TagChange {
    data object None : TagChange
    data object Remove : TagChange
    data class Set(val name: String) : TagChange
}

/** Unchanged (ignoring case and spaces), removed (cleared), or set by name (the server reuses or creates it). */
fun tagChange(current: TagRef?, typed: String): TagChange {
    val name = cleanTagName(typed)
    if (name.isEmpty()) return if (current != null) TagChange.Remove else TagChange.None
    if (current != null && current.name.equals(name, ignoreCase = true)) return TagChange.None
    return TagChange.Set(name)
}

/** "Bank name" and other bank fields shown under the form, like the web row's details. */
fun bankName(t: Transaction): String = t.merchantName ?: t.description
