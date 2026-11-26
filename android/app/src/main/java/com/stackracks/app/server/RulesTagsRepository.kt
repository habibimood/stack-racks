package com.stackracks.app.server

import com.stackracks.api.apis.TransactionsApi
import com.stackracks.api.models.Rule
import com.stackracks.api.models.RuleUpdate
import com.stackracks.api.models.Tag
import com.stackracks.api.models.TagInput
import javax.inject.Inject
import javax.inject.Singleton

/** Merchant rules (Settings, Rules). */
interface RulesRepository {
    suspend fun rules(): List<Rule>
    suspend fun setCategory(id: Long, categoryId: Long): Rule
    suspend fun delete(id: Long)
}

/** Tags (Settings, Tags). New tags come from tagging transactions. */
interface TagsRepository {
    suspend fun tags(): List<Tag>
    suspend fun rename(id: Long, name: String): Tag
    suspend fun delete(id: Long)
}

@Singleton
class ApiRulesRepository @Inject constructor(private val api: TransactionsApi) : RulesRepository {
    override suspend fun rules() = apiCall { api.listRules() }.rules
    override suspend fun setCategory(id: Long, categoryId: Long) = apiCall { api.updateRule(id, RuleUpdate(categoryId)) }
    override suspend fun delete(id: Long) {
        apiCall { api.deleteRule(id) }
    }
}

@Singleton
class ApiTagsRepository @Inject constructor(private val api: TransactionsApi) : TagsRepository {
    override suspend fun tags() = apiCall { api.listTags() }.tags
    override suspend fun rename(id: Long, name: String) = apiCall { api.renameTag(id, TagInput(name)) }
    override suspend fun delete(id: Long) {
        apiCall { api.deleteTag(id) }
    }
}
