package app.atlas.server.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.IOException
import java.util.concurrent.TimeUnit

class HealthClient {

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    private val httpClient = OkHttpClient.Builder()
        .connectTimeout(2, TimeUnit.SECONDS)
        .readTimeout(6, TimeUnit.SECONDS)
        .writeTimeout(2, TimeUnit.SECONDS)
        .build()

    /**
     * Queries the embedded server over loopback so Basic Auth is never prompted locally.
     */
    suspend fun fetchLocalHealth(port: Int): ServerHealth = withContext(Dispatchers.IO) {
        val req = Request.Builder()
            .url("http://127.0.0.1:$port/health")
            .get()
            .build()
        httpClient.newCall(req).execute().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw IOException("HTTP ${resp.code}")
            }
            json.decodeFromString(ServerHealth.serializer(), body)
        }
    }
}
