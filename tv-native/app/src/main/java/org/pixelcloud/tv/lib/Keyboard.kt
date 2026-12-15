package org.pixelcloud.tv.lib

// The on-screen keyboard's state, as components/PadKeyboard.tsx has it: the letter and the symbol rows,
// Shift for the next letter only, what is typed cut at the field's length.

val LETTERS =
    listOf(
        listOf("1", "2", "3", "4", "5", "6", "7", "8", "9", "0"),
        listOf("q", "w", "e", "r", "t", "y", "u", "i", "o", "p"),
        listOf("a", "s", "d", "f", "g", "h", "j", "k", "l", "@"),
        listOf("z", "x", "c", "v", "b", "n", "m", "-", "_", "."),
    )
val SYMBOLS =
    listOf(
        listOf("1", "2", "3", "4", "5", "6", "7", "8", "9", "0"),
        listOf("!", "#", "$", "%", "&", "*", "(", ")", "[", "]"),
        listOf("+", "=", "/", "\\", "?", ":", ";", "\"", "'", "~"),
        listOf(",", "<", ">", "{", "}", "|", "^", "`", "@", "."),
    )

class KeyboardState(value: String = "", private val maxLength: Int = Int.MAX_VALUE) {
    var value = value.take(maxLength)
        private set
    var shift = false
        private set
    var symbols = false
        private set

    fun rows() = if (symbols) SYMBOLS else LETTERS

    // label is a key as shown: upper case while Shift is on.
    fun label(ch: String) = if (shift) ch.uppercase() else ch

    fun type(ch: String) {
        set(value + label(ch))
        shift = false
    }

    fun space() = type(" ")

    fun erase() = set(value.dropLast(1))

    fun toggleShift() {
        shift = !shift
    }

    fun toggleSymbols() {
        symbols = !symbols
    }

    private fun set(next: String) {
        value = next.take(maxLength)
    }
}
