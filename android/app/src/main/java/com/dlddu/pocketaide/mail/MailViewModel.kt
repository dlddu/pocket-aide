package com.dlddu.pocketaide.mail

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.dlddu.pocketaide.api.ApiClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

sealed interface MailContent {
    data object Loading : MailContent
    data object NoAccounts : MailContent
    data object Empty : MailContent
    data object Error : MailContent
    data class Loaded(val overview: MailOverview) : MailContent
}

data class MailUiState(
    val content: MailContent = MailContent.Loading,
    val accounts: List<MailAccountInfo> = emptyList(),
    val filterAccountId: Long = MailFilterStore.ALL_ACCOUNTS,
    val isRefreshing: Boolean = false,
    val notice: String? = null,
)

class MailViewModel(
    private val client: ApiClient,
    private val filterStore: MailFilterStore,
) : ViewModel() {
    private val _state = MutableStateFlow(MailUiState(filterAccountId = filterStore.load()))
    val state: StateFlow<MailUiState> = _state.asStateFlow()

    fun load() {
        viewModelScope.launch { performLoad() }
    }

    fun refresh() {
        viewModelScope.launch {
            _state.update { it.copy(isRefreshing = true) }
            try {
                performLoad()
            } finally {
                _state.update { it.copy(isRefreshing = false) }
            }
        }
    }

    fun selectFilter(accountId: Long) {
        filterStore.save(accountId)
        _state.update { it.copy(filterAccountId = accountId, content = MailContent.Loading) }
        load()
    }

    fun connect(email: String, appPassword: String, imapHost: String) {
        viewModelScope.launch {
            runMailAction { MailApi.connect(client, email, appPassword, imapHost) }
        }
    }

    fun disconnect(accountId: Long) {
        viewModelScope.launch {
            runMailAction { MailApi.disconnect(client, accountId) }
        }
    }

    fun reconnect(accountId: Long, appPassword: String) {
        viewModelScope.launch {
            runMailAction { MailApi.reconnect(client, accountId, appPassword) }
        }
    }

    internal suspend fun performLoad() {
        val accounts = try {
            MailApi.listAccounts(client)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(content = MailContent.Error) }
            return
        }
        if (accounts.isEmpty()) {
            _state.update { it.copy(accounts = accounts, content = MailContent.NoAccounts) }
            return
        }
        val filter = _state.value.filterAccountId
        val overview = try {
            MailApi.listOverview(client, filter)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(accounts = accounts, content = MailContent.Error) }
            return
        }
        val content = if (overview.items.isEmpty()) MailContent.Empty else MailContent.Loaded(overview)
        _state.update { it.copy(accounts = accounts, content = content) }
    }

    private suspend fun runMailAction(action: suspend () -> Any?) {
        try {
            action()
            _state.update { it.copy(notice = null) }
            performLoad()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(notice = "메일 계정 처리에 실패했어요.") }
        }
    }
}
