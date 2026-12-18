package dev.jano.wake

import android.graphics.Color
import android.graphics.drawable.ColorDrawable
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
import androidx.compose.ui.graphics.toArgb
import dev.jano.wake.ui.theme.ThemeMirror
import dev.jano.wake.ui.theme.WakeTheme
import dev.jano.wake.ui.theme.systemBarsAreLight
import dev.jano.wake.ui.theme.themeIdOrDefault
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

// FragmentActivity (still a ComponentActivity) because BiometricPrompt hosts its dialog in a fragment.
class MainActivity : FragmentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        // The window is painted before DataStore can answer, and onCreate runs again on
        // every rotation and process death. The mirror is readable now, so frame zero is
        // already the right colour instead of a flash of the XML background.
        val mirror = ThemeMirror.of(this)
        val startup = mirror.current()
        super.onCreate(savedInstanceState)
        applyBarStyle(systemBarsAreLight(startup.palette))
        window.setBackgroundDrawable(ColorDrawable(startup.palette.Background.toArgb()))
        if (BuildConfig.DEBUG && intent.getStringExtra("debugAction") == "discover") runNetworkCheck()
        val demo = if (BuildConfig.DEBUG) intent.getStringExtra("demoState") else null
        val settings = AppGraph.get(this).repository.store.map { it.settings.themeId }

        setContent {
            // Starts on the mirror, so there is never a blank window or a wrong-colour
            // frame, then follows the store once it answers.
            val storedId by settings.collectAsStateWithLifecycle(initialValue = startup.id)
            val themeId = themeIdOrDefault(storedId)

            LaunchedEffect(themeId) {
                applyBarStyle(systemBarsAreLight(themeId.palette))
                mirror.sync(themeId.id)
            }

            WakeTheme(themeId) {
                val demoState = demo?.let { DemoStates.of(it, System.currentTimeMillis()) }
                if (demoState != null) MainScreen(demoState, noActions) else WakeNavHost()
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
