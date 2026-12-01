package com.simon.youtubereader

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import com.simon.youtubereader.ui.YouTubeReaderTheme
import com.simon.youtubereader.ui.home.HomeScreen

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // The app draws behind the system bars; every screen takes the insets
        // from its Scaffold and applies them itself.
        enableEdgeToEdge()
        setContent {
            YouTubeReaderTheme {
                HomeScreen(versionLabel = versionLabel(getString(R.string.app_name), BuildConfig.VERSION_NAME))
            }
        }
    }
}
