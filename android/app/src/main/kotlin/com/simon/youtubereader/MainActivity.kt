package com.simon.youtubereader

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import com.simon.youtubereader.data.AppearanceSettings
import com.simon.youtubereader.data.AppearanceSettingsStore
import com.simon.youtubereader.data.SyncRepository
import com.simon.youtubereader.data.YouTubeSettingsStore
import com.simon.youtubereader.data.YouTubeWorkScheduler
import com.simon.youtubereader.data.resolveDarkTheme
import com.simon.youtubereader.ui.AppRoot
import com.simon.youtubereader.ui.YouTubeReaderTheme
import java.util.Locale

class MainActivity : ComponentActivity() {

    private val notificationPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    override fun attachBaseContext(newBase: Context) {
        val language = newBase.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString(KEY_LANGUAGE, "en") ?: "en"
        val locale = if (language == "zh") Locale.SIMPLIFIED_CHINESE else Locale.ENGLISH
        val configuration = newBase.resources.configuration
        configuration.setLocale(locale)
        super.attachBaseContext(newBase.createConfigurationContext(configuration))
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            window.isNavigationBarContrastEnforced = false
        }
        val streamSettings = YouTubeSettingsStore(this).load()
        if (streamSettings.apiKey.isNotBlank()) {
            YouTubeWorkScheduler.schedule(this, streamSettings.refreshMinutes.toLong())
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
            ) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
        val debugState = if (BuildConfig.DEBUG) intent?.getStringExtra("debug_state") else null
        val gestureDebug = debugState?.startsWith("gesture_") == true
        val debugReduceMotion = gestureDebug && intent?.getBooleanExtra("debug_reduce_motion", false) == true
        setContent {
            val repository = remember { SyncRepository(this@MainActivity) }
            val appearanceStore = remember { AppearanceSettingsStore(this@MainActivity) }
            var appearance by remember { mutableStateOf(appearanceStore.load()) }
            val folderLauncher = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
                if (uri != null) {
                    repository.persistTree(uri)
                    recreate()
                }
            }
            val themeAppearance = if (gestureDebug) {
                AppearanceSettings(reduceMotion = debugReduceMotion)
            } else {
                appearance
            }
            val darkTheme = if (gestureDebug) {
                false
            } else {
                resolveDarkTheme(themeAppearance.themeMode, isSystemInDarkTheme())
            }
            DisposableEffect(darkTheme) {
                enableEdgeToEdge(
                    statusBarStyle = if (darkTheme) {
                        SystemBarStyle.dark(Color.TRANSPARENT)
                    } else {
                        SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
                    },
                    navigationBarStyle = if (darkTheme) {
                        SystemBarStyle.dark(Color.TRANSPARENT)
                    } else {
                        SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
                    },
                )
                onDispose {}
            }
            YouTubeReaderTheme(darkTheme = darkTheme, appearance = themeAppearance) {
                if (debugState != null) {
                    com.simon.youtubereader.ui.DebugStatePreview(debugState)
                } else {
                    AppRoot(
                        repository = repository,
                        versionLabel = versionLabel(getString(R.string.app_name), BuildConfig.VERSION_NAME),
                        onRecreate = { recreate() },
                        onPickFolder = { folderLauncher.launch(null) },
                        appearance = appearance,
                        onAppearanceChanged = { updated ->
                            appearance = updated
                            appearanceStore.save(updated)
                            repository.darkMode = updated.themeMode.wireName
                        },
                    )
                }
            }
        }
    }

    companion object {
        private const val PREFS = "youtube_reader"
        private const val KEY_LANGUAGE = "language"
    }
}
