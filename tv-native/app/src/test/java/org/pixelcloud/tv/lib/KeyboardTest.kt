package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class KeyboardTest {
    @Test fun shiftMakesTheNextLetterUpperCaseOnly() {
        val k = KeyboardState()
        k.toggleShift()
        k.type("a")
        assertFalse(k.shift)
        k.type("b")
        assertEquals("Ab", k.value)
    }

    @Test fun eraseTakesTheLastOneAndNothingFromEmpty() {
        val k = KeyboardState("ab")
        k.erase()
        assertEquals("a", k.value)
        k.erase()
        k.erase()
        assertEquals("", k.value)
    }

    @Test fun theFieldsLengthCutsWhatIsTyped() {
        val k = KeyboardState("abc", maxLength = 4)
        k.type("d")
        k.type("e")
        k.space()
        assertEquals("abcd", k.value)
        assertEquals("ab", KeyboardState("abcdef", maxLength = 2).value)
    }

    @Test fun symbolsSwapTheRowsAndKeepAtAndDotForEmail() {
        val k = KeyboardState()
        assertEquals("q", k.rows()[1][0])
        k.toggleSymbols()
        assertEquals("!", k.rows()[1][0])
        for (rows in listOf(LETTERS, SYMBOLS)) {
            assertEquals(4, rows.size)
            rows.forEach { assertEquals(10, it.size) }
            assert(rows.flatten().containsAll(listOf("@", ".")))
        }
    }
}
