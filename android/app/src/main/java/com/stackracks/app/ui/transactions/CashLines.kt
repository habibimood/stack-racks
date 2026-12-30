package com.stackracks.app.ui.transactions

import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.CashEntryCreate
import com.stackracks.api.models.Transaction
import com.stackracks.app.money.centsToInput
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.parseDollars
import com.stackracks.app.server.FinanceRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

// Cash lines (issue #62): the cash spending on a withdrawal from checking or savings, each line in
// its own expense category. The server decides which withdrawals take lines (cashWithdrawal) and
// how much counts; lines count in the withdrawal's month. Each change saves right away, apart
// from the transaction's Save button.

/** A report's copy of a withdrawal that stands for one of its cash lines. */
fun isCashLinePart(t: Transaction): Boolean = t.cashLine != null

/** "$200.00 · $140.00 accounted for · $60.00 left" for a withdrawal with cash lines. */
fun cashSummary(t: Transaction): String? {
    if (t.cashLinesCents == 0L) return null
    return "${formatCents(-t.amountCents)} · ${formatCents(t.cashLinesCents)} accounted for · ${formatCents(maxOf(-t.countedCents, 0))} left"
}

/** How much more cash spending the withdrawal can take, given its lines. */
fun cashRoom(t: Transaction, lines: List<CashEntry>): Long = -(t.amountCents + t.paidBackCents) - lines.sumOf { it.amountCents }

/** The cash line form, as typed. */
data class CashLineDraft(val amount: String, val date: String, val description: String, val categoryId: Long?) {
    val cents: Long? get() = parseDollars(amount)

    /** What's wrong with the amount, given the most it can be. */
    fun amountError(room: Long): String? {
        val c = cents
        return when {
            amount.isBlank() -> null
            c == null || c <= 0 -> "Enter an amount like 12.50."
            c > room -> "At most ${formatCents(room)}."
            else -> null
        }
    }

    fun valid(room: Long): Boolean {
        val c = cents ?: return false
        return c in 1..room && date.isNotEmpty() && description.isNotBlank() && categoryId != null
    }

    companion object {
        fun new(t: Transaction) = CashLineDraft("", t.date, "", null)
        fun of(e: CashEntry) = CashLineDraft(centsToInput(e.amountCents), e.date, e.description, e.category?.id)
    }
}

/** A cash line being added (entry null) or edited. */
data class CashLineEdit(val entry: CashEntry?, val draft: CashLineDraft, val saving: Boolean = false, val error: String? = null)

fun cashLineCreate(d: CashLineDraft): CashEntryCreate =
    CashEntryCreate(date = d.date, amountCents = d.cents!!, description = d.description.trim(), categoryId = d.categoryId)

/** The PATCH body for what changed, or null if nothing did. */
fun cashLineUpdateBody(e: CashEntry, d: CashLineDraft): JsonObject? {
    val cents = d.cents ?: return null
    val body = buildJsonObject {
        if (d.date != e.date) put("date", JsonPrimitive(d.date))
        if (cents != e.amountCents) put("amount_cents", JsonPrimitive(cents))
        if (d.description.trim() != e.description) put("description", JsonPrimitive(d.description.trim()))
        if (d.categoryId != null && d.categoryId != e.category?.id) put("category_id", JsonPrimitive(d.categoryId))
    }
    return body.takeIf { it.isNotEmpty() }
}

/** What the edit sheet calls to change cash lines. */
interface CashLineHandlers {
    fun startCashLine(entry: CashEntry?)
    fun updateCashLine(change: (CashLineDraft) -> CashLineDraft)
    fun cancelCashLine()
    fun saveCashLine()
    fun deleteCashLine(entry: CashEntry)
}

/**
 * Cash line actions for a screen that edits transactions. [update] changes the screen's edit,
 * [onSaved] reloads what the change can move (reports, the month's rows).
 */
internal class CashLineActions(
    private val scope: CoroutineScope,
    private val repo: FinanceRepository,
    private val current: () -> EditState?,
    private val update: ((EditState?) -> EditState?) -> Unit,
    private val onSaved: () -> Unit,
) : CashLineHandlers {
    fun load(t: Transaction) {
        scope.launch {
            val loaded = try {
                Load.Ready(repo.withdrawalCash(t.id))
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(e.userMessage())
            }
            update { e -> e?.takeIf { it.transaction.id == t.id }?.copy(cashLines = loaded) }
        }
    }

    override fun startCashLine(entry: CashEntry?) = update { e ->
        e?.copy(cashEdit = CashLineEdit(entry, entry?.let(CashLineDraft::of) ?: CashLineDraft.new(e.transaction)), cashError = null)
    }

    override fun updateCashLine(change: (CashLineDraft) -> CashLineDraft) = update { e ->
        e?.copy(cashEdit = e.cashEdit?.let { c -> c.copy(draft = change(c.draft), error = null) })
    }

    override fun cancelCashLine() = update { e -> if (e?.cashEdit?.saving == true) e else e?.copy(cashEdit = null) }

    override fun saveCashLine() {
        val e = current() ?: return
        val c = e.cashEdit ?: return
        val lines = e.cashLines?.let { (it as? Load.Ready)?.value }.orEmpty()
        val room = cashRoom(e.transaction, lines) + (c.entry?.amountCents ?: 0)
        if (c.saving || !c.draft.valid(room)) return
        val body = c.entry?.let { cashLineUpdateBody(it, c.draft) }
        if (c.entry != null && body == null) return cancelCashLine()
        update { it?.copy(cashEdit = c.copy(saving = true, error = null)) }
        scope.launch {
            try {
                if (c.entry == null) repo.createCashLine(e.transaction.id, cashLineCreate(c.draft))
                else repo.updateCashEntry(c.entry.id, body!!)
                update { it?.copy(cashEdit = null) }
                load(e.transaction)
                onSaved()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                update { it?.copy(cashEdit = it.cashEdit?.copy(saving = false, error = ex.userMessage())) }
            }
        }
    }

    override fun deleteCashLine(entry: CashEntry) {
        val e = current() ?: return
        if (e.cashEdit != null) return
        scope.launch {
            try {
                repo.deleteCashEntry(entry.id)
                load(e.transaction)
                onSaved()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                update { it?.copy(cashError = ex.userMessage()) }
            }
        }
    }
}
