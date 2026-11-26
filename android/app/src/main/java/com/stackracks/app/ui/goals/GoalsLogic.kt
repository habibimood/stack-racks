package com.stackracks.app.ui.goals

import com.stackracks.api.models.Goal
import com.stackracks.api.models.GoalInput
import com.stackracks.app.money.centsToInput
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatMonth
import com.stackracks.app.money.parseDollars

// Mirrors web/src/lib/goals.ts.

const val MAX_GOAL_CENTS = 1_000_000_000L

enum class PaceTone { Good, Bad, Neutral }

data class Pace(val tone: PaceTone, val text: String)

/** One line on an open goal's pace, from the server's projection. */
fun paceOf(g: Goal): Pace {
    val by = g.targetMonth?.let(::formatMonth)
    val reached = g.projectedMonth?.let(::formatMonth)
    val needed = g.monthlyNeededCents
    if (by != null && needed != null) {
        val need = "${formatCents(needed)} a month to reach it by $by"
        if (g.onTrack == true) return Pace(PaceTone.Good, "On track for $reached. Needs $need.")
        if (reached != null) return Pace(PaceTone.Bad, "Behind: at your pace, reached $reached. Needs $need.")
        return Pace(PaceTone.Bad, "No recent contributions. Needs $need.")
    }
    if (reached != null) return Pace(PaceTone.Neutral, "At your pace, reached $reached.")
    return Pace(PaceTone.Neutral, "No recent contributions to project from.")
}

/** The goal form, as typed. [month] is "YYYY-MM" or blank. */
data class GoalDraft(val name: String, val amount: String, val month: String) {
    companion object {
        fun of(g: Goal?) = GoalDraft(g?.name.orEmpty(), g?.let { centsToInput(it.targetCents) }.orEmpty(), g?.targetMonth.orEmpty())
    }
}

sealed interface GoalCheck {
    data class Ok(val input: GoalInput) : GoalCheck
    data class Problem(val message: String) : GoalCheck
}

/** The request for a draft, or the first problem with it. */
fun goalInput(d: GoalDraft): GoalCheck {
    val name = d.name.trim()
    if (name.isEmpty()) return GoalCheck.Problem("Give the goal a name.")
    if (name.length > 100) return GoalCheck.Problem("Keep the name to 100 characters.")
    val cents = parseDollars(d.amount)
    if (cents == null || cents <= 0 || cents > MAX_GOAL_CENTS) {
        return GoalCheck.Problem("Enter a target like 5000 or 4999.99 (up to $10,000,000).")
    }
    return GoalCheck.Ok(GoalInput(name, cents, d.month.ifBlank { null }))
}

/** The goal at [from] moved by [delta] places, as the new id order. */
fun moved(goals: List<Goal>, from: Int, delta: Int): List<Long> {
    val ids = goals.map { it.id }.toMutableList()
    val to = from + delta
    if (to !in ids.indices) return ids
    ids[from] = ids[to].also { ids[to] = ids[from] }
    return ids
}
