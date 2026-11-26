package com.stackracks.app.server

import com.stackracks.api.apis.GoalsApi
import com.stackracks.api.models.GoalInput
import com.stackracks.api.models.Goals
import com.stackracks.api.models.ReorderGoalsRequest
import javax.inject.Inject
import javax.inject.Singleton

/** Savings goals. Every change returns the whole summary, so the page just shows it. */
interface GoalsRepository {
    suspend fun goals(): Goals
    suspend fun create(input: GoalInput): Goals
    suspend fun update(id: Long, input: GoalInput): Goals
    suspend fun delete(id: Long)
    suspend fun reorder(ids: List<Long>): Goals
}

@Singleton
class ApiGoalsRepository @Inject constructor(private val api: GoalsApi) : GoalsRepository {
    override suspend fun goals() = apiCall { api.getGoals() }
    override suspend fun create(input: GoalInput) = apiCall { api.createGoal(input) }
    override suspend fun update(id: Long, input: GoalInput) = apiCall { api.updateGoal(id, input) }
    override suspend fun delete(id: Long) {
        apiCall { api.deleteGoal(id) }
    }
    override suspend fun reorder(ids: List<Long>) = apiCall { api.reorderGoals(ReorderGoalsRequest(ids)) }
}
