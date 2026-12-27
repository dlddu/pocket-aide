package com.dlddu.pocketaide.mail

import java.net.URI
import java.net.URISyntaxException

/** The entry the widget's mail area opens (PRD-8 AC8 · 진입 대상, AC11 · 앱 내 메일 화면). */
object MailDeepLink {
    const val URL = "pocketaide://mail"
    private val SCHEMES = setOf("pocketaide", "pocketaide-dev")
    private const val HOST = "mail"

    fun matches(uri: String): Boolean {
        val parsed = try {
            URI(uri)
        } catch (e: URISyntaxException) {
            return false
        }
        val scheme = parsed.scheme?.lowercase() ?: return false
        return scheme in SCHEMES && parsed.host?.lowercase() == HOST
    }
}
