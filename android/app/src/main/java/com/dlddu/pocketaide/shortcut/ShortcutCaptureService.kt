package com.dlddu.pocketaide.shortcut

import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import com.dlddu.pocketaide.R
import com.dlddu.pocketaide.push.NotificationChannels
import java.io.File
import java.io.RandomAccessFile
import java.util.concurrent.atomic.AtomicBoolean

/**
 * PRD-6 AC2 — 타일을 누르면 곧바로 녹음이 시작되고, 「녹음 중」 알림이 남으며,
 * 타일 재탭(또는 알림의 종료 액션)으로 녹음이 끝난다.
 *
 * 녹음은 포그라운드 서비스로 돈다 — 타일 입력 뒤에도 프로세스가 살아 있어야
 * 마이크를 붙잡고 알림 영역에 상태를 남길 수 있다.
 */
class ShortcutCaptureService : Service() {

    private val capturing = AtomicBoolean(false)

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopCapture()
                stopSelf()
            }
            else -> startCapture()
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        stopCapture()
        super.onDestroy()
    }

    private fun startCapture() {
        if (ShortcutCaptureState.recording) return
        if (!ShortcutPermission.hasMicrophone(this)) {
            ShortcutNotifications.notifyPermissionMissing(this)
            stopSelf()
            return
        }
        val file = File(cacheDir, "shortcut-capture-${System.currentTimeMillis()}.wav")
        startForegroundWithType()
        capturing.set(true)
        ShortcutCaptureState.markRecording(true)
        Thread({ recordInto(file) }, "shortcut-capture").start()
    }

    private fun stopCapture() {
        capturing.set(false)
        ShortcutCaptureState.markRecording(false)
    }

    private fun startForegroundWithType() {
        val notification = recordingNotification()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(
                ShortcutNotifications.RECORDING_NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE,
            )
        } else {
            startForeground(ShortcutNotifications.RECORDING_NOTIFICATION_ID, notification)
        }
    }

    private fun recordingNotification(): Notification {
        val stop = PendingIntent.getService(
            this,
            0,
            Intent(this, ShortcutCaptureService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, NotificationChannels.CAPTURE)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(ShortcutCaptureContract.RECORDING_TITLE)
            .setContentText(ShortcutCaptureContract.RECORDING_TEXT)
            .setOngoing(true)
            .addAction(R.drawable.ic_notification, ShortcutCaptureContract.STOP_LABEL, stop)
            .build()
    }

    private fun recordInto(file: File) {
        try {
            val minBuffer = AudioRecord.getMinBufferSize(SAMPLE_RATE, CHANNEL_CONFIG, AUDIO_FORMAT)
            if (minBuffer <= 0) return
            val bufferSize = maxOf(minBuffer, SAMPLE_RATE / 4)
            val record = AudioRecord(
                MediaRecorder.AudioSource.MIC,
                SAMPLE_RATE,
                CHANNEL_CONFIG,
                AUDIO_FORMAT,
                bufferSize,
            )
            record.startRecording()
            try {
                RandomAccessFile(file, "rw").use { out ->
                    out.setLength(0)
                    out.write(ShortcutCaptureContract.wavHeader(dataBytes = 0, sampleRate = SAMPLE_RATE))
                    val buffer = ByteArray(bufferSize)
                    var dataBytes = 0
                    while (capturing.get()) {
                        val read = record.read(buffer, 0, buffer.size)
                        if (read > 0) {
                            out.write(buffer, 0, read)
                            dataBytes += read
                        }
                    }
                    out.seek(0)
                    out.write(ShortcutCaptureContract.wavHeader(dataBytes = dataBytes, sampleRate = SAMPLE_RATE))
                }
            } finally {
                runCatching { record.stop() }
                runCatching { record.release() }
            }
        } finally {
            capturing.set(false)
            ShortcutCaptureState.markRecording(false)
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
        }
    }

    companion object {
        const val ACTION_START = "com.dlddu.pocketaide.shortcut.START"
        const val ACTION_STOP = "com.dlddu.pocketaide.shortcut.STOP"

        private const val SAMPLE_RATE = 16000
        private const val CHANNEL_CONFIG = AudioFormat.CHANNEL_IN_MONO
        private const val AUDIO_FORMAT = AudioFormat.ENCODING_PCM_16BIT
    }
}
