package com.dlddu.pocketaide.shortcut

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import androidx.core.content.ContextCompat

object ShortcutPermission {
    const val MICROPHONE = Manifest.permission.RECORD_AUDIO

    fun hasMicrophone(context: Context): Boolean =
        ContextCompat.checkSelfPermission(context, MICROPHONE) == PackageManager.PERMISSION_GRANTED
}
