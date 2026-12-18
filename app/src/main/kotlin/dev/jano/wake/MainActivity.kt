package dev.jano.wake

import android.graphics.Color
import android.os.Bundle
import android.util.Log
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.activity.enableEdgeToEdge
import androidx.fragment.app.FragmentActivity
import androidx.lifecycle.lifecycleScope
import dev.jano.wake.main.AppGraph
import dev.jano.wake.net.broadcastOf
import dev.jano.wake.net.discoverAgents
import dev.jano.wake.net.probeHost
import dev.jano.wake.net.readPhoneNet
import dev.jano.wake.ui.WakeNavHost
import dev.jano.wake.ui.main.DemoStates
import dev.jano.wake.ui.main.MainActions
import dev.jano.wake.ui.main.MainScreen
import dev.jano.wake.ui.theme.WakeTheme
import dev.jano.wake.ui.theme.systemBarsAreLight
import dev.jano.wake.ui.theme.themeIdOrDefault
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

// FragmentActivity (still a ComponentActivity) because BiometricPrompt hosts its dialog in a fragment.
class MainActivity : FragmentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        // Provisional: the stored theme is not readable yet. Dusk is the default and the
        // most likely answer, so start on its dark bars and correct below once the store
        // answers. Recreation re-runs onCreate, so this correction happens every time.
        applyBarStyle(light = false)
        super.onCreate(savedInstanceState)
        if (BuildConfig.DEBUG && intent.getStringExtra("debugAction") == "discover") runNetworkCheck()
        val demo = if (BuildConfig.DEBUG) intent.getStringExtra("demoState") else null
        val settings = AppGraph.get(this).repository.store.map { it.settings.themeId }

        setContent {
            // null until the store answers. Painting a theme and then swapping reads as a
            // flash, so hold the window on its background instead — one DataStore read.
            val storedId by settings.collectAsStateWithLifecycle(initialValue = null)
            val themeId = storedId?.let(::themeIdOrDefault)

            LaunchedEffect(themeId) {
                if (themeId != null) applyBarStyle(systemBarsAreLight(themeId.palette))
            }

            if (themeId != null) {
                WakeTheme(themeId) {
                    val demoState = demo?.let { DemoStates.of(it, System.currentTimeMillis()) }
                    if (demoState != null) MainScreen(demoState, noActions) else WakeNavHost()
                }
            }
        }
    }

    private fun applyBarStyle(light: Boolean) {
        val style = if (light) {
            SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
        } else {
            SystemBarStyle.dark(Color.TRANSPARENT)
        }
        enableEdgeToEdge(statusBarStyle = style, navigationBarStyle = style)
    }

    /** Debug-only: proves this phone may reach the LAN (Android local-network rules). */
    private fun runNetworkCheck() = lifecycleScope.launch {
        val net = readPhoneNet(this@MainActivity)
        Log.i(DEBUG_TAG, "phone net: $net")
        val broadcast = if (net.ip != null && net.prefixLength != null) broadcastOf(net.ip, net.prefixLength) else "255.255.255.255"
        val replies = runCatching { discoverAgents(broadcast, 3_000) }
        Log.i(DEBUG_TAG, "discovery: $replies")
        replies.getOrNull()?.forEach { reply ->
            Log.i(DEBUG_TAG, "probe ${reply.ip}: ${runCatching { probeHost(reply.ip, listOf(reply.httpPort, 135)) }}")
        }
    }

    private companion object {
        const val DEBUG_TAG = "WakeDebug"
        val noActions = MainActions({}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {})
    }
}
