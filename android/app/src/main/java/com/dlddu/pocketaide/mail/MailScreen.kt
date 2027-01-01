package com.dlddu.pocketaide.mail

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.AreaLabel
import com.dlddu.pocketaide.designsystem.components.Card
import com.dlddu.pocketaide.designsystem.components.FilterPills
import com.dlddu.pocketaide.designsystem.components.PlainTextField

private val AREA = Area.System
private val TITLE_SIZE = 24.sp
private const val SECONDARY_OPACITY = 0.75f

/**
 * The mail screen (PRD-8 AC11 · 앱 내 메일 화면).
 *
 * It shows the unread mail of every connected account, filters it by account,
 * and connects, reconnects and disconnects accounts. Reading is read-only:
 * a mail row opens nothing and no route marks a message read.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MailScreen(api: ApiClient, onClose: () -> Unit) {
    val context = LocalContext.current
    val viewModel: MailViewModel = viewModel(key = "mail") {
        MailViewModel(api, MailFilterStore(context))
    }
    val state by viewModel.state.collectAsStateWithLifecycle()
    var email by remember { mutableStateOf("") }
    var appPassword by remember { mutableStateOf("") }
    var imapHost by remember { mutableStateOf("") }
    var reconnectFor by remember { mutableStateOf<Long?>(null) }
    var reconnectPassword by remember { mutableStateOf("") }

    LaunchedEffect(viewModel) { viewModel.load() }
    BackHandler(onBack = onClose)

    Box(
        Modifier
            .fillMaxSize()
            .background(DesignTokens.Colors.surface(AREA))
            .testTag("mail.screen"),
    ) {
        Column(Modifier.fillMaxSize().safeDrawingPadding()) {
            Header(onClose = onClose)
            PullToRefreshBox(
                isRefreshing = state.isRefreshing,
                onRefresh = viewModel::refresh,
                modifier = Modifier.fillMaxSize(),
            ) {
                Column(
                    Modifier
                        .fillMaxSize()
                        .verticalScroll(rememberScrollState())
                        .padding(
                            start = DesignTokens.Spacing.xl,
                            end = DesignTokens.Spacing.xl,
                            bottom = DesignTokens.Spacing.xxl,
                        ),
                    verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.lg),
                ) {
                    state.notice?.let { Notice(text = it) }
                    FilterRow(state = state, onSelect = viewModel::selectFilter)
                    when (val content = state.content) {
                        MailContent.Loading -> LoadingIndicator()
                        MailContent.NoAccounts -> Notice(text = "연결한 메일 계정이 없어요.")
                        MailContent.Empty -> Notice(text = "미확인 메일이 없어요.")
                        MailContent.Error -> Notice(
                            text = "잠시 후 다시 시도할게요.",
                            action = "다시 시도",
                            tag = "mail.retry",
                            onClick = { viewModel.load() },
                        )
                        is MailContent.Loaded -> Column(
                            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
                        ) {
                            content.overview.items.forEach { MessageRow(it) }
                        }
                    }
                    Accounts(
                        accounts = state.accounts,
                        reconnectFor = reconnectFor,
                        reconnectPassword = reconnectPassword,
                        onReconnectFor = { id ->
                            reconnectFor = id
                            reconnectPassword = ""
                        },
                        onReconnectPassword = { reconnectPassword = it },
                        onReconnect = {
                            val id = reconnectFor ?: return@Accounts
                            viewModel.reconnect(id, reconnectPassword)
                            reconnectFor = null
                            reconnectPassword = ""
                        },
                        onDisconnect = { viewModel.disconnect(it) },
                    )
                    ConnectForm(
                        email = email,
                        appPassword = appPassword,
                        imapHost = imapHost,
                        onEmail = { email = it },
                        onAppPassword = { appPassword = it },
                        onImapHost = { imapHost = it },
                        onConnect = {
                            viewModel.connect(email, appPassword, imapHost)
                            email = ""
                            appPassword = ""
                            imapHost = ""
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun Header(onClose: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(
                start = DesignTokens.Spacing.xl,
                end = DesignTokens.Spacing.xl,
                top = DesignTokens.Spacing.xl,
                bottom = DesignTokens.Spacing.md,
            ),
        verticalAlignment = Alignment.Bottom,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
            AreaLabel(area = AREA, text = "메일")
            Text(
                "메일",
                style = DesignTokens.Typography.style(TITLE_SIZE, FontWeight.Bold),
                color = DesignTokens.Colors.ink(AREA),
                modifier = Modifier.testTag("mail.title"),
            )
        }
        Spacer(Modifier.weight(1f))
        Text(
            "닫기",
            style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.SemiBold),
            color = DesignTokens.Colors.accent(AREA),
            modifier = Modifier
                .clickable(role = Role.Button, onClick = onClose)
                .testTag("mail.close"),
        )
    }
}

@Composable
private fun FilterRow(state: MailUiState, onSelect: (Long) -> Unit) {
    val accounts = state.accounts
    val options = listOf(MailFilterStore.ALL_ACCOUNTS) + accounts.map { it.id }
    FilterPills(
        area = AREA,
        options = options,
        selection = state.filterAccountId,
        onSelect = onSelect,
        optionTag = { id -> if (id == MailFilterStore.ALL_ACCOUNTS) "all" else "account.$id" },
    ) { option, _ ->
        val label = if (option == MailFilterStore.ALL_ACCOUNTS) {
            "전체"
        } else {
            accounts.firstOrNull { it.id == option }?.email ?: "계정"
        }
        Text(label, style = DesignTokens.Typography.style(DesignTokens.Typography.bodySm))
    }
}

@Composable
private fun MessageRow(message: MailMessageItem) {
    val ink = DesignTokens.Colors.ink(AREA)
    Card(area = AREA, modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    message.from.ifEmpty { "발신자 없음" },
                    style = DesignTokens.Typography.style(DesignTokens.Typography.titleMd, FontWeight.SemiBold),
                    color = ink,
                    modifier = Modifier.testTag("mail.message.from"),
                )
                Text(
                    message.accountEmail,
                    style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs),
                    color = ink.copy(alpha = SECONDARY_OPACITY),
                )
            }
            Text(
                message.subject.ifEmpty { "(제목 없음)" },
                style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                color = ink,
                modifier = Modifier.testTag("mail.message.subject"),
            )
            Text(
                receivedLabel(message.receivedAt),
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs),
                color = ink.copy(alpha = SECONDARY_OPACITY),
            )
            Text(
                message.preview,
                style = DesignTokens.Typography.style(DesignTokens.Typography.bodySm),
                color = ink.copy(alpha = SECONDARY_OPACITY),
                modifier = Modifier.testTag("mail.message.preview"),
            )
        }
    }
}

@Composable
private fun Accounts(
    accounts: List<MailAccountInfo>,
    reconnectFor: Long?,
    reconnectPassword: String,
    onReconnectFor: (Long) -> Unit,
    onReconnectPassword: (String) -> Unit,
    onReconnect: () -> Unit,
    onDisconnect: (Long) -> Unit,
) {
    if (accounts.isEmpty()) return
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md)) {
        Text(
            "연결한 계정",
            style = DesignTokens.Typography.style(DesignTokens.Typography.titleMd, FontWeight.SemiBold),
            color = DesignTokens.Colors.ink(AREA),
        )
        accounts.forEach { account ->
            val ink = DesignTokens.Colors.ink(AREA)
            Card(area = AREA, modifier = Modifier.fillMaxWidth()) {
                Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
                    Text(
                        account.email,
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.SemiBold),
                        color = ink,
                    )
                    if (account.needsReconnect) {
                        Text(
                            "재연결 필요",
                            style = DesignTokens.Typography.style(DesignTokens.Typography.bodySm),
                            color = ink.copy(alpha = SECONDARY_OPACITY),
                            modifier = Modifier.testTag("mail.account.reconnect"),
                        )
                    }
                    if (reconnectFor == account.id) {
                        PasswordField(
                            value = reconnectPassword,
                            onValueChange = onReconnectPassword,
                            placeholder = "앱 비밀번호",
                            tag = "mail.account.password",
                        )
                        Text(
                            "재연결",
                            style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.SemiBold),
                            color = DesignTokens.Colors.accent(AREA),
                            modifier = Modifier
                                .clickable(role = Role.Button, onClick = onReconnect)
                                .testTag("mail.account.reconnect.submit"),
                        )
                    }
                    Text(
                        "해제",
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.SemiBold),
                        color = DesignTokens.Colors.accent(AREA),
                        modifier = Modifier
                            .clickable(role = Role.Button, onClick = { onDisconnect(account.id) })
                            .testTag("mail.account.disconnect"),
                    )
                }
            }
        }
    }
}

@Composable
private fun ConnectForm(
    email: String,
    appPassword: String,
    imapHost: String,
    onEmail: (String) -> Unit,
    onAppPassword: (String) -> Unit,
    onImapHost: (String) -> Unit,
    onConnect: () -> Unit,
) {
    val ink = DesignTokens.Colors.ink(AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md)) {
        Text(
            "계정 연결",
            style = DesignTokens.Typography.style(DesignTokens.Typography.titleMd, FontWeight.SemiBold),
            color = ink,
        )
        PlainTextField(
            value = email,
            onValueChange = onEmail,
            placeholder = "이메일 주소",
            textStyle = DesignTokens.Typography.style(DesignTokens.Typography.body),
            textColor = ink,
            placeholderColor = ink.copy(alpha = SECONDARY_OPACITY),
            modifier = Modifier.fillMaxWidth().testTag("mail.connect.email"),
            singleLine = true,
        )
        PlainTextField(
            value = appPassword,
            onValueChange = onAppPassword,
            placeholder = "앱 비밀번호",
            textStyle = DesignTokens.Typography.style(DesignTokens.Typography.body),
            textColor = ink,
            placeholderColor = ink.copy(alpha = SECONDARY_OPACITY),
            modifier = Modifier.fillMaxWidth().testTag("mail.connect.password"),
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
        )
        PlainTextField(
            value = imapHost,
            onValueChange = onImapHost,
            placeholder = "IMAP 서버 (비우면 서버가 채움)",
            textStyle = DesignTokens.Typography.style(DesignTokens.Typography.body),
            textColor = ink,
            placeholderColor = ink.copy(alpha = SECONDARY_OPACITY),
            modifier = Modifier.fillMaxWidth().testTag("mail.connect.host"),
            singleLine = true,
        )
        Text(
            "연결",
            style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.SemiBold),
            color = DesignTokens.Colors.accent(AREA),
            modifier = Modifier
                .clickable(role = Role.Button, onClick = onConnect)
                .testTag("mail.connect.submit"),
        )
    }
}

@Composable
private fun PasswordField(value: String, onValueChange: (String) -> Unit, placeholder: String, tag: String) {
    val ink = DesignTokens.Colors.ink(AREA)
    PlainTextField(
        value = value,
        onValueChange = onValueChange,
        placeholder = placeholder,
        textStyle = DesignTokens.Typography.style(DesignTokens.Typography.body),
        textColor = ink,
        placeholderColor = ink.copy(alpha = SECONDARY_OPACITY),
        modifier = Modifier.fillMaxWidth().testTag(tag),
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
    )
}

@Composable
private fun LoadingIndicator() {
    Box(
        Modifier.fillMaxWidth().padding(top = DesignTokens.Spacing.xxl),
        contentAlignment = Alignment.Center,
    ) {
        CircularProgressIndicator(color = DesignTokens.Colors.accent(AREA))
    }
}

@Composable
private fun Notice(text: String, action: String? = null, tag: String = "mail.notice", onClick: () -> Unit = {}) {
    Column(
        Modifier.padding(top = DesignTokens.Spacing.lg),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
    ) {
        Text(
            text,
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = DesignTokens.Colors.ink(AREA).copy(alpha = SECONDARY_OPACITY),
            modifier = Modifier.testTag(tag),
        )
        if (action != null) {
            Text(
                action,
                style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.SemiBold),
                color = DesignTokens.Colors.accent(AREA),
                modifier = Modifier.clickable(role = Role.Button, onClick = onClick).testTag("$tag.action"),
            )
        }
    }
}

private fun receivedLabel(raw: String): String {
    if (raw.isBlank()) return ""
    return raw.take(16).replace('T', ' ')
}
