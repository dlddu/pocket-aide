package com.dlddu.pocketaide.shortcut

/** 타일과 캡처 서비스가 공유하는 녹음 상태 (프로세스 안 하나). */
object ShortcutCaptureState {
    @Volatile
    var recording: Boolean = false
        private set

    fun markRecording(value: Boolean) {
        recording = value
    }
}
