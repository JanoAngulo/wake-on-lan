package dev.jano.wake.ui.theme

import kotlin.test.Test
import kotlin.test.assertEquals

class ThemeMirrorTest {

    private class FakeStore(var value: String? = null) : ThemeStore {
        var writes = 0
        override fun read() = value
        override fun write(id: String) {
            value = id
            writes++
        }
    }

    @Test
    fun `an empty mirror starts on dusk`() {
        assertEquals(WakeThemeId.DUSK, ThemeMirror(FakeStore()).current())
    }

    @Test
    fun `the mirror returns the theme it was told about`() {
        assertEquals(WakeThemeId.MOSS, ThemeMirror(FakeStore("moss")).current())
    }

    @Test
    fun `a theme that no longer exists falls back to dusk`() {
        assertEquals(WakeThemeId.DUSK, ThemeMirror(FakeStore("chartreuse")).current())
    }

    @Test
    fun `sync writes a new choice`() {
        val store = FakeStore("dusk")
        ThemeMirror(store).sync("abyss")
        assertEquals("abyss", store.value)
        assertEquals(1, store.writes)
    }

    @Test
    fun `sync does not write when nothing changed`() {
        // onCreate re-runs on every rotation, so an unconditional write would touch disk
        // on each one.
        val store = FakeStore("abyss")
        ThemeMirror(store).sync("abyss")
        assertEquals(0, store.writes)
    }
}
