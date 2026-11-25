package com.stackracks.app

import com.stackracks.api.apis.AuthApi
import com.stackracks.api.apis.SettingsApi
import com.stackracks.app.server.ApiAuthRepository
import com.stackracks.app.server.ApiException
import com.stackracks.app.server.ApiJson
import com.stackracks.app.server.AuthInterceptor
import com.stackracks.app.server.ServerInterceptor
import com.stackracks.app.server.apiCall
import java.io.File
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory

class SessionStoreTest {
    @get:Rule val tmp = TemporaryFolder()

    @Test fun storesTheTokenEncryptedAndReadsItBack() = runBlocking {
        val store = sessionStore(tmp.root)
        assertFalse(store.current.signedIn)
        assertEquals(BuildConfig.DEFAULT_SERVER_URL, store.current.serverUrl)

        store.signIn("https://a.ts.net", "secret-token", "2999-01-01T00:00:00Z")
        assertEquals("secret-token", store.current.token)
        // On disk only the sealed form exists.
        val disk = File(tmp.root, "session.preferences_pb").readBytes().toString(Charsets.ISO_8859_1)
        assertFalse("token stored in plain text", "secret-token" in disk)
        assertTrue("nekot-terces" in disk)

        store.load()
        assertEquals("secret-token", store.current.token)
        assertEquals("https://a.ts.net", store.current.serverUrl)
    }

    @Test fun dropsAnExpiredToken() = runBlocking {
        val store = sessionStore(tmp.root)
        store.signIn("https://a.ts.net", "old", "2000-01-01T00:00:00Z")
        store.load()
        assertNull(store.current.token)
        assertEquals("https://a.ts.net", store.current.serverUrl)
    }

    @Test fun signOutForgetsTheTokenButKeepsTheServer() = runBlocking {
        val store = sessionStore(tmp.root)
        store.signIn("https://a.ts.net", "t", "2999-01-01T00:00:00Z")
        store.signOut().join()
        assertNull(store.current.token)
        store.load()
        assertNull(store.current.token)
        assertEquals("https://a.ts.net", store.current.serverUrl)
    }
}

class HttpTest {
    @get:Rule val tmp = TemporaryFolder()
    private val server = MockWebServer()

    @Before fun start() = server.start()
    @After fun stop() = server.close()

    private fun retrofit(store: com.stackracks.app.server.SessionStore) = Retrofit.Builder()
        .baseUrl("http://127.0.0.1/")
        .client(OkHttpClient.Builder().addInterceptor(ServerInterceptor(store)).addInterceptor(AuthInterceptor(store)).build())
        .addConverterFactory(ApiJson.asConverterFactory("application/json".toMediaType()))
        .build()

    private val serverUrl get() = server.url("/").toString().trimEnd('/')

    @Test fun logsInThenSendsTheTokenToTheChosenServer() = runBlocking {
        val store = sessionStore(tmp.root)
        val r = retrofit(store)
        server.enqueue(MockResponse(code = 200, body = """{"token":"tok123","expires_at":"2999-01-01T00:00:00Z"}"""))
        ApiAuthRepository(r.create(AuthApi::class.java), store).login(serverUrl, "pw")
        val login = server.takeRequest()
        assertEquals("/api/v1/auth/login", login.url.encodedPath)
        assertNull(login.headers["Authorization"])
        assertEquals("""{"password":"pw"}""", login.body?.utf8())
        assertEquals("tok123", store.current.token)
        assertEquals(serverUrl, store.current.serverUrl)

        server.enqueue(MockResponse(code = 200, body = """{"report_view":"pie","budget_alert_percent":80,"display_name":"Sam","updated_at":"x","new_field":1}"""))
        val s = apiCall { r.create(SettingsApi::class.java).getSettings() }
        assertEquals("Sam", s.displayName)
        assertEquals("Bearer tok123", server.takeRequest().headers["Authorization"])
    }

    @Test fun a401SignsOutAndShowsTheServerMessage() = runBlocking {
        val store = sessionStore(tmp.root)
        store.useServer(serverUrl)
        store.signIn(serverUrl, "tok", "2999-01-01T00:00:00Z")
        server.enqueue(MockResponse(code = 401, body = """{"error":{"code":"unauthorized","message":"Session expired."}}"""))
        try {
            apiCall { retrofit(store).create(SettingsApi::class.java).getSettings() }
            fail("expected an error")
        } catch (e: ApiException) {
            assertEquals(401, e.status)
            assertEquals("Session expired.", e.message)
        }
        store.state.first { !it.signedIn }
        Unit
    }

    @Test fun wrongPasswordDoesNotStoreAnything() = runBlocking {
        val store = sessionStore(tmp.root)
        server.enqueue(MockResponse(code = 401, body = """{"error":{"code":"unauthorized","message":"Wrong password."}}"""))
        try {
            ApiAuthRepository(retrofit(store).create(AuthApi::class.java), store).login(serverUrl, "nope")
            fail("expected an error")
        } catch (e: ApiException) {
            assertEquals(401, e.status)
        }
        assertFalse(store.current.signedIn)
    }
}
