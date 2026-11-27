package com.stackracks.app.ui.reports

import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** A request from another page (Tags) or a notification to show a tag's report or a month on Reports. */
@Singleton
class ReportLink @Inject constructor() {
    private val _tag = MutableStateFlow<Long?>(null)
    val tag: StateFlow<Long?> = _tag.asStateFlow()

    fun openTag(id: Long) {
        _tag.value = id
    }

    fun consumed() {
        _tag.value = null
    }

    private val _month = MutableStateFlow<String?>(null)

    /** A month to show on the monthly report (from the monthly report notification). */
    val month: StateFlow<String?> = _month.asStateFlow()

    fun openMonth(month: String) {
        _month.value = month
    }

    fun monthConsumed() {
        _month.value = null
    }
}
