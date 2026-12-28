package com.dlddu.pocketaide.shortcut

import java.time.Instant
import java.time.format.DateTimeFormatter

/**
 * PRD-6 「숏컷 음성 모드」 안드로이드 (정본) 의 계약 문구와 타일 상태.
 *
 * 2026-12-15 결정 — 진입점은 빠른 설정 타일이다. 이 파일은 안드로이드 프레임워크에
 * 기대지 않는 순수 로직(문구 · 상태 · WAV 헤더)만 둔다 so JVM unit test 가 돈다.
 */
enum class ShortcutTileState {
    IDLE,
    RECORDING,
}

object ShortcutCaptureContract {
    const val TILE_LABEL = "숏컷 음성 모드"
    const val TILE_LABEL_PERMISSION_REQUIRED = "숏컷 음성 모드 (권한 필요)"

    const val RECORDING_TITLE = "녹음 중"
    const val RECORDING_TEXT = "숏컷 음성 모드 — 타일을 다시 눌러 녹음을 끝냅니다."
    const val STOP_LABEL = "녹음 종료"

    const val PERMISSION_MISSING_TITLE = "녹음을 시작할 수 없습니다"
    const val PERMISSION_MISSING_TEXT =
        "마이크 권한이 없어 녹음이 시작되지 않았습니다. 앱의 임시공간 화면에서 마이크 권한을 허용해 주세요."

    const val NOTICE_TITLE = "숏컷 음성 모드"
    const val NOTICE_GRANTED_TEXT = "빠른 설정 타일을 한 번 누르면 어디서든 녹음이 바로 시작됩니다."
    const val NOTICE_MISSING_TEXT = "빠른 설정 타일로 녹음을 시작하려면 마이크 권한이 필요합니다."
    const val NOTICE_REQUEST_LABEL = "마이크 권한 요청"

    const val DENIAL_PREFIX = "숏컷 음성 모드 — 마이크 권한 거부"

    /** 권한이 없으면 타일 라벨이 다르다 — 탭하면 실패만 알리고 권한 대화상자는 띄우지 않는다. */
    fun tileLabel(microphoneGranted: Boolean): String =
        if (microphoneGranted) TILE_LABEL else TILE_LABEL_PERMISSION_REQUIRED

    fun tileState(recording: Boolean): ShortcutTileState =
        if (recording) ShortcutTileState.RECORDING else ShortcutTileState.IDLE

    /** AC6 — 사용자가 거부하면 그 사실(거부 시각)을 임시 공간에 기록한다. */
    fun denialRecordText(deniedAt: Instant): String =
        "$DENIAL_PREFIX (${DateTimeFormatter.ISO_INSTANT.format(deniedAt)})"

    /** 44바이트 PCM WAV 헤더 (RIFF/WAVE/fmt /data). */
    fun wavHeader(
        dataBytes: Int,
        sampleRate: Int,
        channels: Int = 1,
        bitsPerSample: Int = 16,
    ): ByteArray {
        val blockAlign = channels * bitsPerSample / 8
        val byteRate = sampleRate * blockAlign
        val bytes = ByteArray(44)
        var index = 0

        fun ascii(text: String) {
            text.forEach { bytes[index++] = it.code.toByte() }
        }

        fun le16(value: Int) {
            bytes[index++] = (value and 0xff).toByte()
            bytes[index++] = ((value shr 8) and 0xff).toByte()
        }

        fun le32(value: Int) {
            bytes[index++] = (value and 0xff).toByte()
            bytes[index++] = ((value shr 8) and 0xff).toByte()
            bytes[index++] = ((value shr 16) and 0xff).toByte()
            bytes[index++] = ((value shr 24) and 0xff).toByte()
        }

        ascii("RIFF")
        le32(36 + dataBytes)
        ascii("WAVE")
        ascii("fmt ")
        le32(16)
        le16(1)
        le16(channels)
        le32(sampleRate)
        le32(byteRate)
        le16(blockAlign)
        le16(bitsPerSample)
        ascii("data")
        le32(dataBytes)
        return bytes
    }
}
