package com.dlddu.pocketaide.shortcut

import android.app.NotificationManager
import android.content.Context
import androidx.core.app.NotificationCompat
import com.dlddu.pocketaide.R
import com.dlddu.pocketaide.push.NotificationChannels

object ShortcutNotifications {
    const val RECORDING_NOTIFICATION_ID = 4201
    const val PERMISSION_NOTIFICATION_ID = 4202

    /** AC6 — 타일은 권한 요청 대화상자를 띄울 수 없으므로 실패만 알린다. */
    fun notifyPermissionMissing(context: Context) {
        val manager = context.getSystemService(NotificationManager::class.java) ?: return
        val notification = NotificationCompat.Builder(context, NotificationChannels.DEFAULT)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(ShortcutCaptureContract.PERMISSION_MISSING_TITLE)
            .setContentText(ShortcutCaptureContract.PERMISSION_MISSING_TEXT)
            .setAutoCancel(true)
            .build()
        manager.notify(PERMISSION_NOTIFICATION_ID, notification)
    }
}
