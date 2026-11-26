package com.stackracks.app

import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.stackracks.app.ui.login.LoginScreen
import com.stackracks.app.ui.login.LoginUiState
import com.stackracks.app.ui.theme.StackRacksTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

@RunWith(RobolectricTestRunner::class)
class LoginScreenTest {
    @get:Rule val compose = createComposeRule()

    @Test fun logInNeedsAPasswordThenSubmits() {
        var submits = 0
        var state by mutableStateOf(LoginUiState(serverUrl = "http://127.0.0.1:8080"))
        compose.setContent {
            StackRacksTheme {
                LoginScreen(
                    state = state,
                    onServerUrlChange = { state = state.copy(serverUrl = it) },
                    onPasswordChange = { state = state.copy(password = it) },
                    onSubmit = { submits++ },
                )
            }
        }
        compose.onNodeWithText("Log in").assertIsNotEnabled()
        compose.onNodeWithText("Password").performTextInput("not-a-real-password")
        compose.onNodeWithText("Log in").assertIsEnabled().performClick()
        assertEquals(1, submits)
        assertEquals("not-a-real-password", state.password)
    }

    @Test fun showsErrors() {
        compose.setContent {
            StackRacksTheme {
                LoginScreen(
                    state = LoginUiState(serverUrl = "http://10.0.0.5", serverError = "Use an https:// address.", error = "Error: Incorrect password"),
                    onServerUrlChange = {}, onPasswordChange = {}, onSubmit = {},
                )
            }
        }
        compose.onNodeWithText("Use an https:// address.").assertExists()
        compose.onNodeWithText("Error: Incorrect password").assertExists()
    }
}
