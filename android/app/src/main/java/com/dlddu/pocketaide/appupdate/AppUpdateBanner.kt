package com.dlddu.pocketaide.appupdate

import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private const val POLL_MILLIS = 15_000L

internal data class BannerText(val message: String, val action: String? = null, val dismissible: Boolean = false)

internal fun UpdateState.bannerText(): BannerText? = when (this) {
    UpdateState.Idle -> null
    is UpdateState.Available -> BannerText("새 버전 ${release.versionCode}을 설치할 수 있습니다.", "업데이트", dismissible = true)
    is UpdateState.Downloading -> {
        val percent = if (release.size > 0) received * 100 / release.size else 0
        val by = if (requester.isEmpty()) "" else "$requester 요청으로 "
        BannerText("${by}새 버전 ${release.versionCode}을 받는 중입니다. $percent%")
    }
    is UpdateState.NeedsPermission -> BannerText("업데이트하려면 이 앱의 앱 설치 권한을 허용해 주세요.", "설정 열기")
    is UpdateState.AwaitingUser -> BannerText("새 버전 ${release.versionCode} 설치를 확인해 주세요.", "설치 확인")
    is UpdateState.Failed -> BannerText("${failure.message} 지금 앱은 그대로 쓸 수 있습니다.", "다시 시도", dismissible = true)
    is UpdateState.Updated -> BannerText("버전 ${versionCode}로 업데이트했습니다.", dismissible = true)
}

/** Reports to the backend whenever the app comes on screen, and keeps asking while it stays there. */
@Composable
fun AppUpdatePolling(updater: AppUpdater, enabled: Boolean) {
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(updater, lifecycle) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            if (enabled) updater.refreshPermission()
            do {
                updater.check()
                withContext(Dispatchers.Default) { delay(POLL_MILLIS) }
            } while (enabled)
        }
    }
}

@Composable
fun AppUpdateBanner(updater: AppUpdater, shown: UpdateState, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val text = shown.bannerText() ?: return
    Row(
        Modifier
            .fillMaxWidth()
            .background(DesignTokens.Colors.soft(Area.System))
            .then(modifier)
            .padding(horizontal = DesignTokens.Spacing.md)
            .testTag("AppUpdateBanner"),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text.message,
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs),
            color = DesignTokens.Colors.ink(Area.System),
            modifier = Modifier.weight(1f).padding(vertical = DesignTokens.Spacing.sm).testTag("AppUpdateBanner.message"),
        )
        text.action?.let { label ->
            TextButton(
                onClick = {
                    when (shown) {
                        is UpdateState.NeedsPermission -> context.startActivity(
                            Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}")),
                        )
                        is UpdateState.AwaitingUser -> updater.confirm()
                        else -> scope.launch { updater.start() }
                    }
                },
                modifier = Modifier.testTag("AppUpdateBanner.action"),
            ) { Text(label) }
        }
        if (text.dismissible) {
            TextButton(onClick = updater::dismiss, modifier = Modifier.testTag("AppUpdateBanner.dismiss")) { Text("닫기") }
        }
    }
}
