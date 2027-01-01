package com.dlddu.pocketaide.shortcut

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

class ShortcutCaptureContractTest {

    @Test
    fun tileLabelIsNormalOnlyWhenMicrophoneIsGranted() {
        assertEquals(
            ShortcutCaptureContract.TILE_LABEL,
            ShortcutCaptureContract.tileLabel(microphoneGranted = true),
        )
        assertEquals(
            ShortcutCaptureContract.TILE_LABEL_PERMISSION_REQUIRED,
            ShortcutCaptureContract.tileLabel(microphoneGranted = false),
        )
    }

    @Test
    fun tileStateFollowsRecording() {
        assertEquals(
            ShortcutTileState.IDLE,
            ShortcutCaptureContract.tileState(recording = false),
        )
        assertEquals(
            ShortcutTileState.RECORDING,
            ShortcutCaptureContract.tileState(recording = true),
        )
    }

    @Test
    fun denialRecordTextCarriesTheDeniedAtInstant() {
        val deniedAt = Instant.parse("2026-12-28T04:12:33Z")

        val text = ShortcutCaptureContract.denialRecordText(deniedAt)

        assertEquals("숏컷 음성 모드 — 마이크 권한 거부 (2026-12-28T04:12:33Z)", text)
    }

    @Test
    fun wavHeaderIsRiffWavePcmWithDataSize() {
        val header = ShortcutCaptureContract.wavHeader(dataBytes = 3200, sampleRate = 16000)

        assertEquals(44, header.size)
        assertEquals("RIFF", String(header, 0, 4, Charsets.US_ASCII))
        assertEquals("WAVE", String(header, 8, 4, Charsets.US_ASCII))
        assertEquals("fmt ", String(header, 12, 4, Charsets.US_ASCII))
        assertEquals("data", String(header, 36, 4, Charsets.US_ASCII))
        // riff size = 36 + data bytes (little endian)
        assertEquals(3236, le32(header, 4))
        // audio format = 1 (PCM)
        assertEquals(1, le16(header, 20))
        // channels = 1
        assertEquals(1, le16(header, 22))
        // sample rate = 16000
        assertEquals(16000, le32(header, 24))
        // byte rate = 16000 * 2
        assertEquals(32000, le32(header, 28))
        // block align = 2
        assertEquals(2, le16(header, 32))
        // bits per sample = 16
        assertEquals(16, le16(header, 34))
        // data chunk size = 3200
        assertEquals(3200, le32(header, 40))
        assertTrue(ShortcutCaptureContract.wavHeader(dataBytes = 0, sampleRate = 16000).size == 44)
    }

    private fun le16(bytes: ByteArray, offset: Int): Int =
        (bytes[offset].toInt() and 0xff) or ((bytes[offset + 1].toInt() and 0xff) shl 8)

    private fun le32(bytes: ByteArray, offset: Int): Int =
        (bytes[offset].toInt() and 0xff) or
            ((bytes[offset + 1].toInt() and 0xff) shl 8) or
            ((bytes[offset + 2].toInt() and 0xff) shl 16) or
            ((bytes[offset + 3].toInt() and 0xff) shl 24)
}
