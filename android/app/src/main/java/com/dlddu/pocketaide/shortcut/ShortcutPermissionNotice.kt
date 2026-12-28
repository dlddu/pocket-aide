package com.dlddu.pocketaide.shortcut

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import java.time.Instant

/**
 * PRD-6 AC6 — 권한 요청 UI 는 앱 화면이 맡는다.
 *
 * 타일은 권한 요청 대화상자를 띄울 수 없으므로, 앱에서 최초 1회 마이크 권한을 받고
 * 권한이 없을 때의 안내는 이 화면이 책임진다. 사용자가 거부하면 그 사실(거부 시각)은
 * 임시 공간에 기록된다.
 */
@Composable
fun ShortcutPermissionNotice(onDenied: (Instant) -> Unit) {
    val context = LocalContext.current
    var granted by remember { mutableStateOf(ShortcutPermission.hasMicrophone(context)) }
    val launcher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { result ->
        granted = result
        if (!result) onDenied(Instant.now())
    }

    Card(modifier = Modifier.fillMaxWidth().testTag("shortcut.permission.notice")) {
        Column(Modifier.padding(16.dp)) {
            Text(ShortcutCaptureContract.NOTICE_TITLE, style = MaterialTheme.typography.titleSmall)
            Text(
                if (granted) {
                    ShortcutCaptureContract.NOTICE_GRANTED_TEXT
                } else {
                    ShortcutCaptureContract.NOTICE_MISSING_TEXT
                },
                style = MaterialTheme.typography.bodySmall,
            )
            if (!granted) {
                TextButton(
                    onClick = { launcher.launch(ShortcutPermission.MICROPHONE) },
                    modifier = Modifier.testTag("shortcut.permission.request"),
                ) {
                    Text(ShortcutCaptureContract.NOTICE_REQUEST_LABEL)
                }
            }
        }
    }
}
