package com.dlddu.pocketaide.mail

import android.content.Context

/**
 * The account filter the user picked (PRD-8 AC11 · 계정 필터).
 *
 * The choice survives leaving the screen, so it is kept on the device.
 */
class MailFilterStore(context: Context) {
    private val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    fun load(): Long = prefs.getLong(KEY_FILTER, ALL_ACCOUNTS)

    fun save(accountId: Long) {
        prefs.edit().putLong(KEY_FILTER, accountId).apply()
    }

    companion object {
        const val ALL_ACCOUNTS = 0L
        private const val PREFS = "pocket-aide-mail"
        private const val KEY_FILTER = "filter-account-id"
    }
}
