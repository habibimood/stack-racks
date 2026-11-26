package com.stackracks.app.server

import com.stackracks.api.apis.TransactionsApi
import com.stackracks.api.models.Category
import com.stackracks.api.models.CategoryCreate
import com.stackracks.api.models.CategoryUpdate
import javax.inject.Inject
import javax.inject.Singleton

/** Categories (Settings, Categories; the builder's group menu). */
interface CategoryRepository {
    suspend fun categories(): List<Category>
    suspend fun create(body: CategoryCreate): Category
    suspend fun update(id: Long, body: CategoryUpdate): Category
    suspend fun delete(id: Long)
}

@Singleton
class ApiCategoryRepository @Inject constructor(private val api: TransactionsApi) : CategoryRepository {
    override suspend fun categories() = apiCall { api.listCategories() }.categories
    override suspend fun create(body: CategoryCreate) = apiCall { api.createCategory(body) }
    override suspend fun update(id: Long, body: CategoryUpdate) = apiCall { api.updateCategory(id, body) }
    override suspend fun delete(id: Long) {
        apiCall { api.deleteCategory(id) }
    }
}
