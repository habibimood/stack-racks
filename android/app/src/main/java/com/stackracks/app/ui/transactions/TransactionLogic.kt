package com.stackracks.app.ui.transactions

import com.stackracks.api.models.TagRef
import com.stackracks.api.models.Transaction
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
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
    /** What money received from a person pays back (see [canBePayback]). */
    val payback: PaybackMode = PaybackMode.None,
    val paybackFor: Long? = null,
) {
    /** A tag payback needs the tag that is being saved. */
    val paybackBlocked: Boolean get() = payback == PaybackMode.Tag && cleanTagName(tag).isEmpty()

    companion object {
        fun of(t: Transaction) = TransactionDraft(
            name = t.displayName.orEmpty(),
            categoryId = t.category?.id,
            createRule = false,
            tag = t.tag?.name.orEmpty(),
            notes = t.notes.orEmpty(),
            payback = paybackMode(t),
            paybackFor = t.payback?.forTransaction?.id,
        )
    }
}

enum class PaybackMode { None, Purchase, Tag }

/**
 * Money received from a person, which can be marked as paying back a purchase or its tag (the
 * server checks again). A payback that doesn't apply right now stays editable so it can be ended.
 */
fun canBePayback(t: Transaction): Boolean =
    t.amountCents > 0 && (t.flow == Transaction.Flow.transfer_external || t.flow == Transaction.Flow.payback || t.payback != null)

/** One of the copies a monthly report's category list gets of a tag payback. */
fun isPaybackPart(t: Transaction): Boolean = t.payback != null && t.flow == Transaction.Flow.spending

fun paybackMode(t: Transaction): PaybackMode = when {
    t.payback?.forTransaction != null -> PaybackMode.Purchase
    t.payback?.tag == true -> PaybackMode.Tag
    else -> PaybackMode.None
}

/** "$900.00 · $600.00 paid back · your share $300.00" for a purchase others paid back. */
fun paidBackSummary(t: Transaction): String? {
    if (t.paidBackCents == 0L) return null
    return "${formatCents(-t.amountCents)} · ${formatCents(t.paidBackCents)} paid back · your share ${formatCents(-(t.amountCents + t.paidBackCents))}"
}

/** What a payback pays back, e.g. "$250.00 of Hilton (Tue, Nov 10) · $150.00 kept as received". */
fun paybackSummary(t: Transaction): String? {
    val p = t.payback ?: return null
    val what = p.forTransaction?.let { "${it.name} (${formatDay(it.date)})" } ?: "the tag ${t.tag?.name.orEmpty()}".trim()
    if (p.appliedCents == 0L) return "For $what · not counted right now"
    val kept = if (t.countedCents > 0) " · ${formatCents(t.countedCents)} kept as received" else ""
    return "${formatCents(p.appliedCents)} of $what$kept"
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
        if (canBePayback(t)) {
            val current = paybackMode(t)
            when (d.payback) {
                PaybackMode.None -> when (current) {
                    PaybackMode.Purchase -> put("payback_for_id", JsonNull)
                    PaybackMode.Tag -> put("payback_tag", JsonPrimitive(false))
                    PaybackMode.None -> Unit
                }
                // Nothing is sent until a purchase is picked.
                PaybackMode.Purchase -> if (d.paybackFor != null && d.paybackFor != t.payback?.forTransaction?.id) {
                    put("payback_for_id", JsonPrimitive(d.paybackFor))
                }
                PaybackMode.Tag -> if (current != PaybackMode.Tag) put("payback_tag", JsonPrimitive(true))
            }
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

/** The tag filter: everything, untagged only, or one tag. */
sealed interface TagFilter {
    data object All : TagFilter
    data object None : TagFilter
    data class Only(val id: Long) : TagFilter
}

fun matchesTag(t: Transaction, filter: TagFilter): Boolean = when (filter) {
    TagFilter.All -> true
    TagFilter.None -> t.tag == null
    is TagFilter.Only -> t.tag?.id == filter.id
}

/** The web's sort options. "Expensive" is money out; money in costs least. */
enum class TransactionSort(val label: String) {
    Newest("Newest first"),
    Oldest("Oldest first"),
    CostDesc("Most expensive first"),
    CostAsc("Least expensive first"),
}

private val byDate = compareByDescending<Transaction> { it.date }.thenByDescending { it.id }

/** Ties fall back to newest first, then id, so the order is stable (like web sortTransactions). */
fun sortTransactions(list: List<Transaction>, sort: TransactionSort): List<Transaction> = when (sort) {
    TransactionSort.Newest -> list.sortedWith(byDate)
    TransactionSort.Oldest -> list.sortedWith(byDate.reversed())
    TransactionSort.CostDesc -> list.sortedWith(compareBy<Transaction> { it.amountCents }.then(byDate))
    TransactionSort.CostAsc -> list.sortedWith(compareByDescending<Transaction> { it.amountCents }.then(byDate))
}

/** countLabel(1) == "1 transaction" */
fun countLabel(n: Int, one: String = "transaction", many: String = one + "s"): String = "$n ${if (n == 1) one else many}"

/** A change to many transactions at once. */
sealed interface BulkChange {
    data class Category(val id: Long, val name: String) : BulkChange
    /** Blank [name] removes the tag. */
    data class Tag(val name: String) : BulkChange
    data object Hide : BulkChange
}

/** What a bulk change will do, for its confirmation (web bulkSummary). */
fun bulkSummary(selected: List<Transaction>, change: BulkChange): String {
    val n = countLabel(selected.size)
    return when (change) {
        is BulkChange.Category -> {
            val other = selected.count { it.category?.id != change.id }
            val moving = if (other == selected.size) "" else " ${countLabel(other)} will change; the rest are already there."
            "Put $n in ${change.name}?$moving"
        }
        is BulkChange.Tag -> {
            val name = cleanTagName(change.name)
            if (name.isEmpty()) {
                val tagged = selected.count { it.tag != null }
                "Remove the tag from $n?" + if (tagged == selected.size) "" else " ${countLabel(tagged)} have one."
            } else {
                val retag = selected.count { it.tag != null && !it.tag!!.name.equals(name, ignoreCase = true) }
                "Tag $n “$name”?" + if (retag > 0) " ${countLabel(retag)} will lose another tag." else ""
            }
        }
        BulkChange.Hide -> "Hide $n? Hidden transactions don't count in reports or budgets."
    }
}

/** The POST /transactions/bulk body (hand-built: removing a tag needs an explicit null). */
fun bulkBody(ids: List<Long>, change: BulkChange): JsonObject = buildJsonObject {
    put("transaction_ids", kotlinx.serialization.json.JsonArray(ids.map(::JsonPrimitive)))
    when (change) {
        is BulkChange.Category -> put("category_id", JsonPrimitive(change.id))
        is BulkChange.Tag -> {
            val name = cleanTagName(change.name)
            if (name.isEmpty()) put("tag_id", JsonNull) else put("tag_name", JsonPrimitive(name))
        }
        BulkChange.Hide -> put("hidden", JsonPrimitive(true))
    }
}
