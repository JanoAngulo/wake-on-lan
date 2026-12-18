package dev.jano.wake.ui.theme

import android.content.Context

/**
 * A synchronously-readable copy of the chosen theme.
 *
 * The real store is DataStore, which answers asynchronously. The window is painted before
 * it answers, and `onCreate` runs again on every rotation, process death and system
 * dark-mode toggle. Without a copy it can read at once, a Daylight or AMOLED user gets a
 * full-screen flash of the window background each time.
 *
 * DataStore stays the source of truth. This only decides the colour of frame zero.
 */
interface ThemeStore {
    fun read(): String?
    fun write(id: String)
}

class ThemeMirror(private val store: ThemeStore) {

    fun current(): WakeThemeId = themeIdOrDefault(store.read())

    /** Writes only on a real change, so a rotation does not touch disk. */
    fun sync(id: String) {
        if (store.read() != id) store.write(id)
    }

    companion object {
        fun of(context: Context): ThemeMirror = ThemeMirror(SharedPrefsThemeStore(context))
    }
}

private class SharedPrefsThemeStore(context: Context) : ThemeStore {
    private val prefs = context.applicationContext.getSharedPreferences("wake_theme", Context.MODE_PRIVATE)
    override fun read(): String? = prefs.getString(KEY, null)
    override fun write(id: String) = prefs.edit().putString(KEY, id).apply()

    private companion object {
        const val KEY = "themeId"
    }
}
