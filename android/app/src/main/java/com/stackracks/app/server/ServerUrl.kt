package com.stackracks.app.server

import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/** A checked server address, like `https://finance.example.ts.net` (no path, no trailing slash). */
sealed interface ServerUrlCheck {
    data class Ok(val url: String) : ServerUrlCheck
    data class Invalid(val message: String) : ServerUrlCheck
}

private val LOCAL_HOSTS = setOf("127.0.0.1", "localhost")

/**
 * Checks a typed server address. HTTPS is required, except that a debug build may use plain
 * http to 127.0.0.1 or localhost, which `adb reverse` forwards to the PC running the backend.
 */
fun checkServerUrl(input: String, allowLocalHttp: Boolean): ServerUrlCheck {
    val typed = input.trim().trimEnd('/')
    if (typed.isEmpty()) return ServerUrlCheck.Invalid("Enter the server's address.")
    val withScheme = if ("://" in typed) typed else "https://$typed"
    val url = withScheme.toHttpUrlOrNull()
        ?: return ServerUrlCheck.Invalid("That doesn't look like a web address.")
    if (url.encodedPath != "/" || url.query != null || url.fragment != null) {
        return ServerUrlCheck.Invalid("Enter only the address, like https://name.ts.net, with no path.")
    }
    if (!url.isHttps) {
        if (!allowLocalHttp) return ServerUrlCheck.Invalid("Use an https:// address.")
        if (url.host !in LOCAL_HOSTS) {
            return ServerUrlCheck.Invalid("http:// works only for 127.0.0.1 (through adb reverse). Use https:// otherwise.")
        }
    }
    return ServerUrlCheck.Ok(url.toString().trimEnd('/'))
}
