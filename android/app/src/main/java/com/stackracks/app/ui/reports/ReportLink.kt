package com.stackracks.app.ui.reports

import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** A request from another page (Settings, Tags) to show one tag's report on Reports. */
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
}
