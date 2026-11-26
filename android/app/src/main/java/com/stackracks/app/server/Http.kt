package com.stackracks.app.server

import com.stackracks.api.models.Error as ApiErrorBody
import java.io.IOException
import java.net.URI
import kotlinx.serialization.KSerializer
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.modules.SerializersModule
import kotlinx.serialization.modules.contextual
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Interceptor
import okhttp3.Response
import retrofit2.Response as RetrofitResponse

/** The JSON the API speaks. Unknown fields are ignored so a newer server doesn't break the app. */
val ApiJson: Json = Json {
    ignoreUnknownKeys = true
    explicitNulls = false
    coerceInputValues = true
    serializersModule = SerializersModule { contextual(UriSerializer) }
}

object UriSerializer : KSerializer<URI> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("java.net.URI", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: URI) = encoder.encodeString(value.toString())
    override fun deserialize(decoder: Decoder): URI = URI(decoder.decodeString())
}

/**
 * Sends each request to the server the owner signed in to. Retrofit is built with a
 * placeholder base URL because the address is chosen at login.
 */
class ServerInterceptor(private val session: SessionStore) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val server = session.current.serverUrl.toHttpUrlOrNull()
            ?: throw IOException("No server address set")
        val original = chain.request()
        val url = original.url.newBuilder()
            .scheme(server.scheme)
            .host(server.host)
            .port(server.port)
            .build()
        return chain.proceed(original.newBuilder().url(url).build())
    }
}

/** Adds the bearer token, and signs out when the server rejects it. */
class AuthInterceptor(private val session: SessionStore) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val token = session.current.token
        val request = chain.request()
        if (token == null || request.url.encodedPath.endsWith("/auth/login")) return chain.proceed(request)
        val response = chain.proceed(request.newBuilder().header("Authorization", "Bearer $token").build())
        // Only sign out if this token is still the current one (not one replaced meanwhile).
        if (response.code == 401 && session.current.token == token) session.signOut()
        return response
    }
}

/** A failed API call, with a message safe to show the owner (the server never puts financial data in it). */
class ApiException(val status: Int, message: String, val code: String? = null) : Exception(message)

/** Runs a Retrofit call and returns its body, or throws [ApiException] / [IOException]. */
suspend fun <T> apiCall(block: suspend () -> RetrofitResponse<T>): T {
    val response = block()
    if (response.isSuccessful) {
        @Suppress("UNCHECKED_CAST")
        return response.body() ?: (Unit as T)
    }
    val error = response.errorBody()?.string()?.let { body ->
        runCatching { ApiJson.decodeFromString<ApiErrorBody>(body).error }.getOrNull()
    }
    throw ApiException(response.code(), error?.message ?: defaultMessage(response.code()), error?.code?.value)
}

private fun defaultMessage(status: Int) = when (status) {
    401 -> "Your session ended. Log in again."
    404 -> "That isn't there anymore."
    429 -> "Too many tries. Wait a minute and try again."
    in 500..599 -> "The server had a problem. Try again."
    else -> "Something went wrong ($status)."
}

/** What to show for a failed load or save. */
fun Throwable.userMessage(): String = when (this) {
    is ApiException -> message ?: "Something went wrong."
    is IOException -> "Can't reach the server. Check that it's running and your phone can reach it."
    else -> "Something went wrong."
}
