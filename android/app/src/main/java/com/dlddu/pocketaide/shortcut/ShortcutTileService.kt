package com.dlddu.pocketaide.shortcut

import android.content.Intent
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import androidx.core.content.ContextCompat

/**
 * PRD-6 AC1 — 안드로이드 진입점은 빠른 설정 타일이다.
 * 앱 아이콘이나 홈 화면을 출발하지 않으므로 어느 앱 위에서든 한 번의 탭으로 들어간다.
 */
class ShortcutTileService : TileService() {

    override fun onStartListening() {
        renderTile()
    }

    override fun onClick() {
        if (!ShortcutPermission.hasMicrophone(this)) {
            // 타일은 권한 요청 대화상자를 띄울 수 없다 — 실패만 알린다 (AC6).
            ShortcutNotifications.notifyPermissionMissing(this)
            renderTile()
            return
        }
        val intent = Intent(this, ShortcutCaptureService::class.java)
        if (ShortcutCaptureState.recording) {
            intent.action = ShortcutCaptureService.ACTION_STOP
            startService(intent)
        } else {
            intent.action = ShortcutCaptureService.ACTION_START
            ContextCompat.startForegroundService(this, intent)
        }
        renderTile()
    }

    private fun renderTile() {
        val tile = qsTile ?: return
        tile.label = ShortcutCaptureContract.tileLabel(ShortcutPermission.hasMicrophone(this))
        tile.state = when (ShortcutCaptureContract.tileState(ShortcutCaptureState.recording)) {
            ShortcutTileState.IDLE -> Tile.STATE_INACTIVE
            ShortcutTileState.RECORDING -> Tile.STATE_ACTIVE
        }
        tile.updateTile()
    }
}
