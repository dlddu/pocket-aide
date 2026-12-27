package com.dlddu.pocketaide.mail

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.EmptyResponse
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * One connected IMAP account (PRD-8 AC11 · 계정 관리).
 *
 * The server owns the account and the app password (PRD-8 결정 사항 「메일 연결 방식」),
 * so the app only keeps the label and the reconnect flag.
 */
@Serializable
data class MailAccountInfo(
    val id: Long = 0,
    val email: String = "",
    @SerialName("imap_host") val imapHost: String = "",
    @SerialName("imap_port") val imapPort: Int = 993,
    @SerialName("needs_reconnect") val needsReconnect: Boolean = false,
)

@Serializable
data class MailAccountList(val items: List<MailAccountInfo> = emptyList())

/** One unread message row (PRD-8 AC11 · 목록). */
@Serializable
data class MailMessageItem(
    @SerialName("account_id") val accountId: Long = 0,
    @SerialName("account_email") val accountEmail: String = "",
    val from: String = "",
    val subject: String = "",
    @SerialName("received_at") val receivedAt: String = "",
    val preview: String = "",
)

/** One account's health in a list fetch (PRD-8 AC11 · 재연결 필요 표시). */
@Serializable
data class MailAccountStatus(
    @SerialName("account_id") val accountId: Long = 0,
    val status: String = "",
)

/** The server's merged inbox: unread messages of every account plus their health. */
@Serializable
data class MailOverview(
    val items: List<MailMessageItem> = emptyList(),
    val accounts: List<MailAccountStatus> = emptyList(),
)

@Serializable
data class MailConnectRequest(
    val email: String,
    @SerialName("app_password") val appPassword: String,
    @SerialName("imap_host") val imapHost: String,
)

@Serializable
data class MailPasswordRequest(@SerialName("app_password") val appPassword: String)

/**
 * The mail endpoints of the backend.
 *
 * Reading is read-only (PRD-8 AC11 · 읽기 전용): there is no route that marks a
 * message read, and the account routes only connect, reconnect and disconnect.
 */
object MailApi {
    suspend fun listAccounts(client: ApiClient): List<MailAccountInfo> =
        client.get<MailAccountList>("/api/mail/accounts").items

    suspend fun listOverview(client: ApiClient, accountId: Long): MailOverview =
        client.get<MailOverview>(
            if (accountId > 0) "/api/mail/messages?account_id=$accountId" else "/api/mail/messages",
        )

    suspend fun connect(client: ApiClient, email: String, appPassword: String, imapHost: String): MailAccountInfo =
        client.post("/api/mail/accounts", MailConnectRequest(email, appPassword, imapHost))

    suspend fun disconnect(client: ApiClient, accountId: Long) {
        client.delete("/api/mail/accounts/$accountId")
    }

    suspend fun reconnect(client: ApiClient, accountId: Long, appPassword: String) {
        client.put(
            "/api/mail/accounts/$accountId/password",
            MailPasswordRequest(appPassword),
            MailPasswordRequest.serializer(),
            EmptyResponse.serializer(),
        )
    }
}
